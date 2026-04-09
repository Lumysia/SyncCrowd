package taskservice

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"syncrowd/internal/model"
	"syncrowd/internal/platform/config"
	"syncrowd/internal/platform/httpx"
	"syncrowd/internal/platform/observability"
	"syncrowd/internal/store"
)

type Service struct {
	logger  *slog.Logger
	config  config.Config
	store   *store.Store
	metrics *observability.Collector
}

type createTaskRequest struct {
	Title   string `json:"title"`
	Payload string `json:"payload"`
}

type submitResultRequest struct {
	ResultText string `json:"resultText"`
}

func New(logger *slog.Logger, cfg config.Config, dataStore *store.Store) *Service {
	return &Service{logger: logger, config: cfg, store: dataStore, metrics: observability.NewCollector(cfg.ServiceName)}
}

func (service *Service) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", service.handleHealth)
	mux.Handle("GET /debug/metrics", service.metrics.Handler(func(ctx context.Context) map[string]any {
		stats, err := service.store.SystemStats(ctx)
		if err != nil {
			return map[string]any{"storeStateError": err.Error()}
		}
		return map[string]any{"storeState": stats}
	}))
	mux.Handle("POST /internal/tasks", service.requireInternal(http.HandlerFunc(service.handleCreateTask)))
	mux.Handle("GET /internal/requesters/", service.requireInternal(http.HandlerFunc(service.handleListRequesterTasks)))
	mux.Handle("GET /internal/tasks/open", service.requireInternal(http.HandlerFunc(service.handleListOpenTasks)))
	mux.Handle("GET /internal/workers/", service.requireInternal(http.HandlerFunc(service.handleListWorkerTasks)))
	mux.Handle("POST /internal/tasks/", service.requireInternal(http.HandlerFunc(service.handleTaskAction)))
	return httpx.CORSMiddleware(service.loggingMiddleware(service.metrics.Middleware(mux)))
}

func (service *Service) handleHealth(writer http.ResponseWriter, request *http.Request) {
	requestID := httpx.EnsureRequestID(request)
	writer.Header().Set(httpx.HeaderRequestID, requestID)
	httpx.WriteJSON(writer, http.StatusOK, map[string]string{"status": "ok", "requestId": requestID})
}

func (service *Service) handleCreateTask(writer http.ResponseWriter, request *http.Request) {
	if request.Header.Get(httpx.HeaderUserRole) != model.RoleRequester {
		httpx.WriteError(writer, http.StatusForbidden, "requester role required")
		return
	}
	var payload createTaskRequest
	if err := httpx.DecodeJSON(request, &payload); err != nil {
		httpx.WriteError(writer, http.StatusBadRequest, "invalid JSON payload")
		return
	}
	title := strings.TrimSpace(payload.Title)
	body := strings.TrimSpace(payload.Payload)
	if title == "" || body == "" {
		httpx.WriteError(writer, http.StatusBadRequest, "title and payload are required")
		return
	}
	task, err := service.store.CreateTask(request.Context(), request.Header.Get(httpx.HeaderUserID), title, body)
	if err != nil {
		httpx.WriteError(writer, http.StatusServiceUnavailable, "database unavailable")
		return
	}
	httpx.WriteJSON(writer, http.StatusCreated, task)
}

func (service *Service) handleListRequesterTasks(writer http.ResponseWriter, request *http.Request) {
	requesterID, _, ok := requesterPathInfo(request.URL.Path)
	if !ok || requesterID != request.Header.Get(httpx.HeaderUserID) {
		http.NotFound(writer, request)
		return
	}
	tasks, err := service.store.ListRequesterTasks(request.Context(), requesterID)
	if err != nil {
		httpx.WriteError(writer, http.StatusServiceUnavailable, "database unavailable")
		return
	}
	httpx.WriteJSON(writer, http.StatusOK, map[string]any{"tasks": tasks})
}

func (service *Service) handleListOpenTasks(writer http.ResponseWriter, request *http.Request) {
	tasks, err := service.store.ListOpenTasks(request.Context())
	if err != nil {
		httpx.WriteError(writer, http.StatusServiceUnavailable, "database unavailable")
		return
	}
	httpx.WriteJSON(writer, http.StatusOK, map[string]any{"tasks": tasks})
}

func (service *Service) handleListWorkerTasks(writer http.ResponseWriter, request *http.Request) {
	workerID, segment, ok := workerPathInfo(request.URL.Path)
	if !ok || segment != "tasks" || workerID != request.Header.Get(httpx.HeaderUserID) {
		http.NotFound(writer, request)
		return
	}
	tasks, err := service.store.ListWorkerTasks(request.Context(), workerID)
	if err != nil {
		httpx.WriteError(writer, http.StatusServiceUnavailable, "database unavailable")
		return
	}
	httpx.WriteJSON(writer, http.StatusOK, map[string]any{"tasks": tasks})
}

func (service *Service) handleTaskAction(writer http.ResponseWriter, request *http.Request) {
	taskID, action, ok := taskPathInfo(request.URL.Path)
	if !ok {
		http.NotFound(writer, request)
		return
	}
	switch action {
	case "claim":
		service.handleClaimTask(writer, request, taskID)
	case "submit":
		service.handleSubmitTask(writer, request, taskID)
	case "approve":
		service.handleReviewTask(writer, request, taskID, true)
	case "reject":
		service.handleReviewTask(writer, request, taskID, false)
	default:
		http.NotFound(writer, request)
	}
}

func (service *Service) handleClaimTask(writer http.ResponseWriter, request *http.Request, taskID string) {
	if request.Header.Get(httpx.HeaderUserRole) != model.RoleWorker {
		httpx.WriteError(writer, http.StatusForbidden, "worker role required")
		return
	}
	task, err := service.store.ClaimTask(request.Context(), taskID, request.Header.Get(httpx.HeaderUserID), service.config.ClaimLeaseDuration)
	if err != nil {
		if errors.Is(err, store.ErrConflict) {
			httpx.WriteError(writer, http.StatusConflict, "task is not available for claim")
			return
		}
		httpx.WriteError(writer, http.StatusServiceUnavailable, "database unavailable")
		return
	}
	httpx.WriteJSON(writer, http.StatusOK, task)
}

func (service *Service) handleSubmitTask(writer http.ResponseWriter, request *http.Request, taskID string) {
	if request.Header.Get(httpx.HeaderUserRole) != model.RoleWorker {
		httpx.WriteError(writer, http.StatusForbidden, "worker role required")
		return
	}
	var payload submitResultRequest
	if err := httpx.DecodeJSON(request, &payload); err != nil {
		httpx.WriteError(writer, http.StatusBadRequest, "invalid JSON payload")
		return
	}
	resultText := strings.TrimSpace(payload.ResultText)
	if resultText == "" {
		httpx.WriteError(writer, http.StatusBadRequest, "resultText is required")
		return
	}
	task, err := service.store.SubmitTaskResult(request.Context(), taskID, request.Header.Get(httpx.HeaderUserID), resultText)
	if err != nil {
		if errors.Is(err, store.ErrConflict) {
			httpx.WriteError(writer, http.StatusConflict, "task cannot be submitted by this worker")
			return
		}
		httpx.WriteError(writer, http.StatusServiceUnavailable, "database unavailable")
		return
	}
	httpx.WriteJSON(writer, http.StatusOK, task)
}

func (service *Service) handleReviewTask(writer http.ResponseWriter, request *http.Request, taskID string, approve bool) {
	if request.Header.Get(httpx.HeaderUserRole) != model.RoleRequester {
		httpx.WriteError(writer, http.StatusForbidden, "requester role required")
		return
	}
	task, err := service.store.ReviewTask(request.Context(), taskID, request.Header.Get(httpx.HeaderUserID), approve)
	if err != nil {
		if errors.Is(err, store.ErrConflict) {
			httpx.WriteError(writer, http.StatusConflict, "task cannot be reviewed in its current state")
			return
		}
		httpx.WriteError(writer, http.StatusServiceUnavailable, "database unavailable")
		return
	}
	httpx.WriteJSON(writer, http.StatusOK, task)
}

func (service *Service) requireInternal(next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.Header.Get(httpx.HeaderServiceSecret) != service.config.ServiceSharedSecret {
			httpx.WriteError(writer, http.StatusUnauthorized, "invalid internal service secret")
			return
		}
		next.ServeHTTP(writer, request)
	})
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

func requesterPathInfo(path string) (string, string, bool) {
	trimmed := strings.TrimPrefix(path, "/internal/requesters/")
	parts := strings.Split(strings.Trim(trimmed, "/"), "/")
	if len(parts) != 2 {
		return "", "", false
	}
	return parts[0], parts[1], true
}

func taskPathInfo(path string) (string, string, bool) {
	trimmed := strings.TrimPrefix(path, "/internal/tasks/")
	parts := strings.Split(strings.Trim(trimmed, "/"), "/")
	if len(parts) != 2 {
		return "", "", false
	}
	return parts[0], parts[1], true
}

func workerPathInfo(path string) (string, string, bool) {
	trimmed := strings.TrimPrefix(path, "/internal/workers/")
	parts := strings.Split(strings.Trim(trimmed, "/"), "/")
	if len(parts) != 2 {
		return "", "", false
	}
	return parts[0], parts[1], true
}

func ConflictMessage(workerID string, taskID string) string {
	return fmt.Sprintf("worker %s could not claim task %s", workerID, taskID)
}
