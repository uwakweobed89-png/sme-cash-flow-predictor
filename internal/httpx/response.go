package httpx

import (
	"context"
	"encoding/json"
	"net/http"
)

type ctxKey int

const requestIDKey ctxKey = iota

func withRequestID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, requestIDKey, id)
}

func RequestIDFrom(ctx context.Context) string {
	id, _ := ctx.Value(requestIDKey).(string)
	return id
}

type meta struct {
	RequestID string `json:"request_id"`
}

type successBody struct {
	Data any  `json:"data"`
	Meta meta `json:"meta"`
}

type errorDetail struct {
	Code      string `json:"code"`
	Message   string `json:"message"`
	Details   any    `json:"details,omitempty"`
	RequestID string `json:"request_id"`
}

type errorBody struct {
	Error errorDetail `json:"error"`
}

func WriteJSON(w http.ResponseWriter, r *http.Request, status int, data any) {
	writeBody(w, status, successBody{Data: data, Meta: meta{RequestID: RequestIDFrom(r.Context())}})
}

func WriteError(w http.ResponseWriter, r *http.Request, status int, code, message string) {
	writeBody(w, status, errorBody{Error: errorDetail{
		Code:      code,
		Message:   message,
		RequestID: RequestIDFrom(r.Context()),
	}})
}

// WriteErrorDetails is WriteError plus a structured details object (for example row-level CSV errors).
// details must contain only fixed, caller-safe text.
func WriteErrorDetails(w http.ResponseWriter, r *http.Request, status int, code, message string, details any) {
	writeBody(w, status, errorBody{Error: errorDetail{
		Code:      code,
		Message:   message,
		Details:   details,
		RequestID: RequestIDFrom(r.Context()),
	}})
}

func writeBody(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
