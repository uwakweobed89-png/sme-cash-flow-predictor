// internal/connections/handlers.go
package connections

import (
	"errors"
	"log/slog"
	"net/http"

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

// Routes returns the connection routes to mount under /businesses/{business_id}. Every route is wrapped
// in authz.Require, which authorizes the request and writes the denied audit row for state changes.
func Routes(svc *Service, lookup authz.RoleLookup, auditor audit.Execer, logger *slog.Logger) func(chi.Router) {
	if auditor == nil {
		panic("connections.Routes: auditor is required (denied writes must be audited)")
	}
	if logger == nil {
		logger = slog.Default()
	}
	h := &handlers{svc: svc, auditor: auditor, logger: logger}
	req := func(a authz.Action) func(http.Handler) http.Handler {
		return authz.Require(lookup, auditor, logger, a)
	}
	return func(r chi.Router) {
		r.With(req(authz.ConnectProvider)).Post("/connections", h.create)
		r.With(req(authz.ViewProviderConnection)).Get("/connections", h.list)
		r.With(req(authz.TriggerManualSync)).Post("/connections/{connection_id}/sync", h.sync)
	}
}

type createBody struct {
	AccountID   uuid.UUID `json:"account_id"`
	Provider    string    `json:"provider"`
	ExternalRef string    `json:"external_ref"`
}

func (h *handlers) caller(r *http.Request) Caller {
	userID, _ := authn.UserIDFrom(r.Context())
	return Caller{UserID: userID, RequestID: httpx.RequestIDFrom(r.Context())}
}

func (h *handlers) businessID(r *http.Request) uuid.UUID {
	id, _ := authz.BusinessIDFrom(r.Context())
	return id
}

func (h *handlers) create(w http.ResponseWriter, r *http.Request) {
	var body createBody
	if err := httpx.DecodeJSON(w, r, &body); err != nil {
		httpx.WriteDecodeError(w, r, err)
		return
	}
	conn, err := h.svc.Create(r.Context(), h.caller(r), h.businessID(r), body.AccountID, body.Provider, body.ExternalRef)
	if err != nil {
		h.fail(w, r, err, authz.ConnectProvider, "")
		return
	}
	httpx.WriteJSON(w, r, http.StatusCreated, conn)
}

func (h *handlers) list(w http.ResponseWriter, r *http.Request) {
	conns, err := h.svc.List(r.Context(), h.businessID(r))
	if err != nil {
		h.fail(w, r, err, "", "")
		return
	}
	httpx.WriteJSON(w, r, http.StatusOK, conns)
}

func (h *handlers) sync(w http.ResponseWriter, r *http.Request) {
	connectionID, err := uuid.Parse(chi.URLParam(r, "connection_id"))
	if err != nil {
		notFound(w, r)
		return
	}
	jobID, err := h.svc.SyncNow(r.Context(), h.caller(r), h.businessID(r), connectionID)
	if err != nil {
		h.fail(w, r, err, authz.TriggerManualSync, connectionID.String())
		return
	}
	httpx.WriteJSON(w, r, http.StatusAccepted, map[string]string{"job_id": jobID.String()})
}

// fail maps a service error to the response. action is the denied-audit action for state changes
// (empty for reads).
func (h *handlers) fail(w http.ResponseWriter, r *http.Request, err error, action authz.Action, entityID string) {
	switch {
	case errors.Is(err, ErrNotFound), errors.Is(err, authz.ErrNoMembership):
		notFound(w, r)
	case errors.Is(err, ErrForbidden):
		if action != "" {
			h.auditDenied(r, action, entityID)
		}
		httpx.WriteError(w, r, http.StatusForbidden, "forbidden", "You do not have permission to do this.")
	case errors.Is(err, ErrUnknownProvider):
		httpx.WriteError(w, r, http.StatusUnprocessableEntity, "unprocessable", "That provider is not available.")
	case errors.Is(err, ErrInvalidReference):
		httpx.WriteError(w, r, http.StatusUnprocessableEntity, "unprocessable", "The provider account reference must be 1 to 200 characters with no control characters.")
	case errors.Is(err, ErrConnectionExists):
		httpx.WriteError(w, r, http.StatusConflict, "conflict", "This provider account is already connected.")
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

func notFound(w http.ResponseWriter, r *http.Request) {
	httpx.WriteError(w, r, http.StatusNotFound, "not_found", "Not found.")
}

// auditDenied records the denial outside the rolled-back service transaction. A failed write is logged
// and never changes the response.
func (h *handlers) auditDenied(r *http.Request, action authz.Action, entityID string) {
	userID, ok := authn.UserIDFrom(r.Context())
	if !ok {
		return
	}
	businessID := h.businessID(r)
	if err := audit.WriteDetached(r.Context(), h.auditor, audit.Event{
		BusinessID: &businessID, UserID: &userID, EntityType: "provider_connection", EntityID: entityID,
		Action: string(action), Result: audit.ResultDenied, RequestID: httpx.RequestIDFrom(r.Context()),
	}); err != nil {
		h.logger.Error("audit write failed", "error", err, "request_id", httpx.RequestIDFrom(r.Context()))
	}
}
