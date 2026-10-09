package server

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type fakePinger struct{ err error }

func (f fakePinger) Ping(context.Context) error { return f.err }

type slowPinger struct{}

func (slowPinger) Ping(ctx context.Context) error {
	<-ctx.Done()
	return ctx.Err()
}

func newTestServer(p Pinger) http.Handler {
	return New(Deps{Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), DB: p})
}

func TestHealthzAlwaysOK(t *testing.T) {
	rec := httptest.NewRecorder()
	newTestServer(fakePinger{err: errors.New("db down")}).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("healthz = %d", rec.Code)
	}
}

func TestReadyzOKWhenDatabaseUp(t *testing.T) {
	rec := httptest.NewRecorder()
	newTestServer(fakePinger{}).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/readyz", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("readyz = %d", rec.Code)
	}
}

func TestReadyz503WhenDatabaseDown(t *testing.T) {
	rec := httptest.NewRecorder()
	newTestServer(fakePinger{err: errors.New("connection refused")}).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/readyz", nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("readyz = %d", rec.Code)
	}
	if body := rec.Body.String(); strings.Contains(body, "connection refused") {
		t.Fatalf("driver error leaked to client: %s", body)
	}
}

func TestReadyzTimesOutInsteadOfHanging(t *testing.T) {
	start := time.Now()
	rec := httptest.NewRecorder()
	newTestServer(slowPinger{}).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/readyz", nil))
	if elapsed := time.Since(start); elapsed > 4*time.Second {
		t.Fatalf("readyz took %s", elapsed)
	}
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("readyz = %d", rec.Code)
	}
}

func TestUnknownRouteUsesErrorEnvelope(t *testing.T) {
	rec := httptest.NewRecorder()
	newTestServer(fakePinger{}).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/nope", nil))
	if rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), `"not_found"`) {
		t.Fatalf("unexpected: %d %s", rec.Code, rec.Body.String())
	}
}
