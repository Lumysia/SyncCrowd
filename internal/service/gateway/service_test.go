package gateway

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"syncrowd/internal/model"
	"syncrowd/internal/platform/auth"
	"syncrowd/internal/platform/config"
	"syncrowd/internal/platform/httpx"
	"syncrowd/internal/service/workerservice"
)

func TestValidateCredentialsRejectsMalformedEmail(t *testing.T) {
	service := &Service{config: config.Load()}
	message := service.validateCredentials(credentialsRequest{Email: "not-an-email", Password: "Password123!"})
	if message == "" {
		t.Fatal("expected email validation error")
	}
}

func TestWorkerSubmitRejectsMissingResultText(t *testing.T) {
	cfg := config.Load()
	cfg.JWTSecret = "test-jwt-secret"
	service := &Service{logger: slog.Default(), config: cfg}
	handler := service.requireRole("worker", http.HandlerFunc(service.handleWorkerTaskAction))
	token, err := service.buildSessionForTest("worker-1", "worker")
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodPost, "/v1/worker/tasks/task-1/submit", bytes.NewBufferString(`{"resultText":""}`))
	request.Header.Set("Authorization", "Bearer "+token)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusBadRequest {
		t.Fatalf("expected status %d, got %d", http.StatusBadRequest, response.Code)
	}
}

func TestRequireRoleRejectsWrongRoleForWorkerRoute(t *testing.T) {
	cfg := config.Load()
	cfg.JWTSecret = "test-jwt-secret"
	service := New(slog.Default(), cfg, nil)
	handler := service.Routes()
	token, err := service.buildSessionForTest("requester-1", model.RoleRequester)
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodGet, "/v1/worker/tasks/open", nil)
	request.Header.Set(httpx.HeaderAuthorization, "Bearer "+token)
	request.Header.Set(httpx.HeaderRequestID, "wrong-role-001")
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusForbidden {
		t.Fatalf("expected status %d, got %d", http.StatusForbidden, response.Code)
	}
	if got := response.Header().Get(httpx.HeaderRequestID); got != "wrong-role-001" {
		t.Fatalf("expected request ID header to be preserved, got %q", got)
	}
	var payload map[string]string
	if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if payload["error"] != "insufficient role" {
		t.Fatalf("expected insufficient role error, got %q", payload["error"])
	}
}

func TestGatewayWorkerTaskClaimIntegrationPreservesRequestIDAndSingleWinner(t *testing.T) {
	type capturedRequest struct {
		requestID string
		userID    string
		userRole  string
	}

	var (
		mutex           sync.Mutex
		taskClaimed      bool
		successCount     int
		conflictCount    int
		capturedRequests []capturedRequest
	)

	taskServer := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.URL.Path != "/internal/tasks/task-1/claim" {
			http.NotFound(writer, request)
			return
		}
		if request.Header.Get(httpx.HeaderServiceSecret) != "shared-secret" {
			httpx.WriteError(writer, http.StatusUnauthorized, "invalid internal service secret")
			return
		}

		mutex.Lock()
		capturedRequests = append(capturedRequests, capturedRequest{
			requestID: request.Header.Get(httpx.HeaderRequestID),
			userID:    request.Header.Get(httpx.HeaderUserID),
			userRole:  request.Header.Get(httpx.HeaderUserRole),
		})
		alreadyClaimed := taskClaimed
		if !taskClaimed {
			taskClaimed = true
			successCount++
		} else {
			conflictCount++
		}
		mutex.Unlock()

		writer.Header().Set(httpx.HeaderRequestID, request.Header.Get(httpx.HeaderRequestID))
		writer.Header().Set(httpx.HeaderContentType, httpx.ContentTypeJSON)
		if alreadyClaimed {
			writer.WriteHeader(http.StatusConflict)
			_, _ = writer.Write([]byte(`{"error":"task is not available for claim"}`))
			return
		}
		writer.WriteHeader(http.StatusOK)
		_, _ = writer.Write([]byte(`{"id":"task-1","status":"claimed","claimedBy":"worker-1"}`))
	}))
	defer taskServer.Close()

	workerCfg := config.Load()
	workerCfg.ServiceSharedSecret = "shared-secret"
	workerCfg.TaskServiceURL = taskServer.URL
	workerCfg.ServiceName = "worker-service-test"
	workerService := workerservice.New(slog.Default(), workerCfg, nil)
	workerServer := httptest.NewServer(workerService.Routes())
	defer workerServer.Close()

	gatewayCfg := config.Load()
	gatewayCfg.JWTSecret = "test-jwt-secret"
	gatewayCfg.ServiceSharedSecret = "shared-secret"
	gatewayCfg.WorkerServiceURL = workerServer.URL
	gatewayCfg.TaskServiceURL = taskServer.URL
	gatewayCfg.ServiceName = "gateway-test"
	gatewayService := New(slog.Default(), gatewayCfg, nil)
	gatewayHandler := gatewayService.Routes()

	token, err := gatewayService.buildSessionForTest("worker-1", model.RoleWorker)
	if err != nil {
		t.Fatal(err)
	}

	requestCount := 12
	statuses := make(chan int, requestCount)
	responseRequestIDs := make(chan string, requestCount)
	var waitGroup sync.WaitGroup
	for index := 0; index < requestCount; index++ {
		waitGroup.Add(1)
		go func(index int) {
			defer waitGroup.Done()
			request := httptest.NewRequest(http.MethodPost, "/v1/worker/tasks/task-1/claim", bytes.NewBufferString(`{}`))
			request.Header.Set(httpx.HeaderAuthorization, "Bearer "+token)
			requestID := "claim-hop-" + time.Unix(0, int64(index+1)).UTC().Format("150405.000000000")
			request.Header.Set(httpx.HeaderRequestID, requestID)
			response := httptest.NewRecorder()

			gatewayHandler.ServeHTTP(response, request)

			statuses <- response.Code
			responseRequestIDs <- response.Header().Get(httpx.HeaderRequestID)
		}(index)
	}
	waitGroup.Wait()
	close(statuses)
	close(responseRequestIDs)

	observedOK := 0
	observedConflict := 0
	for status := range statuses {
		switch status {
		case http.StatusOK:
			observedOK++
		case http.StatusConflict:
			observedConflict++
		default:
			t.Fatalf("unexpected status %d", status)
		}
	}
	if observedOK != 1 {
		t.Fatalf("expected exactly one success, got %d", observedOK)
	}
	if observedConflict != requestCount-1 {
		t.Fatalf("expected %d conflicts, got %d", requestCount-1, observedConflict)
	}
	for requestID := range responseRequestIDs {
		if requestID == "" {
			t.Fatal("expected gateway response to include request ID")
		}
	}

	mutex.Lock()
	defer mutex.Unlock()
	if len(capturedRequests) != requestCount {
		t.Fatalf("expected %d forwarded requests, got %d", requestCount, len(capturedRequests))
	}
	if successCount != 1 {
		t.Fatalf("expected exactly one backend success, got %d", successCount)
	}
	if conflictCount != requestCount-1 {
		t.Fatalf("expected %d backend conflicts, got %d", requestCount-1, conflictCount)
	}
	for _, captured := range capturedRequests {
		if captured.requestID == "" {
			t.Fatal("expected forwarded request ID")
		}
		if captured.userID != "worker-1" {
			t.Fatalf("expected forwarded user ID worker-1, got %q", captured.userID)
		}
		if captured.userRole != model.RoleWorker {
			t.Fatalf("expected forwarded user role %q, got %q", model.RoleWorker, captured.userRole)
		}
	}
}

func (service *Service) buildSessionForTest(userID string, role string) (string, error) {
	claims := auth.TokenClaims{UserID: userID, Role: role, ExpiresAt: time.Now().Add(time.Hour)}
	return auth.GenerateToken(service.config.JWTSecret, claims)
}
