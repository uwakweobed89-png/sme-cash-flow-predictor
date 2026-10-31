// internal/alerts/handlers.go
package alerts

import (
	"errors"
	"log/slog"
	"net/http"
	"slices"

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

// listResponse wraps the list so the JSON is an object and can grow fields later.
type listResponse struct {
	Alerts []Alert `json:"alerts"`
}

// ackRequest is the acknowledge body: the severity the user saw when they decided to acknowledge.
type ackRequest struct {
	ExpectedSeverity string `json:"expected_severity"`
}

// severityChangedDetails is the 409 details object: the alert as it is now.
type severityChangedDetails struct {
	Alert Alert `json:"alert"`
}

// Routes returns the alert routes to mount under /businesses/{business_id}. Every route is wrapped in
// authz.Require.
func Routes(svc *Service, lookup authz.RoleLookup, auditor audit.Execer, logger *slog.Logger) func(chi.Router) {
	if auditor == nil {
		panic("alerts.Routes: auditor is required (denied acknowledgements must be audited)")
	}
	if logger == nil {
		logger = slog.Default()
	}
	h := &handlers{svc: svc, auditor: auditor, logger: logger}
	req := func(a authz.Action) func(http.Handler) http.Handler {
		return authz.Require(lookup, auditor, logger, a)
	}
	return func(r chi.Router) {
		r.With(req(authz.ViewAlerts)).Get("/alerts", h.list)
		r.With(req(authz.AcknowledgeAlert)).Post("/alerts/{alert_id}/ack", h.acknowledge)
	}
}

func (h *handlers) businessID(r *http.Request) uuid.UUID {
	id, _ := authz.BusinessIDFrom(r.Context())
	return id
}

// listStatuses returns the statuses to list: one validated value, or open plus acknowledged by default.
func listStatuses(r *http.Request) ([]string, bool) {
	values, present := r.URL.Query()["status"]
	if !present {
		return []string{StatusOpen, StatusAcknowledged}, true
	}
	if len(values) != 1 || !slices.Contains([]string{StatusOpen, StatusAcknowledged, StatusResolved}, values[0]) {
		return nil, false
	}
	return values, true
}

func (h *handlers) list(w http.ResponseWriter, r *http.Request) {
	statuses, ok := listStatuses(r)
	if !ok {
		httpx.WriteError(w, r, http.StatusBadRequest, "invalid_request", "status must be one of open, acknowledged or resolved.")
		return
	}
	alerts, err := h.svc.List(r.Context(), h.businessID(r), statuses)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, r, http.StatusOK, listResponse{Alerts: alerts})
}

func (h *handlers) acknowledge(w http.ResponseWriter, r *http.Request) {
	alertID, err := uuid.Parse(chi.URLParam(r, "alert_id"))
	if err != nil {
		h.fail(w, r, ErrNotFound)
		return
	}
	var body ackRequest
	if err := httpx.DecodeJSON(w, r, &body); err != nil {
		httpx.WriteDecodeError(w, r, err)
		return
	}
	if body.ExpectedSeverity != SeverityWarning && body.ExpectedSeverity != SeverityCritical {
		httpx.WriteError(w, r, http.StatusBadRequest, "invalid_request", "expected_severity must be warning or critical.")
		return
	}
	userID, _ := authn.UserIDFrom(r.Context())
	alert, err := h.svc.Acknowledge(r.Context(), Caller{UserID: userID, RequestID: httpx.RequestIDFrom(r.Context())}, h.businessID(r), alertID, body.ExpectedSeverity)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, r, http.StatusOK, alert)
}

// fail maps a service error to a response. An unknown business, a missing membership, an unknown alert and
// an alert of another business are all the same 404. Anything unexpected is a generic 500 with the cause
// logged here only.
func (h *handlers) fail(w http.ResponseWriter, r *http.Request, err error) {
	var changed *SeverityChangedError
	switch {
	case errors.As(err, &changed):
		httpx.WriteErrorDetails(w, r, http.StatusConflict, "severity_changed",
			"This alert changed since you opened it. Review it and acknowledge again.", severityChangedDetails{Alert: changed.Current})
	case errors.Is(err, ErrNotFound), errors.Is(err, authz.ErrNoMembership):
		httpx.WriteError(w, r, http.StatusNotFound, "not_found", "Not found.")
	case errors.Is(err, ErrForbidden):
		h.auditDenied(r)
		httpx.WriteError(w, r, http.StatusForbidden, "forbidden", "You do not have permission to do this.")
	case errors.Is(err, ErrResolved):
		httpx.WriteError(w, r, http.StatusConflict, "conflict", "This alert is already resolved.")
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
// rolled-back service transaction. It uses the same entity shape as authz.Require so one query finds both.
// A failed write is logged and never changes the response.
func (h *handlers) auditDenied(r *http.Request) {
	userID, ok := authn.UserIDFrom(r.Context())
	if !ok {
		return
	}
	businessID := h.businessID(r)
	if err := audit.WriteDetached(r.Context(), h.auditor, audit.Event{
		BusinessID: &businessID, UserID: &userID, EntityType: "business", EntityID: businessID.String(),
		Action: string(authz.AcknowledgeAlert), Result: audit.ResultDenied, RequestID: httpx.RequestIDFrom(r.Context()),
	}); err != nil {
		h.logger.Error("audit write failed", "error", err, "request_id", httpx.RequestIDFrom(r.Context()))
	}
}
