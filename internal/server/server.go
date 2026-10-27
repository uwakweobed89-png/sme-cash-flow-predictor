package server

import (
	"context"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	"golang.org/x/time/rate"

	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/alerts"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/audit"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/authn"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/business"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/connections"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/charts"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/demo"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/forecastrun"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/httpx"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/ledger"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/ratelimit"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/webhook"
)

type Pinger interface {
	Ping(ctx context.Context) error
}

type Deps struct {
	Logger     *slog.Logger
	DB         Pinger
	Verifier   authn.TokenVerifier
	Businesses *business.Service
	Ledger     *ledger.Service
	// Forecasts, when set, mounts the forecast routes under each business.
	Forecasts *forecastrun.Service
	// Alerts, when set, mounts the alert routes under each business.
	Alerts *alerts.Service
	// Charts, when set, mounts the chart series routes under each business.
	Charts *charts.Service
	// Demo, when set, mounts POST /api/v1/demo/business.
	Demo *demo.Service
	// Connections, when set, mounts the provider connection routes under each business.
	Connections *connections.Service
	// Webhooks, when set, mounts POST /webhooks/{provider}. The route is unauthenticated: the provider's
	// signature is its only gate.
	Webhooks *webhook.Deps
	Auditor  audit.Execer
	// TrustProxy keys anonymous limits on the last X-Forwarded-For entry instead of RemoteAddr.
	TrustProxy bool
}

const (
	readyTimeout  = 2 * time.Second
	readyCacheTTL = 3 * time.Second

	anonBurst  = 60 // per client address per minute, failed authentication only
	userBurst  = 600
	writeBurst = 60

	// forecastRunBurst and forecastRunInterval allow 10 runs, then one every 6 seconds (10 a minute) per user.
	// My default, not an owner decision.
	forecastRunBurst    = 10
	forecastRunInterval = 6 * time.Second

	// chartsInterval and chartsBurst allow 20 chart reads, then one a second (60 a minute) per user. Chart
	// queries scan the ledger, so reads get their own bucket. My default, not an owner decision.
	chartsBurst    = 20
	chartsInterval = time.Second

	// demoBurst and demoInterval allow 3 demo requests, then one every 20 seconds (3 a minute) per user.
	demoBurst    = 3
	demoInterval = 20 * time.Second
)

func New(deps Deps) http.Handler {
	r := chi.NewRouter()
	r.Use(httpx.RequestID)
	r.Use(httpx.Recover(deps.Logger))

	r.Get("/healthz", func(w http.ResponseWriter, req *http.Request) {
		httpx.WriteJSON(w, req, http.StatusOK, map[string]string{"status": "ok"})
	})

	// Neither health endpoint is rate limited: behind a proxy all outsiders can share one
	// client address, so a limit here would let anyone make the probe fail. /readyz instead
	// caches the database ping so outside traffic cannot turn it into database load.
	ready := &readiness{ping: deps.DB.Ping, ttl: readyCacheTTL, now: time.Now}
	r.Get("/readyz", func(w http.ResponseWriter, req *http.Request) {
		if err := ready.check(req.Context()); err != nil {
			deps.Logger.Error("readiness check failed", "error", err, "request_id", httpx.RequestIDFrom(req.Context()))
			httpx.WriteError(w, req, http.StatusServiceUnavailable, "service_unavailable", "The service is not ready. Try again shortly.")
			return
		}
		httpx.WriteJSON(w, req, http.StatusOK, map[string]string{"status": "ready"})
	})

	if deps.Verifier != nil && deps.Businesses != nil {
		if deps.Auditor == nil {
			panic("server.New: Auditor is required when the API is mounted")
		}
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
			var mounts []func(chi.Router)
			if deps.Ledger != nil {
				mounts = append(mounts, ledger.Routes(deps.Ledger, deps.Businesses, deps.Auditor, deps.Logger))
			}
			if deps.Forecasts != nil {
				// Runs do real work, so each user gets a tighter limit than the general write bucket.
				runs := ratelimit.New(rate.Every(forecastRunInterval), forecastRunBurst)
				mounts = append(mounts, forecastrun.Routes(deps.Forecasts, deps.Businesses, deps.Auditor, deps.Logger, ratelimit.Middleware(runs, userKey)))
			}
			if deps.Alerts != nil {
				mounts = append(mounts, alerts.Routes(deps.Alerts, deps.Businesses, deps.Auditor, deps.Logger))
			}
			if deps.Charts != nil {
				chartReads := ratelimit.New(rate.Every(chartsInterval), chartsBurst)
				mounts = append(mounts, func(r chi.Router) {
					r.Route("/charts", charts.Routes(deps.Charts, deps.Businesses, deps.Auditor, deps.Logger, ratelimit.Middleware(chartReads, userKey)))
				})
			}
			if deps.Connections != nil {
				mounts = append(mounts, connections.Routes(deps.Connections, deps.Businesses, deps.Auditor, deps.Logger))
			}
			if deps.Demo != nil {
				// Building a demo writes hundreds of rows, so each user gets a tight limit of their own.
				demoCreates := ratelimit.New(rate.Every(demoInterval), demoBurst)
				demo.Routes(deps.Demo, deps.Logger, ratelimit.Middleware(demoCreates, userKey))(api)
			}
			api.Route("/businesses", business.Routes(deps.Businesses, deps.Businesses, deps.Auditor, deps.Logger, mounts...))
		})
	}

	if deps.Webhooks != nil {
		d := *deps.Webhooks
		if d.Logger == nil {
			d.Logger = deps.Logger
		}
		// Only failed verifications are charged, so garbage from a shared address cannot block valid deliveries.
		failed := ratelimit.New(rate.Every(time.Second), anonBurst)
		r.Post("/webhooks/{provider}", webhook.New(d, failed, ipKey(deps.TrustProxy)).ServeHTTP)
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

// readiness caches the last ping result (success or failure) for ttl, so many probes
// share one database round trip. The mutex is held during the ping, which is bounded
// by readyTimeout, so concurrent callers wait for the in-flight result instead of piling on.
type readiness struct {
	ping func(context.Context) error
	ttl  time.Duration
	now  func() time.Time

	mu      sync.Mutex
	checked time.Time
	last    error
}

func (r *readiness) check(ctx context.Context) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.checked.IsZero() && r.now().Sub(r.checked) < r.ttl {
		return r.last
	}
	// The caller going away must not poison the cached result for the next probe.
	pingCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), readyTimeout)
	defer cancel()
	r.last = r.ping(pingCtx)
	r.checked = r.now()
	return r.last
}
