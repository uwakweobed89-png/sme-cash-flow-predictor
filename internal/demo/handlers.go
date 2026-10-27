// internal/demo/handlers.go
package demo

import (
	"bytes"
	"errors"
	"io"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/authn"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/business"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/httpx"
)

// maxBodyBytes bounds how much of a body is read before it is refused: the route takes no body at all.
const maxBodyBytes = 1024

type handlers struct {
	svc    *Service
	logger *slog.Logger
}

// response is the business plus the demo flag. The service returns the plain business; only this route
// can create or return a demo, so is_demo is always true here.
type response struct {
	business.Business
	IsDemo bool `json:"is_demo"`
}

// Routes mounts POST /demo/business. The caller supplies authentication and any per-user limiter in
// middlewares. There is no business to authorize against: the route creates the caller's own business, and
// the service scopes everything it reads or writes to the authenticated user.
func Routes(svc *Service, logger *slog.Logger, middlewares ...func(http.Handler) http.Handler) func(chi.Router) {
	if logger == nil {
		logger = slog.Default()
	}
	h := &handlers{svc: svc, logger: logger}
	return func(r chi.Router) {
		r.With(middlewares...).Post("/demo/business", h.create)
	}
}

func (h *handlers) create(w http.ResponseWriter, r *http.Request) {
	userID, ok := authn.UserIDFrom(r.Context())
	if !ok {
		httpx.WriteError(w, r, http.StatusUnauthorized, "unauthorized", "Sign in to continue.")
		return
	}
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	if err != nil {
		httpx.WriteDecodeError(w, r, err)
		return
	}
	if len(bytes.TrimSpace(raw)) > 0 {
		httpx.WriteError(w, r, http.StatusBadRequest, "invalid_request", "Request body is not valid.")
		return
	}
	biz, created, err := h.svc.Create(r.Context(), userID, httpx.RequestIDFrom(r.Context()))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	httpx.WriteJSON(w, r, status, response{Business: biz, IsDemo: true})
}

func (h *handlers) fail(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, business.ErrBusinessLimit):
		httpx.WriteError(w, r, http.StatusUnprocessableEntity, "unprocessable", "You can create at most 10 businesses. Delete one you no longer use first.")
	case errors.Is(err, ErrDemoUnavailable):
		httpx.WriteError(w, r, http.StatusConflict, "conflict", "Your demo business already exists but you no longer have access to it.")
	default:
		// internalError.Error() is fixed text; log the wrapped cause so a failure is diagnosable.
		logged := err
		if inner := errors.Unwrap(err); inner != nil {
			logged = inner
		}
		h.logger.Error("request failed", "error", logged, "request_id", httpx.RequestIDFrom(r.Context()), "path", r.URL.Path)
		httpx.WriteError(w, r, http.StatusInternalServerError, "internal_error", "Something went wrong. Try again.")
	}
}
