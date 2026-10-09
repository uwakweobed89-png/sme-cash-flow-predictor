package server

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/httpx"
)

type Pinger interface {
	Ping(ctx context.Context) error
}

type Deps struct {
	Logger *slog.Logger
	DB     Pinger
}

const readyTimeout = 2 * time.Second

func New(deps Deps) http.Handler {
	r := chi.NewRouter()
	r.Use(httpx.RequestID)
	r.Use(httpx.Recover(deps.Logger))

	r.Get("/healthz", func(w http.ResponseWriter, req *http.Request) {
		httpx.WriteJSON(w, req, http.StatusOK, map[string]string{"status": "ok"})
	})

	r.Get("/readyz", func(w http.ResponseWriter, req *http.Request) {
		ctx, cancel := context.WithTimeout(req.Context(), readyTimeout)
		defer cancel()
		if err := deps.DB.Ping(ctx); err != nil {
			deps.Logger.Error("readiness check failed", "error", err, "request_id", httpx.RequestIDFrom(req.Context()))
			httpx.WriteError(w, req, http.StatusServiceUnavailable, "service_unavailable", "The service is not ready. Try again shortly.")
			return
		}
		httpx.WriteJSON(w, req, http.StatusOK, map[string]string{"status": "ready"})
	})

	r.NotFound(func(w http.ResponseWriter, req *http.Request) {
		httpx.WriteError(w, req, http.StatusNotFound, "not_found", "Not found.")
	})
	r.MethodNotAllowed(func(w http.ResponseWriter, req *http.Request) {
		httpx.WriteError(w, req, http.StatusMethodNotAllowed, "bad_request", "Method not allowed.")
	})
	return r
}
