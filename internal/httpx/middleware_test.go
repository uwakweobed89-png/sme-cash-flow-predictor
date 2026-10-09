package httpx

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRequestIDGeneratesWhenMissing(t *testing.T) {
	var seen string
	h := RequestID(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = RequestIDFrom(r.Context())
	}))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if len(seen) < 16 {
		t.Fatalf("expected a generated id, got %q", seen)
	}
	if rec.Header().Get("X-Request-ID") != seen {
		t.Fatalf("response header should echo the id")
	}
}

func TestRequestIDKeepsSafeClientValue(t *testing.T) {
	var seen string
	h := RequestID(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = RequestIDFrom(r.Context())
	}))
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("X-Request-ID", "abc-123_DEF")
	h.ServeHTTP(httptest.NewRecorder(), req)
	if seen != "abc-123_DEF" {
		t.Fatalf("safe id should be kept, got %q", seen)
	}
}

func TestRequestIDReplacesUnsafeClientValue(t *testing.T) {
	cases := map[string]string{
		"newline":  "abc\nforged log line",
		"too long": strings.Repeat("a", 5000),
		"spaces":   "has spaces",
	}
	for name, value := range cases {
		t.Run(name, func(t *testing.T) {
			var seen string
			h := RequestID(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				seen = RequestIDFrom(r.Context())
			}))
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			req.Header["X-Request-Id"] = []string{value}
			h.ServeHTTP(httptest.NewRecorder(), req)
			if seen == value || strings.ContainsAny(seen, "\n ") || len(seen) > 64 {
				t.Fatalf("unsafe id was not replaced: %q", seen)
			}
		})
	}
}

func TestRecoverReturnsEnvelopeWithoutInternals(t *testing.T) {
	var logs bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&logs, nil))
	h := RequestID(Recover(logger)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		panic("secret internal detail")
	})))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d", rec.Code)
	}
	if strings.Contains(rec.Body.String(), "secret internal detail") {
		t.Fatalf("panic text leaked to the client: %s", rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "internal_error") {
		t.Fatalf("expected internal_error code: %s", rec.Body.String())
	}
	if !strings.Contains(logs.String(), "secret internal detail") {
		t.Fatalf("panic detail should be logged server-side")
	}
}
