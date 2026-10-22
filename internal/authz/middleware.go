package authz

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/audit"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/authn"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/httpx"
)

type RoleLookup interface {
	RoleFor(ctx context.Context, userID, businessID uuid.UUID) (Role, error)
}

type ctxKey int

const (
	roleKey ctxKey = iota
	businessKey
)

func RoleFrom(ctx context.Context) (Role, bool) {
	r, ok := ctx.Value(roleKey).(Role)
	return r, ok
}

func BusinessIDFrom(ctx context.Context) (uuid.UUID, bool) {
	id, ok := ctx.Value(businessKey).(uuid.UUID)
	return id, ok
}

// Require resolves the business from the {business_id} path parameter, loads the caller's role,
// and enforces action. Strangers and malformed ids get the same 404; members lacking the action
// get 403 and, for state-changing methods, a denied audit event. A failed denied-audit write is
// logged and never changes the 403.
func Require(lookup RoleLookup, auditor audit.Execer, logger *slog.Logger, action Action) func(http.Handler) http.Handler {
	if auditor == nil {
		panic("authz.Require: auditor is required (denied writes must be audited)")
	}
	if logger == nil {
		logger = slog.Default()
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			userID, ok := authn.UserIDFrom(r.Context())
			if !ok {
				httpx.WriteError(w, r, http.StatusUnauthorized, "unauthorized", "Sign in to continue.")
				return
			}
			businessID, err := uuid.Parse(chi.URLParam(r, "business_id"))
			if err != nil {
				notFound(w, r)
				return
			}
			role, err := lookup.RoleFor(r.Context(), userID, businessID)
			if errors.Is(err, ErrNoMembership) {
				notFound(w, r)
				return
			}
			if err != nil {
				// A masked error has fixed Error() text; log the wrapped cause so a timeout or outage is diagnosable.
				logged := err
				if cause := errors.Unwrap(err); cause != nil {
					logged = cause
				}
				logger.Error("role lookup failed", "error", logged, "request_id", httpx.RequestIDFrom(r.Context()))
				httpx.WriteError(w, r, http.StatusInternalServerError, "internal_error", "Something went wrong. Try again.")
				return
			}
			if !Can(role, action) {
				if isStateChanging(r.Method) {
					if err := audit.WriteDetached(r.Context(), auditor, audit.Event{
						BusinessID: &businessID, UserID: &userID, EntityType: "business", EntityID: businessID.String(),
						Action: string(action), Result: audit.ResultDenied, RequestID: httpx.RequestIDFrom(r.Context()),
					}); err != nil {
						logger.Error("audit write failed", "error", err, "request_id", httpx.RequestIDFrom(r.Context()))
					}
				}
				httpx.WriteError(w, r, http.StatusForbidden, "forbidden", "You do not have permission to do this.")
				return
			}
			ctx := context.WithValue(r.Context(), roleKey, role)
			ctx = context.WithValue(ctx, businessKey, businessID)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func notFound(w http.ResponseWriter, r *http.Request) {
	httpx.WriteError(w, r, http.StatusNotFound, "not_found", "Not found.")
}

func isStateChanging(method string) bool {
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return false
	}
	return true
}
