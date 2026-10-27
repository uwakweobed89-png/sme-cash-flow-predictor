package business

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

// attempt describes a state-changing action for the denied audit row. Only ids and the
// action name are recorded, never the request body.
type attempt struct {
	action     authz.Action
	entityType string
	entityID   string
}

// Routes mounts the business endpoints under /businesses. The caller supplies authentication.
// Every {business_id} route passes through authz.Require first, which is what authorizes
// Get and ListMembers (the service does no authorization for those two reads).
// Each mount registers more routes under /{business_id}; they must wrap their handlers in authz.Require themselves.
func Routes(svc *Service, lookup authz.RoleLookup, auditor audit.Execer, logger *slog.Logger, mounts ...func(chi.Router)) func(chi.Router) {
	if auditor == nil {
		panic("business.Routes: auditor is required (denied writes must be audited)")
	}
	if logger == nil {
		logger = slog.Default()
	}
	h := &handlers{svc: svc, auditor: auditor, logger: logger}
	req := func(a authz.Action) func(http.Handler) http.Handler {
		return authz.Require(lookup, auditor, logger, a)
	}
	return func(r chi.Router) {
		r.Post("/", h.create)
		r.Get("/", h.list)
		r.Route("/{business_id}", func(r chi.Router) {
			r.With(req(authz.ViewBusiness)).Get("/", h.get)
			r.With(req(authz.EditBusinessSettings)).Patch("/", h.update)
			r.With(req(authz.DeleteBusiness)).Delete("/", h.delete)
			r.With(req(authz.ViewMembers)).Get("/members", h.listMembers)
			r.With(req(authz.InviteMember)).Post("/members", h.addMember)
			r.With(req(authz.ChangeMemberRole)).Patch("/members/{user_id}", h.changeRole)
			r.With(req(authz.RemoveMember)).Delete("/members/{user_id}", h.removeMember)
			for _, mount := range mounts {
				mount(r)
			}
		})
	}
}

type nameBody struct {
	Name string `json:"name"`
}

// updateBody mirrors UpdateInput so a field left out of the JSON stays nil and is not changed.
type updateBody struct {
	Name                 *string `json:"name"`
	OperatingReserveKobo *int64  `json:"operating_reserve_kobo"`
}

type addMemberBody struct {
	UserID uuid.UUID `json:"user_id"`
	Role   string    `json:"role"`
}

type roleBody struct {
	Role string `json:"role"`
}

func (h *handlers) caller(r *http.Request) Caller {
	userID, _ := authn.UserIDFrom(r.Context())
	role, _ := authz.RoleFrom(r.Context())
	return Caller{UserID: userID, Role: role, RequestID: httpx.RequestIDFrom(r.Context())}
}

func (h *handlers) businessID(r *http.Request) uuid.UUID {
	id, _ := authz.BusinessIDFrom(r.Context())
	return id
}

// user returns the authenticated user or writes a 401 and reports false.
func (h *handlers) user(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	id, ok := authn.UserIDFrom(r.Context())
	if !ok {
		httpx.WriteError(w, r, http.StatusUnauthorized, "unauthorized", "Sign in to continue.")
	}
	return id, ok
}

func (h *handlers) create(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.user(w, r)
	if !ok {
		return
	}
	var body nameBody
	if err := httpx.DecodeJSON(w, r, &body); err != nil {
		httpx.WriteDecodeError(w, r, err)
		return
	}
	biz, err := h.svc.Create(r.Context(), userID, httpx.RequestIDFrom(r.Context()), body.Name)
	if err != nil {
		h.fail(w, r, err, nil)
		return
	}
	httpx.WriteJSON(w, r, http.StatusCreated, biz)
}

func (h *handlers) list(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.user(w, r)
	if !ok {
		return
	}
	list, err := h.svc.ListForUser(r.Context(), userID)
	if err != nil {
		h.fail(w, r, err, nil)
		return
	}
	httpx.WriteJSON(w, r, http.StatusOK, list)
}

func (h *handlers) get(w http.ResponseWriter, r *http.Request) {
	biz, err := h.svc.Get(r.Context(), h.businessID(r))
	if err != nil {
		h.fail(w, r, err, nil)
		return
	}
	httpx.WriteJSON(w, r, http.StatusOK, biz)
}

func (h *handlers) update(w http.ResponseWriter, r *http.Request) {
	var body updateBody
	if err := httpx.DecodeJSON(w, r, &body); err != nil {
		httpx.WriteDecodeError(w, r, err)
		return
	}
	biz, err := h.svc.Update(r.Context(), h.caller(r), h.businessID(r), UpdateInput(body))
	if err != nil {
		h.fail(w, r, err, &attempt{authz.EditBusinessSettings, "business", h.businessID(r).String()})
		return
	}
	httpx.WriteJSON(w, r, http.StatusOK, biz)
}

func (h *handlers) delete(w http.ResponseWriter, r *http.Request) {
	if err := h.svc.Delete(r.Context(), h.caller(r), h.businessID(r)); err != nil {
		h.fail(w, r, err, &attempt{authz.DeleteBusiness, "business", h.businessID(r).String()})
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *handlers) listMembers(w http.ResponseWriter, r *http.Request) {
	members, err := h.svc.ListMembers(r.Context(), h.businessID(r))
	if err != nil {
		h.fail(w, r, err, nil)
		return
	}
	httpx.WriteJSON(w, r, http.StatusOK, members)
}

func (h *handlers) addMember(w http.ResponseWriter, r *http.Request) {
	var body addMemberBody
	if err := httpx.DecodeJSON(w, r, &body); err != nil {
		httpx.WriteDecodeError(w, r, err)
		return
	}
	role, ok := authz.ParseRole(body.Role)
	if !ok || body.UserID == uuid.Nil {
		invalidRequest(w, r, "Provide a valid user_id and a role of owner, admin, accountant or viewer.")
		return
	}
	member, err := h.svc.AddMember(r.Context(), h.caller(r), h.businessID(r), body.UserID, role)
	if err != nil {
		h.fail(w, r, err, &attempt{authz.InviteMember, "membership", body.UserID.String()})
		return
	}
	httpx.WriteJSON(w, r, http.StatusCreated, member)
}

func (h *handlers) changeRole(w http.ResponseWriter, r *http.Request) {
	target, err := uuid.Parse(chi.URLParam(r, "user_id"))
	if err != nil {
		notFound(w, r)
		return
	}
	var body roleBody
	if err := httpx.DecodeJSON(w, r, &body); err != nil {
		httpx.WriteDecodeError(w, r, err)
		return
	}
	role, ok := authz.ParseRole(body.Role)
	if !ok {
		invalidRequest(w, r, "Role must be owner, admin, accountant or viewer.")
		return
	}
	member, err := h.svc.ChangeRole(r.Context(), h.caller(r), h.businessID(r), target, role)
	if err != nil {
		h.fail(w, r, err, &attempt{authz.ChangeMemberRole, "membership", target.String()})
		return
	}
	httpx.WriteJSON(w, r, http.StatusOK, member)
}

func (h *handlers) removeMember(w http.ResponseWriter, r *http.Request) {
	target, err := uuid.Parse(chi.URLParam(r, "user_id"))
	if err != nil {
		notFound(w, r)
		return
	}
	if err := h.svc.RemoveMember(r.Context(), h.caller(r), h.businessID(r), target); err != nil {
		h.fail(w, r, err, &attempt{authz.RemoveMember, "membership", target.String()})
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// fail maps every service sentinel to a fixed envelope. A caller who lost a concurrent race
// (membership removed or role lowered after the middleware check) lands here too.
func (h *handlers) fail(w http.ResponseWriter, r *http.Request, err error, a *attempt) {
	if a != nil && isDenial(err) {
		h.auditDenied(r, a)
	}
	switch {
	case errors.Is(err, ErrNotFound), errors.Is(err, authz.ErrNoMembership):
		notFound(w, r)
	case errors.Is(err, ErrForbidden):
		httpx.WriteError(w, r, http.StatusForbidden, "forbidden", "You do not have permission to do this.")
	case errors.Is(err, ErrBusinessLimit):
		httpx.WriteError(w, r, http.StatusUnprocessableEntity, "unprocessable", "You can create at most 10 businesses. Delete one you no longer use first.")
	case errors.Is(err, ErrInvalidName):
		httpx.WriteError(w, r, http.StatusUnprocessableEntity, "unprocessable", "Business name must be 1 to 120 characters.")
	case errors.Is(err, ErrInvalidReserve):
		httpx.WriteError(w, r, http.StatusUnprocessableEntity, "unprocessable", "Operating reserve must be between 0 and 10,000,000,000,000 kobo.")
	case errors.Is(err, ErrNothingToUpdate):
		invalidRequest(w, r, "Send a name or an operating reserve to change.")
	case errors.Is(err, ErrSelfRoleChange):
		httpx.WriteError(w, r, http.StatusForbidden, "forbidden", "You cannot change your own role.")
	case errors.Is(err, ErrOwnerOnly):
		httpx.WriteError(w, r, http.StatusForbidden, "forbidden", "Only an owner can change owners.")
	case errors.Is(err, ErrLastOwner):
		httpx.WriteError(w, r, http.StatusConflict, "conflict", "A business must keep at least one owner.")
	case errors.Is(err, ErrAlreadyMember):
		httpx.WriteError(w, r, http.StatusConflict, "conflict", "This user is already a member.")
	default:
		// internalError.Error() is fixed text; log the wrapped cause so a deadlock or timeout is diagnosable.
		var logged error = err
		if cause := errors.Unwrap(err); cause != nil {
			logged = cause
		}
		h.logger.Error("request failed", "error", logged, "request_id", httpx.RequestIDFrom(r.Context()), "path", r.URL.Path)
		httpx.WriteError(w, r, http.StatusInternalServerError, "internal_error", "Something went wrong. Try again.")
	}
}

func notFound(w http.ResponseWriter, r *http.Request) {
	httpx.WriteError(w, r, http.StatusNotFound, "not_found", "Not found.")
}

func invalidRequest(w http.ResponseWriter, r *http.Request, message string) {
	httpx.WriteError(w, r, http.StatusBadRequest, "invalid_request", message)
}

// isDenial reports the rule violations that are audited as denied. 404, 409 (already member)
// and validation outcomes are deliberately not audited.
func isDenial(err error) bool {
	return errors.Is(err, ErrForbidden) || errors.Is(err, ErrOwnerOnly) ||
		errors.Is(err, ErrSelfRoleChange) || errors.Is(err, ErrLastOwner)
}

// auditDenied records the denial outside the rolled-back service transaction. A failed write
// is logged and never changes the response.
func (h *handlers) auditDenied(r *http.Request, a *attempt) {
	userID, ok := authn.UserIDFrom(r.Context())
	if !ok {
		return
	}
	businessID := h.businessID(r)
	if err := audit.WriteDetached(r.Context(), h.auditor, audit.Event{
		BusinessID: &businessID, UserID: &userID, EntityType: a.entityType, EntityID: a.entityID,
		Action: string(a.action), Result: audit.ResultDenied, RequestID: httpx.RequestIDFrom(r.Context()),
	}); err != nil {
		h.logger.Error("audit write failed", "error", err, "request_id", httpx.RequestIDFrom(r.Context()))
	}
}
