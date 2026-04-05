package httpx

import (
	"net/http/httptest"
	"testing"
)

func TestEnsureRequestIDGeneratesAndPersistsHeaderAndContext(t *testing.T) {
	request := httptest.NewRequest("GET", "/healthz", nil)

	requestID := EnsureRequestID(request)
	if requestID == "" {
		t.Fatal("expected generated request ID")
	}
	if got := request.Header.Get(HeaderRequestID); got != requestID {
		t.Fatalf("expected header request ID %q, got %q", requestID, got)
	}
	if got := RequestIDFromRequest(request); got != requestID {
		t.Fatalf("expected request context request ID %q, got %q", requestID, got)
	}
}

func TestEnsureRequestIDPreservesExistingHeader(t *testing.T) {
	request := httptest.NewRequest("GET", "/healthz", nil)
	request.Header.Set(HeaderRequestID, "demo-id")

	requestID := EnsureRequestID(request)
	if requestID != "demo-id" {
		t.Fatalf("expected existing request ID to be preserved, got %q", requestID)
	}
}
