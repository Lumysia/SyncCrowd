package workerservice

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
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
	logger     *slog.Logger
	config     config.Config
	store      *store.Store
	httpClient *http.Client
	metrics    *observability.Collector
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
	mux.Handle("GET /debug/metrics", service.metrics.Handler(nil))
	mux.Handle("POST /internal/worker/heartbeat", service.requireInternal(http.HandlerFunc(service.handleHeartbeat)))
	mux.Handle("GET /internal/worker/tasks/open", service.requireInternal(http.HandlerFunc(service.handleListOpenTasks)))
	mux.Handle("GET /internal/worker/tasks/mine", service.requireInternal(http.HandlerFunc(service.handleListMyTasks)))
	mux.Handle("POST /internal/worker/tasks/", service.requireInternal(http.HandlerFunc(service.handleTaskAction)))
	return httpx.CORSMiddleware(service.loggingMiddleware(service.metrics.Middleware(mux)))
}

func (service *Service) handleHealth(writer http.ResponseWriter, request *http.Request) {
	requestID := httpx.EnsureRequestID(request)
	writer.Header().Set(httpx.HeaderRequestID, requestID)
	httpx.WriteJSON(writer, http.StatusOK, map[string]string{"status": "ok", "requestId": requestID})
}

func (service *Service) handleHeartbeat(writer http.ResponseWriter, request *http.Request) {
	if request.Header.Get(httpx.HeaderUserRole) != model.RoleWorker {
		httpx.WriteError(writer, http.StatusForbidden, "worker role required")
		return
	}
	if err := service.store.TouchWorkerAndExtendClaims(request.Context(), request.Header.Get(httpx.HeaderUserID), service.config.ClaimLeaseDuration); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			httpx.WriteError(writer, http.StatusUnauthorized, "worker not found")
			return
		}
		httpx.WriteError(writer, http.StatusServiceUnavailable, "database unavailable")
		return
	}
	httpx.WriteJSON(writer, http.StatusOK, map[string]string{"status": "heartbeat-recorded"})
}

func (service *Service) handleListOpenTasks(writer http.ResponseWriter, request *http.Request) {
	response, err := service.forwardTaskRequest(request.Context(), http.MethodGet, "/internal/tasks/open", nil, request)
	if err != nil {
		httpx.WriteError(writer, http.StatusServiceUnavailable, err.Error())
		return
	}
	writeForwardedResponse(writer, response)
}

func (service *Service) handleListMyTasks(writer http.ResponseWriter, request *http.Request) {
	workerID := request.Header.Get(httpx.HeaderUserID)
	if workerID == "" {
		httpx.WriteError(writer, http.StatusBadRequest, "missing worker identity")
		return
	}
	response, err := service.forwardTaskRequest(request.Context(), http.MethodGet, "/internal/workers/"+workerID+"/tasks", nil, request)
	if err != nil {
		httpx.WriteError(writer, http.StatusServiceUnavailable, err.Error())
		return
	}
	writeForwardedResponse(writer, response)
}

func (service *Service) handleTaskAction(writer http.ResponseWriter, request *http.Request) {
	taskID, action, ok := workerTaskPathInfo(request.URL.Path)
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
	response, err := service.forwardTaskRequest(request.Context(), http.MethodPost, "/internal/tasks/"+taskID+"/"+action, payload, request)
	if err != nil {
		httpx.WriteError(writer, http.StatusServiceUnavailable, err.Error())
		return
	}
	writeForwardedResponse(writer, response)
}

func (service *Service) forwardTaskRequest(ctx context.Context, method string, path string, payload any, inboundRequest *http.Request) (*http.Response, error) {
	var body io.Reader
	if payload != nil {
		encoded, err := json.Marshal(payload)
		if err != nil {
			return nil, err
		}
		body = bytes.NewReader(encoded)
	}
	request, err := http.NewRequestWithContext(ctx, method, service.config.TaskServiceURL+path, body)
	if err != nil {
		return nil, err
	}
	request.Header.Set(httpx.HeaderContentType, httpx.ContentTypeJSON)
	request.Header.Set(httpx.HeaderServiceSecret, service.config.ServiceSharedSecret)
	if requestID := strings.TrimSpace(inboundRequest.Header.Get(httpx.HeaderRequestID)); requestID != "" {
		request.Header.Set(httpx.HeaderRequestID, requestID)
	}
	request.Header.Set(httpx.HeaderUserID, inboundRequest.Header.Get(httpx.HeaderUserID))
	request.Header.Set(httpx.HeaderUserRole, inboundRequest.Header.Get(httpx.HeaderUserRole))
	response, err := service.httpClient.Do(request)
	if err != nil {
		return nil, errors.New("task-service unavailable")
	}
	return response, nil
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

func workerTaskPathInfo(path string) (string, string, bool) {
	trimmed := strings.TrimPrefix(path, "/internal/worker/tasks/")
	parts := strings.Split(strings.Trim(trimmed, "/"), "/")
	if len(parts) != 2 {
		return "", "", false
	}
	return parts[0], parts[1], true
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
