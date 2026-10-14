// internal/ledger/handlers.go
package ledger

import (
	"errors"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/audit"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/authn"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/authz"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/httpx"
	csvingest "github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/ingest/csv"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/money"
)

// importReadTimeout replaces the server-wide 15s ReadTimeout for one upload, so a 5 MiB file on a
// slow phone connection can finish. The body is still capped at csvingest.MaxFileBytes.
const (
	importReadTimeout = 90 * time.Second
	// importWriteGrace is added to the read timeout for the write deadline, so the response to a slow
	// upload is not cut off by the server-wide WriteTimeout after the import has committed.
	importWriteGrace = 30 * time.Second
)

type handlers struct {
	svc         *Service
	auditor     audit.Execer
	logger      *slog.Logger
	readTimeout time.Duration
	writeGrace  time.Duration
}

// attempt describes a state-changing action for the denied audit row: ids and the action name only.
type attempt struct {
	action     authz.Action
	entityType string
	entityID   string
}

// Routes returns the ledger routes to mount under /businesses/{business_id}. Every route is wrapped in
// authz.Require, which authorizes the reads (the service does no authorization for reads) and
// writes the denied audit row for state-changing methods.
func Routes(svc *Service, lookup authz.RoleLookup, auditor audit.Execer, logger *slog.Logger) func(chi.Router) {
	if auditor == nil {
		panic("ledger.Routes: auditor is required (denied writes must be audited)")
	}
	if logger == nil {
		logger = slog.Default()
	}
	h := &handlers{svc: svc, auditor: auditor, logger: logger, readTimeout: importReadTimeout, writeGrace: importWriteGrace}
	req := func(a authz.Action) func(http.Handler) http.Handler {
		return authz.Require(lookup, auditor, logger, a)
	}
	return func(r chi.Router) {
		r.With(req(authz.CreateFinancialAccount)).Post("/accounts", h.createAccount)
		r.With(req(authz.ViewTransactions)).Get("/accounts", h.listAccounts)
		r.With(req(authz.ImportTransactions)).Post("/accounts/{account_id}/imports", h.importCSV)
		r.With(req(authz.ViewTransactions)).Get("/transactions", h.listTransactions)
		r.With(req(authz.ViewTransactions)).Get("/transactions/{transaction_id}", h.getTransaction)
	}
}

type createAccountBody struct {
	Name           string       `json:"name"`
	Kind           string       `json:"kind"`
	OpeningBalance *money.Money `json:"opening_balance"`
}

func (h *handlers) caller(r *http.Request) Caller {
	userID, _ := authn.UserIDFrom(r.Context())
	return Caller{UserID: userID, RequestID: httpx.RequestIDFrom(r.Context())}
}

func (h *handlers) businessID(r *http.Request) uuid.UUID {
	id, _ := authz.BusinessIDFrom(r.Context())
	return id
}

func (h *handlers) createAccount(w http.ResponseWriter, r *http.Request) {
	var body createAccountBody
	if err := httpx.DecodeJSON(w, r, &body); err != nil {
		httpx.WriteDecodeError(w, r, err)
		return
	}
	opening := money.Kobo(0)
	if body.OpeningBalance != nil {
		if body.OpeningBalance.Currency != money.CurrencyNGN {
			httpx.WriteError(w, r, http.StatusUnprocessableEntity, "unprocessable", "Only NGN accounts are supported.")
			return
		}
		opening = money.Kobo(body.OpeningBalance.Amount)
	}
	acct, err := h.svc.CreateAccount(r.Context(), h.caller(r), h.businessID(r), body.Name, body.Kind, opening)
	if err != nil {
		h.fail(w, r, err, &attempt{authz.CreateFinancialAccount, "financial_account", ""})
		return
	}
	httpx.WriteJSON(w, r, http.StatusCreated, acct)
}

func (h *handlers) listAccounts(w http.ResponseWriter, r *http.Request) {
	accounts, err := h.svc.ListAccounts(r.Context(), h.businessID(r))
	if err != nil {
		h.fail(w, r, err, nil)
		return
	}
	httpx.WriteJSON(w, r, http.StatusOK, accounts)
}

func csvContentType(header string) bool {
	mediaType, _, err := mime.ParseMediaType(header)
	if err != nil {
		return false
	}
	switch mediaType {
	case "text/csv", "application/csv", "application/vnd.ms-excel", "text/plain":
		return true
	}
	return false
}

func (h *handlers) importCSV(w http.ResponseWriter, r *http.Request) {
	accountID, err := uuid.Parse(chi.URLParam(r, "account_id"))
	if err != nil {
		notFound(w, r)
		return
	}
	if !csvContentType(r.Header.Get("Content-Type")) {
		httpx.WriteError(w, r, http.StatusUnsupportedMediaType, "unsupported_media_type", "Upload the statement as a CSV file (Content-Type: text/csv).")
		return
	}
	if r.ContentLength > csvingest.MaxFileBytes {
		httpx.WriteError(w, r, http.StatusRequestEntityTooLarge, "payload_too_large", "Request body is too large.")
		return
	}
	// Reserve upload capacity before reading, so a full house is refused without buffering a 5 MiB
	// body. Uploads hold no import slot, so a slow client cannot lock other tenants out of importing.
	caller := h.caller(r)
	releaseUpload, err := h.svc.AcquireUpload(caller.UserID)
	if err != nil {
		h.fail(w, r, err, nil)
		return
	}
	defer releaseUpload()
	// The server-wide timeouts are shorter than a slow upload needs, and the write deadline must also
	// outlast the read, or the response is cut off after the import has committed.
	rc := http.NewResponseController(w)
	deadline := time.Now().Add(h.readTimeout)
	if err := rc.SetReadDeadline(deadline); err != nil && !errors.Is(err, http.ErrNotSupported) {
		h.logger.Warn("import read deadline not extended", "error", err, "request_id", httpx.RequestIDFrom(r.Context()))
	}
	if err := rc.SetWriteDeadline(deadline.Add(h.writeGrace)); err != nil && !errors.Is(err, http.ErrNotSupported) {
		h.logger.Warn("import write deadline not extended", "error", err, "request_id", httpx.RequestIDFrom(r.Context()))
	}
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, csvingest.MaxFileBytes))
	if err != nil {
		httpx.WriteDecodeError(w, r, err)
		return
	}
	// The body is in. Restart the write window so parsing and the transaction cannot outlast it.
	if err := rc.SetWriteDeadline(time.Now().Add(h.writeGrace)); err != nil && !errors.Is(err, http.ErrNotSupported) {
		h.logger.Warn("import write deadline not reset", "error", err, "request_id", httpx.RequestIDFrom(r.Context()))
	}
	releaseSlot, err := h.svc.AcquireImportSlot(h.businessID(r))
	if err != nil {
		h.fail(w, r, err, nil)
		return
	}
	defer releaseSlot()
	result, err := h.svc.importHoldingSlot(r.Context(), caller, h.businessID(r), accountID, data)
	if err != nil {
		h.fail(w, r, err, &attempt{authz.ImportTransactions, "financial_account", accountID.String()})
		return
	}
	httpx.WriteJSON(w, r, http.StatusCreated, result)
}

func (h *handlers) listTransactions(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	limit := DefaultPageSize
	if raw := query.Get("limit"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil {
			h.fail(w, r, ErrInvalidLimit, nil)
			return
		}
		limit = n
	}
	var accountID *uuid.UUID
	if raw := query.Get("account_id"); raw != "" {
		id, err := uuid.Parse(raw)
		if err != nil {
			httpx.WriteError(w, r, http.StatusBadRequest, "invalid_request", "account_id must be a valid id.")
			return
		}
		accountID = &id
	}
	page, err := h.svc.ListTransactions(r.Context(), h.businessID(r), accountID, limit, query.Get("cursor"))
	if err != nil {
		h.fail(w, r, err, nil)
		return
	}
	httpx.WriteJSON(w, r, http.StatusOK, page)
}

func (h *handlers) getTransaction(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "transaction_id"))
	if err != nil {
		notFound(w, r)
		return
	}
	tx, err := h.svc.GetTransaction(r.Context(), h.businessID(r), id)
	if err != nil {
		h.fail(w, r, err, nil)
		return
	}
	httpx.WriteJSON(w, r, http.StatusOK, tx)
}

// fail maps every service sentinel to a fixed envelope. A caller who lost a concurrent race
// (membership removed or role lowered after the middleware check) lands in ErrForbidden or
// ErrNoMembership here; only ErrForbidden is audited as denied.
func (h *handlers) fail(w http.ResponseWriter, r *http.Request, err error, a *attempt) {
	var rejected *RejectedError
	switch {
	case errors.As(err, &rejected):
		httpx.WriteErrorDetails(w, r, http.StatusUnprocessableEntity, "unprocessable",
			"The file could not be imported and nothing was saved. Fix the listed rows and upload it again.",
			map[string]any{"rows": rejected.Errors, "truncated": rejected.Truncated})
	case errors.Is(err, ErrNotFound), errors.Is(err, authz.ErrNoMembership):
		notFound(w, r)
	case errors.Is(err, ErrForbidden):
		if a != nil {
			h.auditDenied(r, a)
		}
		httpx.WriteError(w, r, http.StatusForbidden, "forbidden", "You do not have permission to do this.")
	case errors.Is(err, ErrInvalidAccount):
		httpx.WriteError(w, r, http.StatusUnprocessableEntity, "unprocessable", "Account name must be 1 to 80 characters, the kind must be bank, cash or wallet, and the opening balance must be within 100 billion naira.")
	case errors.Is(err, ErrAccountExists):
		httpx.WriteError(w, r, http.StatusConflict, "conflict", "An account with this name already exists.")
	case errors.Is(err, ErrAccountLimit):
		httpx.WriteError(w, r, http.StatusUnprocessableEntity, "unprocessable", "A business can have at most 20 accounts.")
	case errors.Is(err, ErrInvalidCursor):
		httpx.WriteError(w, r, http.StatusBadRequest, "invalid_request", "The cursor is not valid. Start again from the first page.")
	case errors.Is(err, ErrInvalidLimit):
		httpx.WriteError(w, r, http.StatusBadRequest, "invalid_request", "limit must be a whole number from 1 to 100.")
	case errors.Is(err, ErrImportRateLimit):
		w.Header().Set("Retry-After", "600")
		httpx.WriteError(w, r, http.StatusTooManyRequests, "rate_limited", "This business has reached its hourly import limit. Try again later.")
	case errors.Is(err, ErrTransactionLimit):
		httpx.WriteError(w, r, http.StatusUnprocessableEntity, "unprocessable", "This import would take the business past its stored transaction limit. Nothing was saved.")
	case errors.Is(err, ErrBusy):
		w.Header().Set("Retry-After", "5")
		httpx.WriteError(w, r, http.StatusTooManyRequests, "rate_limited", "Other imports are in progress. Wait a moment and try again.")
	default:
		// internalError.Error() is fixed text; log the wrapped cause so a deadlock or timeout is diagnosable.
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

// auditDenied records the denial outside the rolled-back service transaction. A failed write is
// logged and never changes the response.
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
