package httpx

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
)

const (
	HeaderAuthorization = "Authorization"
	HeaderContentType   = "Content-Type"
	HeaderServiceSecret = "X-Service-Secret"
	HeaderRequestID     = "X-Request-ID"
	HeaderUserID        = "X-User-ID"
	HeaderUserRole      = "X-User-Role"
	ContentTypeJSON     = "application/json"
	BearerTokenPrefix   = "Bearer "
	internalContextUser = contextKey("user")
	internalRequestID   = contextKey("request-id")
)

type contextKey string

type AuthenticatedUser struct {
	UserID string
	Role   string
}

type ErrorResponse struct {
	Error string `json:"error"`
}

func DecodeJSON(request *http.Request, destination any) error {
	if request.Body == nil {
		return errors.New("request body is required")
	}
	decoder := json.NewDecoder(request.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(destination); err != nil {
		return err
	}
	if decoder.More() {
		return errors.New("request body must contain a single JSON object")
	}
	return nil
}

func WriteJSON(writer http.ResponseWriter, statusCode int, payload any) {
	writer.Header().Set(HeaderContentType, ContentTypeJSON)
	writer.WriteHeader(statusCode)
	_ = json.NewEncoder(writer).Encode(payload)
}

func WriteError(writer http.ResponseWriter, statusCode int, message string) {
	WriteJSON(writer, statusCode, ErrorResponse{Error: message})
}

func BearerToken(headerValue string) string {
	if !strings.HasPrefix(headerValue, BearerTokenPrefix) {
		return ""
	}
	return strings.TrimSpace(strings.TrimPrefix(headerValue, BearerTokenPrefix))
}

func WithUser(ctx context.Context, user AuthenticatedUser) context.Context {
	return context.WithValue(ctx, internalContextUser, user)
}

func UserFromContext(ctx context.Context) (AuthenticatedUser, bool) {
	user, ok := ctx.Value(internalContextUser).(AuthenticatedUser)
	return user, ok
}

func WithRequestID(ctx context.Context, requestID string) context.Context {
	return context.WithValue(ctx, internalRequestID, requestID)
}

func RequestIDFromContext(ctx context.Context) (string, bool) {
	requestID, ok := ctx.Value(internalRequestID).(string)
	return requestID, ok && strings.TrimSpace(requestID) != ""
}

func RequestIDFromRequest(request *http.Request) string {
	if request == nil {
		return ""
	}
	if requestID, ok := RequestIDFromContext(request.Context()); ok {
		return requestID
	}
	return strings.TrimSpace(request.Header.Get(HeaderRequestID))
}

func EnsureRequestID(request *http.Request) string {
	if request == nil {
		return newRequestID()
	}
	requestID := strings.TrimSpace(request.Header.Get(HeaderRequestID))
	if requestID == "" {
		requestID = newRequestID()
	}
	request.Header.Set(HeaderRequestID, requestID)
	*request = *request.WithContext(WithRequestID(request.Context(), requestID))
	return requestID
}

func newRequestID() string {
	buffer := make([]byte, 8)
	if _, err := rand.Read(buffer); err != nil {
		return "syncrowd-request-id-unavailable"
	}
	return hex.EncodeToString(buffer)
}
