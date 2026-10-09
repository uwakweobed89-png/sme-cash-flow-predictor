package server

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"golang.org/x/time/rate"

	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/audit"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/authn"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/business"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/httpx"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/ratelimit"
)

type Pinger interface {
	Ping(ctx context.Context) error
}

type Deps struct {
	Logger     *slog.Logger
	DB         Pinger
	Verifier   authn.TokenVerifier
	Businesses *business.Service
	Auditor    audit.Execer
	// TrustProxy keys anonymous limits on the last X-Forwarded-For entry instead of RemoteAddr.
	TrustProxy bool
}

const (
	readyTimeout = 2 * time.Second

	anonBurst  = 60 // per client address per minute, failed authentication and /readyz
	userBurst  = 600
	writeBurst = 60
)

func New(deps Deps) http.Handler {
	r := chi.NewRouter()
	r.Use(httpx.RequestID)
	r.Use(httpx.Recover(deps.Logger))

	r.Get("/healthz", func(w http.ResponseWriter, req *http.Request) {
		httpx.WriteJSON(w, req, http.StatusOK, map[string]string{"status": "ok"})
	})

	// /healthz stays unlimited (cheap, no dependencies). /readyz pings the database, so
	// it is limited per client address in its own bucket.
	readyLimit := ratelimit.New(rate.Every(time.Second), anonBurst)
	r.With(ratelimit.Middleware(readyLimit, ipKey(deps.TrustProxy))).Get("/readyz", func(w http.ResponseWriter, req *http.Request) {
		ctx, cancel := context.WithTimeout(req.Context(), readyTimeout)
		defer cancel()
		if err := deps.DB.Ping(ctx); err != nil {
			deps.Logger.Error("readiness check failed", "error", err, "request_id", httpx.RequestIDFrom(req.Context()))
			httpx.WriteError(w, req, http.StatusServiceUnavailable, "service_unavailable", "The service is not ready. Try again shortly.")
			return
		}
		httpx.WriteJSON(w, req, http.StatusOK, map[string]string{"status": "ready"})
	})

	if deps.Verifier != nil && deps.Businesses != nil {
		r.Route("/api/v1", func(api chi.Router) {
			// Authentication failures are charged to the client address, so a flood of
			// bad tokens is limited; valid requests never touch the address bucket.
			failedAuth := ratelimit.New(rate.Every(time.Second), anonBurst)
			api.Use(ratelimit.ChargeOnDeny(failedAuth, ipKey(deps.TrustProxy), func(next http.Handler) http.Handler {
				return authn.Middleware(deps.Verifier, deps.Logger)(next)
			}))
			// Both user limits run before routing and authz and key only on the verified
			// user id, so they are independent of the resource asked about.
			perUser := ratelimit.New(rate.Every(100*time.Millisecond), userBurst)
			writes := ratelimit.New(rate.Every(time.Second), writeBurst)
			api.Use(ratelimit.Middleware(perUser, userKey))
			api.Use(writeLimit(writes))
			api.Get("/me", func(w http.ResponseWriter, req *http.Request) {
				id, _ := authn.UserIDFrom(req.Context())
				httpx.WriteJSON(w, req, http.StatusOK, map[string]string{"user_id": id.String()})
			})
			api.Route("/businesses", business.Routes(deps.Businesses, deps.Businesses, deps.Auditor, deps.Logger))
		})
	}

	r.NotFound(func(w http.ResponseWriter, req *http.Request) {
		httpx.WriteError(w, req, http.StatusNotFound, "not_found", "Not found.")
	})
	r.MethodNotAllowed(func(w http.ResponseWriter, req *http.Request) {
		httpx.WriteError(w, req, http.StatusMethodNotAllowed, "bad_request", "Method not allowed.")
	})
	return r
}

func ipKey(trustProxy bool) func(*http.Request) string {
	return func(req *http.Request) string { return "ip:" + ratelimit.ClientIP(req, trustProxy) }
}

func userKey(req *http.Request) string {
	id, _ := authn.UserIDFrom(req.Context())
	return "user:" + id.String()
}

// writeLimit charges the writes bucket for every method that can change state.
func writeLimit(l *ratelimit.Limiter) func(http.Handler) http.Handler {
	limited := ratelimit.Middleware(l, userKey)
	return func(next http.Handler) http.Handler {
		guarded := limited(next)
		return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			switch req.Method {
			case http.MethodGet, http.MethodHead, http.MethodOptions:
				next.ServeHTTP(w, req)
			default:
				guarded.ServeHTTP(w, req)
			}
		})
	}
}
