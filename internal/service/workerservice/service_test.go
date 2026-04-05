package workerservice

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"syncrowd/internal/platform/config"
	"syncrowd/internal/platform/httpx"
	"syncrowd/internal/platform/observability"
)

func TestRequireInternalRejectsWrongSecret(t *testing.T) {
	service := &Service{logger: slog.Default(), config: config.Load()}
	handler := service.requireInternal(http.HandlerFunc(service.handleHeartbeat))
	request := httptest.NewRequest(http.MethodPost, "/internal/worker/heartbeat", bytes.NewBufferString(`{}`))
	request.Header.Set(httpx.HeaderRequestID, "wrong-secret-001")
	request.Header.Set(httpx.HeaderServiceSecret, "wrong-secret")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("expected status %d, got %d", http.StatusUnauthorized, response.Code)
	}
}

func TestRequireInternalRejectsMissingSecretWithStructuredError(t *testing.T) {
	service := &Service{logger: slog.Default(), config: config.Load(), metrics: observability.NewCollector("worker-service-test")}
	handler := service.Routes()
	request := httptest.NewRequest(http.MethodPost, "/internal/worker/heartbeat", bytes.NewBufferString(`{}`))
	request.Header.Set(httpx.HeaderRequestID, "missing-secret-001")
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusUnauthorized {
		t.Fatalf("expected status %d, got %d", http.StatusUnauthorized, response.Code)
	}
	if got := response.Header().Get(httpx.HeaderRequestID); got != "missing-secret-001" {
		t.Fatalf("expected request ID header %q, got %q", "missing-secret-001", got)
	}
	var payload map[string]string
	if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if payload["error"] != "invalid internal service secret" {
		t.Fatalf("expected invalid internal service secret error, got %q", payload["error"])
	}
}
