// internal/forecastrun/handlers.go
package forecastrun

import (
	"errors"
	"log/slog"
	"net/http"
	"slices"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/audit"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/authn"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/authz"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/httpx"
)

type handlers struct {
	svc     *Service
	auditor audit.Execer
	logger  *slog.Logger
}

// response is a run as the API shows it. Experimental is always true for now: the baseline does not beat
// predicting zero on the seeded data (docs/forecast-backtest.md), so clients must not present it as a
// trusted forecast. Drop the flag only once a model has beaten the benchmarks on real data.
type response struct {
	Run
	Experimental bool `json:"experimental"`
}

// Routes returns the forecast routes to mount under /businesses/{business_id}. Every route is wrapped in
// authz.Require. runLimit, when set, runs before authorization on POST only, so a flood of runs is
// limited whatever business it names.
func Routes(svc *Service, lookup authz.RoleLookup, auditor audit.Execer, logger *slog.Logger, runLimit func(http.Handler) http.Handler) func(chi.Router) {
	if auditor == nil {
		panic("forecastrun.Routes: auditor is required (denied runs must be audited)")
	}
	if logger == nil {
		logger = slog.Default()
	}
	h := &handlers{svc: svc, auditor: auditor, logger: logger}
	req := func(a authz.Action) func(http.Handler) http.Handler {
		return authz.Require(lookup, auditor, logger, a)
	}
	return func(r chi.Router) {
		post := r.With(req(authz.RunForecast))
		if runLimit != nil {
			post = r.With(runLimit, req(authz.RunForecast))
		}
		post.Post("/forecasts", h.run)
		r.With(req(authz.ViewForecast)).Get("/forecasts/latest", h.latest)
	}
}

type runBody struct {
	HorizonDays int `json:"horizon_days"`
}

func (h *handlers) caller(r *http.Request) Caller {
	userID, _ := authn.UserIDFrom(r.Context())
	return Caller{UserID: userID, RequestID: httpx.RequestIDFrom(r.Context())}
}

func (h *handlers) businessID(r *http.Request) uuid.UUID {
	id, _ := authz.BusinessIDFrom(r.Context())
	return id
}

func badHorizon(w http.ResponseWriter, r *http.Request) {
	httpx.WriteError(w, r, http.StatusBadRequest, "invalid_request", "horizon_days must be one of 7, 14, 30 or 90.")
}

func (h *handlers) run(w http.ResponseWriter, r *http.Request) {
	var body runBody
	if err := httpx.DecodeJSON(w, r, &body); err != nil {
		httpx.WriteDecodeError(w, r, err)
		return
	}
	if !slices.Contains(AllowedHorizons, body.HorizonDays) {
		badHorizon(w, r)
		return
	}
	run, err := h.svc.Run(r.Context(), h.caller(r), h.businessID(r), body.HorizonDays)
	if err != nil {
		h.fail(w, r, err, true)
		return
	}
	status := http.StatusOK
	if run.Created {
		status = http.StatusCreated
	}
	httpx.WriteJSON(w, r, status, response{Run: run, Experimental: true})
}

func (h *handlers) latest(w http.ResponseWriter, r *http.Request) {
	values := r.URL.Query()["horizon_days"]
	if len(values) != 1 {
		badHorizon(w, r)
		return
	}
	horizon, err := strconv.Atoi(values[0])
	// Atoi also accepts "+30" and "030"; only the plain digits are valid.
	if err != nil || strconv.Itoa(horizon) != values[0] || !slices.Contains(AllowedHorizons, horizon) {
		badHorizon(w, r)
		return
	}
	run, err := h.svc.Latest(r.Context(), h.caller(r), h.businessID(r), horizon)
	if err != nil {
		h.fail(w, r, err, false)
		return
	}
	httpx.WriteJSON(w, r, http.StatusOK, response{Run: run, Experimental: true})
}

// fail maps a service error to a response. An unknown business and a missing membership are the same
// 404, so a caller cannot tell which business ids exist. Anything unexpected is a generic 500 with the
// cause logged here only.
func (h *handlers) fail(w http.ResponseWriter, r *http.Request, err error, stateChanging bool) {
	switch {
	case errors.Is(err, ErrNotFound), errors.Is(err, authz.ErrNoMembership):
		httpx.WriteError(w, r, http.StatusNotFound, "not_found", "Not found.")
	case errors.Is(err, ErrForbidden):
		if stateChanging {
			h.auditDenied(r)
		}
		httpx.WriteError(w, r, http.StatusForbidden, "forbidden", "You do not have permission to do this.")
	case errors.Is(err, ErrBadHorizon):
		badHorizon(w, r)
	case errors.Is(err, ErrInsufficientHistory):
		httpx.WriteError(w, r, http.StatusUnprocessableEntity, "unprocessable",
			"There is not enough recent activity to forecast. Import at least 8 weeks of transactions, including some in the last 2 weeks, and try again.")
	case errors.Is(err, ErrRunLimitToday):
		var limited *RunLimitError
		if errors.As(err, &limited) {
			w.Header().Set("Retry-After", strconv.Itoa(int(limited.RetryAfter.Seconds())))
		}
		httpx.WriteError(w, r, http.StatusTooManyRequests, "rate_limited", "Too many new forecasts were stored for this business in the last 24 hours. Try again after the wait in the Retry-After header.")
	case errors.Is(err, ErrTooManyRuns):
		httpx.WriteError(w, r, http.StatusConflict, "conflict", "This business has reached its limit of stored forecasts.")
	default:
		var logged error = err
		var internal *internalError
		if errors.As(err, &internal) && internal.cause != nil {
			logged = internal.cause
		}
		h.logger.Error("request failed", "error", logged, "request_id", httpx.RequestIDFrom(r.Context()), "path", r.URL.Path)
		httpx.WriteError(w, r, http.StatusInternalServerError, "internal_error", "Something went wrong. Try again.")
	}
}

// auditDenied records a denial the service found (a role changed after the middleware ran), outside the
// rolled-back service transaction. It uses the same entity shape as authz.Require so one query finds both. A failed write is logged and never changes the response.
func (h *handlers) auditDenied(r *http.Request) {
	userID, ok := authn.UserIDFrom(r.Context())
	if !ok {
		return
	}
	businessID := h.businessID(r)
	if err := audit.WriteDetached(r.Context(), h.auditor, audit.Event{
		BusinessID: &businessID, UserID: &userID, EntityType: "business", EntityID: businessID.String(),
		Action: string(authz.RunForecast), Result: audit.ResultDenied, RequestID: httpx.RequestIDFrom(r.Context()),
	}); err != nil {
		h.logger.Error("audit write failed", "error", err, "request_id", httpx.RequestIDFrom(r.Context()))
	}
}
