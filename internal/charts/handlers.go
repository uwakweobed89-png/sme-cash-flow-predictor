// internal/charts/handlers.go
package charts

import (
	"time"
	"errors"
	"log/slog"
	"math"
	"net/http"
	"net/url"
	"slices"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/audit"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/authn"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/authz"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/forecastrun"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/httpx"
)

const (
	defaultPositionDays = 90
	defaultFlowPeriods  = 12

	defaultCategoryDays = 30
)

type handlers struct {
	svc    *Service
	logger *slog.Logger
}

// Routes returns the chart routes to mount under /businesses/{business_id}/charts. Every route is wrapped in
// authz.Require with view_charts; limit (when set) is a per-user limiter that runs before it. Charts are
// reads, so nothing here is audited.
func Routes(svc *Service, lookup authz.RoleLookup, auditor audit.Execer, logger *slog.Logger, limit func(http.Handler) http.Handler) func(chi.Router) {
	if auditor == nil {
		panic("charts.Routes: auditor is required (authz.Require audits denials)")
	}
	if logger == nil {
		logger = slog.Default()
	}
	h := &handlers{svc: svc, logger: logger}
	return func(r chi.Router) {
		guarded := r.With(authz.Require(lookup, auditor, logger, authz.ViewCharts))
		if limit != nil {
			guarded = r.With(limit, authz.Require(lookup, auditor, logger, authz.ViewCharts))
		}
		guarded.Get("/cash-position", h.cashPosition)
		guarded.Get("/cash-flow", h.cashFlow)
		guarded.Get("/categories", h.categories)
		guarded.Get("/forecast", h.forecast)
		guarded.Get("/forecast-accuracy", h.accuracy)
	}
}

func (h *handlers) businessID(r *http.Request) uuid.UUID {
	id, _ := authz.BusinessIDFrom(r.Context())
	return id
}

// queryValues returns the single value of each allowed parameter (absent ones are left out). It reports false
// for an unknown parameter or a repeated one, so nothing is silently ignored.
func queryValues(query url.Values, allowed ...string) (map[string]string, bool) {
	out := make(map[string]string, len(allowed))
	for key, values := range query {
		known := false
		for _, name := range allowed {
			known = known || name == key
		}
		if !known || len(values) != 1 {
			return nil, false
		}
		out[key] = values[0]
	}
	return out, true
}

// intInRange parses a decimal integer in [low, high]; an absent value is def.
func intInRange(raw string, present bool, def, low, high int) (int, bool) {
	if !present {
		return def, true
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < low || n > high {
		return 0, false
	}
	return n, true
}

func (h *handlers) cashPosition(w http.ResponseWriter, r *http.Request) {
	values, ok := queryValues(r.URL.Query(), "days", "from", "to")
	if !ok {
		invalid(w, r, "Unknown or repeated query parameter. Use days, or from and to.")
		return
	}
	rawFrom, hasFrom := values["from"]
	rawTo, hasTo := values["to"]
	rawDays, hasDays := values["days"]
	if hasFrom || hasTo {
		if hasFrom != hasTo || hasDays {
			invalid(w, r, "Use from and to together, and not with days.")
			return
		}
		from, errFrom := time.Parse(dateLayout, rawFrom)
		to, errTo := time.Parse(dateLayout, rawTo)
		if errFrom != nil || errTo != nil {
			invalid(w, r, "from and to must be dates written YYYY-MM-DD.")
			return
		}
		out, err := h.svc.CashPositionRange(r.Context(), h.businessID(r), from, to)
		if err != nil {
			h.fail(w, r, err)
			return
		}
		httpx.WriteJSON(w, r, http.StatusOK, out)
		return
	}
	days, ok := intInRange(rawDays, hasDays, defaultPositionDays, MinPositionDays, MaxPositionDays)
	if !ok {
		invalid(w, r, "days must be a whole number from 7 to 365.")
		return
	}
	out, err := h.svc.CashPosition(r.Context(), h.businessID(r), days)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, r, http.StatusOK, out)
}

func (h *handlers) cashFlow(w http.ResponseWriter, r *http.Request) {
	values, ok := queryValues(r.URL.Query(), "period", "periods")
	if !ok {
		invalid(w, r, "Unknown or repeated query parameter. Use period and periods only.")
		return
	}
	period, present := values["period"]
	if !present {
		period = PeriodWeek
	}
	if _, known := periodStep[period]; !known {
		invalid(w, r, "period must be week or month.")
		return
	}
	raw, present := values["periods"]
	periods, ok := intInRange(raw, present, defaultFlowPeriods, MinFlowPeriods, MaxFlowPeriods)
	if !ok {
		invalid(w, r, "periods must be a whole number from 1 to 24.")
		return
	}
	out, err := h.svc.CashFlow(r.Context(), h.businessID(r), period, periods)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, r, http.StatusOK, out)
}

func (h *handlers) categories(w http.ResponseWriter, r *http.Request) {
	values, ok := queryValues(r.URL.Query(), "days", "direction")
	if !ok {
		invalid(w, r, "Unknown or repeated query parameter. Use days and direction only.")
		return
	}
	direction, present := values["direction"]
	if !present {
		direction = DirectionOut
	}
	if direction != DirectionOut && direction != DirectionIn {
		invalid(w, r, "direction must be out or in.")
		return
	}
	raw, present := values["days"]
	days, ok := intInRange(raw, present, defaultCategoryDays, MinCategoryDays, MaxCategoryDays)
	if !ok {
		invalid(w, r, "days must be a whole number from 7 to 365.")
		return
	}
	out, err := h.svc.Categories(r.Context(), h.businessID(r), days, direction)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, r, http.StatusOK, out)
}

func (h *handlers) forecast(w http.ResponseWriter, r *http.Request) {
	values, ok := queryValues(r.URL.Query(), "horizon_days")
	if !ok {
		invalid(w, r, "Unknown or repeated query parameter. Use horizon_days only.")
		return
	}
	raw, present := values["horizon_days"]
	horizon, ok := intInRange(raw, present, DefaultForecastHorizon, 1, math.MaxInt32)
	if !ok || !slices.Contains(forecastrun.AllowedHorizons, horizon) {
		invalid(w, r, "horizon_days must be one of 7, 14, 30 or 90.")
		return
	}
	userID, _ := authn.UserIDFrom(r.Context())
	caller := forecastrun.Caller{UserID: userID, RequestID: httpx.RequestIDFrom(r.Context())}
	out, err := h.svc.Forecast(r.Context(), caller, h.businessID(r), horizon)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, r, http.StatusOK, out)
}

func (h *handlers) accuracy(w http.ResponseWriter, r *http.Request) {
	if _, ok := queryValues(r.URL.Query()); !ok {
		invalid(w, r, "This chart takes no query parameters.")
		return
	}
	out, err := h.svc.Accuracy(r.Context(), h.businessID(r))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, r, http.StatusOK, out)
}

func invalid(w http.ResponseWriter, r *http.Request, message string) {
	httpx.WriteError(w, r, http.StatusBadRequest, "invalid_request", message)
}

// fail maps a service error to a response: a rejected parameter is a 400, anything else a generic 500 with the
// cause logged here only.
func (h *handlers) fail(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, ErrInvalid) {
		invalid(w, r, "A query parameter is out of range.")
		return
	}
	h.logger.Error("request failed", "error", err, "request_id", httpx.RequestIDFrom(r.Context()), "path", r.URL.Path)
	httpx.WriteError(w, r, http.StatusInternalServerError, "internal_error", "Something went wrong. Try again.")
}
