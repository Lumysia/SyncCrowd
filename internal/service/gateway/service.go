package gateway

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"regexp"
	"strings"
	"time"

	"syncrowd/internal/model"
	"syncrowd/internal/platform/auth"
	"syncrowd/internal/platform/config"
	"syncrowd/internal/platform/httpx"
	"syncrowd/internal/platform/observability"
	"syncrowd/internal/store"
)

const (
	minimumPasswordClasses = 3
)

var emailPattern = regexp.MustCompile(`^[^\s@]+@[^\s@]+\.[^\s@]+$`)

type Service struct {
	logger     *slog.Logger
	config     config.Config
	store      *store.Store
	httpClient *http.Client
	metrics    *observability.Collector
}

type credentialsRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type createTaskRequest struct {
	Title   string `json:"title"`
	Payload string `json:"payload"`
}

type submitResultRequest struct {
	ResultText string `json:"resultText"`
}

func New(logger *slog.Logger, cfg config.Config, dataStore *store.Store) *Service {
	return &Service{
		logger: logger,
		config: cfg,
		store:  dataStore,
		httpClient: &http.Client{
			Timeout: cfg.HTTPClientTimeout,
		},
		metrics: observability.NewCollector(cfg.ServiceName),
	}
}

func (service *Service) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", service.handleHealth)
	mux.Handle("GET /debug/metrics", service.metrics.Handler(func(ctx context.Context) map[string]any {
		return map[string]any{"dependencies": map[string]string{"taskServiceURL": service.config.TaskServiceURL, "workerServiceURL": service.config.WorkerServiceURL}}
	}))
	mux.HandleFunc("POST /v1/requesters/register", service.handleRegister(model.RoleRequester))
	mux.HandleFunc("POST /v1/requesters/login", service.handleLogin(model.RoleRequester))
	mux.HandleFunc("POST /v1/workers/register", service.handleRegister(model.RoleWorker))
	mux.HandleFunc("POST /v1/workers/login", service.handleLogin(model.RoleWorker))
	mux.HandleFunc("GET /v1/demo/workers", service.handleListDemoWorkers)
	mux.HandleFunc("GET /v1/demo/workers/", service.handleGetDemoWorkerTasks)
	mux.Handle("POST /v1/tasks", service.requireRole(model.RoleRequester, http.HandlerFunc(service.handleCreateTask)))
	mux.Handle("GET /v1/tasks/mine", service.requireRole(model.RoleRequester, http.HandlerFunc(service.handleListRequesterTasks)))
	mux.Handle("POST /v1/tasks/", service.requireRole(model.RoleRequester, http.HandlerFunc(service.handleTaskReview)))
	mux.Handle("GET /v1/worker/tasks/open", service.requireRole(model.RoleWorker, http.HandlerFunc(service.handleListOpenTasks)))
	mux.Handle("GET /v1/worker/tasks/mine", service.requireRole(model.RoleWorker, http.HandlerFunc(service.handleListMyTasks)))
	mux.Handle("POST /v1/worker/heartbeat", service.requireRole(model.RoleWorker, http.HandlerFunc(service.handleWorkerHeartbeat)))
	mux.Handle("POST /v1/worker/tasks/", service.requireRole(model.RoleWorker, http.HandlerFunc(service.handleWorkerTaskAction)))
	return httpx.CORSMiddleware(service.loggingMiddleware(service.metrics.Middleware(mux)))
}

func (service *Service) handleHealth(writer http.ResponseWriter, request *http.Request) {
	requestID := httpx.EnsureRequestID(request)
	writer.Header().Set(httpx.HeaderRequestID, requestID)
	httpx.WriteJSON(writer, http.StatusOK, map[string]string{"status": "ok", "requestId": requestID})
}

func (service *Service) handleRegister(role string) http.HandlerFunc {
	return func(writer http.ResponseWriter, request *http.Request) {
		var payload credentialsRequest
		if err := httpx.DecodeJSON(request, &payload); err != nil {
			httpx.WriteError(writer, http.StatusBadRequest, "invalid JSON payload")
			return
		}
		if message := service.validateCredentials(payload); message != "" {
			httpx.WriteError(writer, http.StatusBadRequest, message)
			return
		}
		passwordHash, err := auth.HashPassword(payload.Password)
		if err != nil {
			httpx.WriteError(writer, http.StatusInternalServerError, "failed to hash password")
			return
		}
		user, err := service.store.CreateUser(request.Context(), strings.ToLower(payload.Email), passwordHash, role)
		if err != nil {
			if errors.Is(err, store.ErrAlreadyExists) {
				httpx.WriteError(writer, http.StatusConflict, "email already exists")
				return
			}
			httpx.WriteError(writer, http.StatusServiceUnavailable, "database unavailable")
			return
		}
		session, err := service.buildSession(user)
		if err != nil {
			httpx.WriteError(writer, http.StatusInternalServerError, "failed to create token")
			return
		}
		httpx.WriteJSON(writer, http.StatusCreated, session)
	}
}

func (service *Service) handleLogin(role string) http.HandlerFunc {
	return func(writer http.ResponseWriter, request *http.Request) {
		var payload credentialsRequest
		if err := httpx.DecodeJSON(request, &payload); err != nil {
			httpx.WriteError(writer, http.StatusBadRequest, "invalid JSON payload")
			return
		}
		user, err := service.store.FindUserByEmail(request.Context(), strings.ToLower(payload.Email))
		if err != nil || user.Role != role || !auth.VerifyPassword(payload.Password, user.PasswordHash) {
			httpx.WriteError(writer, http.StatusUnauthorized, "invalid credentials")
			return
		}
		session, err := service.buildSession(user)
		if err != nil {
			httpx.WriteError(writer, http.StatusInternalServerError, "failed to create token")
			return
		}
		httpx.WriteJSON(writer, http.StatusOK, session)
	}
}

func (service *Service) handleCreateTask(writer http.ResponseWriter, request *http.Request) {
	user, _ := httpx.UserFromContext(request.Context())
	var payload createTaskRequest
	if err := httpx.DecodeJSON(request, &payload); err != nil {
		httpx.WriteError(writer, http.StatusBadRequest, "invalid JSON payload")
		return
	}
	if message := service.validateTaskPayload(payload); message != "" {
		httpx.WriteError(writer, http.StatusBadRequest, message)
		return
	}
	response, err := service.forwardJSON(request.Context(), service.config.TaskServiceURL+"/internal/tasks", http.MethodPost, payload, user)
	if err != nil {
		httpx.WriteError(writer, http.StatusServiceUnavailable, err.Error())
		return
	}
	writeForwardedResponse(writer, response)
}

func (service *Service) handleListRequesterTasks(writer http.ResponseWriter, request *http.Request) {
	user, _ := httpx.UserFromContext(request.Context())
	response, err := service.forwardJSON(request.Context(), service.config.TaskServiceURL+"/internal/requesters/"+user.UserID+"/tasks", http.MethodGet, nil, user)
	if err != nil {
		httpx.WriteError(writer, http.StatusServiceUnavailable, err.Error())
		return
	}
	writeForwardedResponse(writer, response)
}

func (service *Service) handleTaskReview(writer http.ResponseWriter, request *http.Request) {
	user, _ := httpx.UserFromContext(request.Context())
	taskID, action, ok := taskActionFromPath(request.URL.Path, "/v1/tasks/")
	if !ok || (action != "approve" && action != "reject") {
		http.NotFound(writer, request)
		return
	}
	url := fmt.Sprintf("%s/internal/tasks/%s/%s", service.config.TaskServiceURL, taskID, action)
	response, err := service.forwardJSON(request.Context(), url, http.MethodPost, map[string]string{}, user)
	if err != nil {
		httpx.WriteError(writer, http.StatusServiceUnavailable, err.Error())
		return
	}
	writeForwardedResponse(writer, response)
}

func (service *Service) handleListDemoWorkers(writer http.ResponseWriter, request *http.Request) {
	workers, err := service.store.ListActiveWorkers(request.Context(), service.config.WorkerActivityWindow)
	if err != nil {
		httpx.WriteError(writer, http.StatusServiceUnavailable, "database unavailable")
		return
	}
	httpx.WriteJSON(writer, http.StatusOK, map[string]any{"workers": workers, "activeWindow": service.config.WorkerActivityWindow.String()})
}

func (service *Service) handleGetDemoWorkerTasks(writer http.ResponseWriter, request *http.Request) {
	workerID, ok := demoWorkerPathInfo(request.URL.Path)
	if !ok {
		http.NotFound(writer, request)
		return
	}
	worker, err := service.store.FindUserByID(request.Context(), workerID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			http.NotFound(writer, request)
			return
		}
		httpx.WriteError(writer, http.StatusServiceUnavailable, "database unavailable")
		return
	}
	if worker.Role != model.RoleWorker {
		http.NotFound(writer, request)
		return
	}
	tasks, err := service.store.ListWorkerTasks(request.Context(), workerID)
	if err != nil {
		httpx.WriteError(writer, http.StatusServiceUnavailable, "database unavailable")
		return
	}
	httpx.WriteJSON(writer, http.StatusOK, map[string]any{"worker": worker, "tasks": tasks})
}

func (service *Service) handleListOpenTasks(writer http.ResponseWriter, request *http.Request) {
	user, _ := httpx.UserFromContext(request.Context())
	response, err := service.forwardJSON(request.Context(), service.config.WorkerServiceURL+"/internal/worker/tasks/open", http.MethodGet, nil, user)
	if err != nil {
		httpx.WriteError(writer, http.StatusServiceUnavailable, err.Error())
		return
	}
	writeForwardedResponse(writer, response)
}

func (service *Service) handleListMyTasks(writer http.ResponseWriter, request *http.Request) {
	user, _ := httpx.UserFromContext(request.Context())
	response, err := service.forwardJSON(request.Context(), service.config.WorkerServiceURL+"/internal/worker/tasks/mine", http.MethodGet, nil, user)
	if err != nil {
		httpx.WriteError(writer, http.StatusServiceUnavailable, err.Error())
		return
	}
	writeForwardedResponse(writer, response)
}

func (service *Service) handleWorkerHeartbeat(writer http.ResponseWriter, request *http.Request) {
	user, _ := httpx.UserFromContext(request.Context())
	response, err := service.forwardJSON(request.Context(), service.config.WorkerServiceURL+"/internal/worker/heartbeat", http.MethodPost, map[string]string{}, user)
	if err != nil {
		httpx.WriteError(writer, http.StatusServiceUnavailable, err.Error())
		return
	}
	writeForwardedResponse(writer, response)
}

func (service *Service) handleWorkerTaskAction(writer http.ResponseWriter, request *http.Request) {
	user, _ := httpx.UserFromContext(request.Context())
	taskID, action, ok := taskActionFromPath(request.URL.Path, "/v1/worker/tasks/")
	if !ok || (action != "claim" && action != "submit") {
		http.NotFound(writer, request)
		return
	}
	var payload any = map[string]string{}
	if action == "submit" {
		var submitPayload submitResultRequest
		if err := httpx.DecodeJSON(request, &submitPayload); err != nil {
			httpx.WriteError(writer, http.StatusBadRequest, "invalid JSON payload")
			return
		}
		if strings.TrimSpace(submitPayload.ResultText) == "" {
			httpx.WriteError(writer, http.StatusBadRequest, "resultText is required")
			return
		}
		payload = submitPayload
	}
	url := fmt.Sprintf("%s/internal/worker/tasks/%s/%s", service.config.WorkerServiceURL, taskID, action)
	response, err := service.forwardJSON(request.Context(), url, http.MethodPost, payload, user)
	if err != nil {
		httpx.WriteError(writer, http.StatusServiceUnavailable, err.Error())
		return
	}
	writeForwardedResponse(writer, response)
}

func (service *Service) buildSession(user model.User) (model.Session, error) {
	claims := auth.TokenClaims{
		UserID:    user.ID,
		Role:      user.Role,
		ExpiresAt: time.Now().Add(service.config.TokenTTL),
	}
	token, err := auth.GenerateToken(service.config.JWTSecret, claims)
	if err != nil {
		return model.Session{}, err
	}
	return model.Session{Token: token, User: user}, nil
}

func (service *Service) requireRole(role string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		token := httpx.BearerToken(request.Header.Get(httpx.HeaderAuthorization))
		if token == "" {
			httpx.WriteError(writer, http.StatusUnauthorized, "missing bearer token")
			return
		}
		claims, err := auth.ParseToken(service.config.JWTSecret, token)
		if err != nil {
			httpx.WriteError(writer, http.StatusUnauthorized, "invalid bearer token")
			return
		}
		if claims.Role != role {
			httpx.WriteError(writer, http.StatusForbidden, "insufficient role")
			return
		}
		next.ServeHTTP(writer, request.WithContext(httpx.WithUser(request.Context(), httpx.AuthenticatedUser{
			UserID: claims.UserID,
			Role:   claims.Role,
		})))
	})
}

func (service *Service) forwardJSON(ctx context.Context, url string, method string, payload any, user httpx.AuthenticatedUser) (*http.Response, error) {
	var body io.Reader
	if payload != nil {
		encoded, err := json.Marshal(payload)
		if err != nil {
			return nil, err
		}
		body = bytes.NewReader(encoded)
	}
	request, err := http.NewRequestWithContext(ctx, method, url, body)
	if err != nil {
		return nil, err
	}
	request.Header.Set(httpx.HeaderContentType, httpx.ContentTypeJSON)
	request.Header.Set(httpx.HeaderServiceSecret, service.config.ServiceSharedSecret)
	if requestID, ok := httpx.RequestIDFromContext(ctx); ok {
		request.Header.Set(httpx.HeaderRequestID, requestID)
	}
	request.Header.Set(httpx.HeaderUserID, user.UserID)
	request.Header.Set(httpx.HeaderUserRole, user.Role)
	response, err := service.httpClient.Do(request)
	if err != nil {
		return nil, errors.New("dependent service unavailable")
	}
	return response, nil
}

func (service *Service) validateCredentials(payload credentialsRequest) string {
	email := strings.TrimSpace(strings.ToLower(payload.Email))
	if !emailPattern.MatchString(email) {
		return "email must be valid"
	}
	if len(payload.Password) < service.config.PasswordMinLength {
		return fmt.Sprintf("password must be at least %d characters", service.config.PasswordMinLength)
	}
	classes := 0
	if strings.IndexFunc(payload.Password, func(r rune) bool { return r >= 'a' && r <= 'z' }) >= 0 {
		classes++
	}
	if strings.IndexFunc(payload.Password, func(r rune) bool { return r >= 'A' && r <= 'Z' }) >= 0 {
		classes++
	}
	if strings.IndexFunc(payload.Password, func(r rune) bool { return r >= '0' && r <= '9' }) >= 0 {
		classes++
	}
	if strings.IndexFunc(payload.Password, func(r rune) bool { return !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9') }) >= 0 {
		classes++
	}
	if classes < minimumPasswordClasses {
		return "password must include at least three character classes"
	}
	return ""
}

func (service *Service) validateTaskPayload(payload createTaskRequest) string {
	title := strings.TrimSpace(payload.Title)
	body := strings.TrimSpace(payload.Payload)
	if title == "" {
		return "title is required"
	}
	if len(title) > service.config.TaskTitleMaxLength {
		return fmt.Sprintf("title must be at most %d characters", service.config.TaskTitleMaxLength)
	}
	if body == "" {
		return "payload is required"
	}
	if len(body) > service.config.TaskPayloadMaxLength {
		return fmt.Sprintf("payload must be at most %d characters", service.config.TaskPayloadMaxLength)
	}
	return ""
}

func (service *Service) loggingMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		requestID := httpx.EnsureRequestID(request)
		writer.Header().Set(httpx.HeaderRequestID, requestID)
		startedAt := time.Now()
		responseWriter := &statusRecordingResponseWriter{ResponseWriter: writer, statusCode: http.StatusOK}
		logger := service.logger.With("requestId", requestID, "method", request.Method, "path", request.URL.Path, "remoteAddr", request.RemoteAddr)
		logger.Info("request started")
		next.ServeHTTP(responseWriter, request)
		logger.Info("request completed", "status", responseWriter.statusCode, "duration", time.Since(startedAt).String())
	})
}

type statusRecordingResponseWriter struct {
	http.ResponseWriter
	statusCode int
}

func (writer *statusRecordingResponseWriter) WriteHeader(statusCode int) {
	writer.statusCode = statusCode
	writer.ResponseWriter.WriteHeader(statusCode)
}

func taskActionFromPath(path string, prefix string) (string, string, bool) {
	trimmed := strings.TrimPrefix(path, prefix)
	parts := strings.Split(strings.Trim(trimmed, "/"), "/")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return "", "", false
	}
	return parts[0], parts[1], true
}

func demoWorkerPathInfo(path string) (string, bool) {
	trimmed := strings.TrimPrefix(path, "/v1/demo/workers/")
	parts := strings.Split(strings.Trim(trimmed, "/"), "/")
	if len(parts) != 1 || parts[0] == "" {
		return "", false
	}
	return parts[0], true
}

func writeForwardedResponse(writer http.ResponseWriter, response *http.Response) {
	defer response.Body.Close()
	body, _ := io.ReadAll(response.Body)
	for key, values := range response.Header {
		if strings.HasPrefix(strings.ToLower(key), "access-control-") {
			continue
		}
		for _, value := range values {
			writer.Header().Add(key, value)
		}
	}
	writer.WriteHeader(response.StatusCode)
	_, _ = writer.Write(body)
}
