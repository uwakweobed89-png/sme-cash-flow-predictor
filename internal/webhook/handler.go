// internal/webhook/handler.go
package webhook

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/time/rate"

	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/connections"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/db"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/httpx"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/jobs"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/provider"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/ratelimit"
)

// maxBody bounds what is read before the signature is checked.
const (
	maxBody                    = 64 * 1024
	defaultDeliveriesPerMinute = 1000
)

// Deps are the collaborators of the webhook route.
type Deps struct {
	Registry *provider.Registry
	Queue    *jobs.Queue
	Pool     *pgxpool.Pool
	Logger   *slog.Logger
	// DeliveriesPerMinute caps verified deliveries per provider (0 means 1000, architecture section 11), so
	// a holder of a valid signature cannot enqueue unbounded jobs.
	DeliveriesPerMinute int
}

type eventKey struct{}

// New returns the handler for POST /webhooks/{provider}. The route is unauthenticated, so the provider's
// signature is the only gate: every verification failure (unknown provider aside) gets the same 401, and a
// verified event for an unknown connection gets the same 202 as a known one. Failed verifications are
// charged to failed, keyed by key, so garbage cannot starve a provider's valid deliveries.
func New(d Deps, failed *ratelimit.Limiter, key func(*http.Request) string) http.Handler {
	if d.Logger == nil {
		d.Logger = slog.Default()
	}
	perMinute := d.DeliveriesPerMinute
	if perMinute <= 0 {
		perMinute = defaultDeliveriesPerMinute
	}
	h := &handler{Deps: d, now: time.Now, deliveries: ratelimit.New(rate.Limit(float64(perMinute)/60), perMinute), retryAfter: max(60/perMinute, 1)}
	return ratelimit.ChargeOnDeny(failed, key, h.verify)(http.HandlerFunc(h.enqueue))
}

type handler struct {
	Deps
	now        func() time.Time
	deliveries *ratelimit.Limiter // verified deliveries, keyed by provider
	retryAfter int                // seconds
}

func unauthorized(w http.ResponseWriter, r *http.Request) {
	httpx.WriteError(w, r, http.StatusUnauthorized, "unauthorized", "The webhook could not be verified.")
}

// verify reads the raw body, finds the provider, and lets it check the signature and timestamp.
func (h *handler) verify(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		prov, ok := h.Registry.Get(chi.URLParam(r, "provider"))
		if !ok {
			httpx.WriteError(w, r, http.StatusNotFound, "not_found", "Not found.")
			return
		}
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBody))
		if err != nil {
			unauthorized(w, r)
			return
		}
		event, err := prov.VerifyWebhook(r.Header, body, h.now())
		if err != nil {
			h.Logger.Warn("webhook rejected", "provider", prov.Name(), "request_id", httpx.RequestIDFrom(r.Context()))
			unauthorized(w, r)
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), eventKey{}, verified{prov.Name(), event})))
	})
}

type verified struct {
	provider string
	event    provider.Event
}

// enqueue turns a verified event into at most one sync job. Known, unknown and duplicate events all
// answer 202, so the response reveals nothing about which connections exist.
func (h *handler) enqueue(w http.ResponseWriter, r *http.Request) {
	v := r.Context().Value(eventKey{}).(verified)
	if !h.deliveries.Allow("provider:" + v.provider) {
		w.Header().Set("Retry-After", strconv.Itoa(h.retryAfter))
		httpx.WriteError(w, r, http.StatusTooManyRequests, "rate_limited", "Too many deliveries. Try again shortly.")
		return
	}
	err := db.WithTx(r.Context(), h.Pool, func(tx pgx.Tx) error {
		var one int
		err := tx.QueryRow(r.Context(), `
			SELECT 1 FROM provider_connections
			WHERE id = $1 AND provider = $2 AND deleted_at IS NULL AND status = 'active'`,
			v.event.ConnectionID, v.provider).Scan(&one)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		payload, jobKey := connections.NewSyncJob(v.event.ConnectionID, v.event.WindowStart, v.event.WindowEnd)
		_, _, err = h.Queue.Enqueue(r.Context(), tx, connections.SyncJobType, payload, jobKey, connections.SyncMaxAttempts)
		return err
	})
	if err != nil {
		h.Logger.Error("webhook enqueue failed", "error", err, "request_id", httpx.RequestIDFrom(r.Context()))
		httpx.WriteError(w, r, http.StatusInternalServerError, "internal_error", "Something went wrong. Try again.")
		return
	}
	httpx.WriteJSON(w, r, http.StatusAccepted, map[string]string{"status": "accepted"})
}
