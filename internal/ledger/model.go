// internal/ledger/model.go
package ledger

import (
	"errors"
	"time"

	"github.com/google/uuid"

	csvingest "github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/ingest/csv"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/money"
)

const (
	MaxAccountsPerBusiness = 20
	DefaultPageSize        = 25
	MaxPageSize            = 100
)

// Caller identifies who is acting. It deliberately has no role: every write re-reads the real role
// under a lock inside its own transaction.
type Caller struct {
	UserID    uuid.UUID
	RequestID string
}

type Account struct {
	ID        uuid.UUID   `json:"id"`
	Name      string      `json:"name"`
	Kind      string      `json:"kind"`
	Opening   money.Money `json:"opening_balance"`
	Balance   money.Money `json:"balance"`
	CreatedAt time.Time   `json:"created_at"`
}

type Transaction struct {
	ID        uuid.UUID   `json:"id"`
	AccountID uuid.UUID   `json:"account_id"`
	PostedOn  string      `json:"posted_on"`
	Amount    money.Money `json:"amount"`
	Narration string      `json:"narration"`
	Category  string      `json:"category"`
	CreatedAt time.Time   `json:"created_at"`
}

type TransactionPage struct {
	Items      []Transaction `json:"items"`
	NextCursor *string       `json:"next_cursor"`
}

var (
	ErrNotFound       = errors.New("not found")
	ErrForbidden      = errors.New("not allowed")
	ErrInvalidAccount = errors.New("invalid account")
	ErrAccountExists  = errors.New("account name already used")
	ErrAccountLimit   = errors.New("account limit reached")
	ErrInvalidCursor  = errors.New("invalid cursor")
	ErrInvalidLimit   = errors.New("invalid limit")
	ErrBusy           = errors.New("too many imports in progress")
	// ErrImportRateLimit means the business already ran its allowed imports in the last hour.
	ErrImportRateLimit = errors.New("import rate limit reached")
	// ErrTransactionLimit means the import would take the business past its stored-transaction cap.
	ErrTransactionLimit = errors.New("transaction limit reached")
	// ErrInternal wraps any unexpected failure; its message is fixed and the cause is reachable
	// with errors.Unwrap for server-side logging only.
	ErrInternal = errors.New("internal error")
)

type internalError struct{ cause error }

func (e *internalError) Error() string        { return ErrInternal.Error() }
func (e *internalError) Unwrap() error        { return e.cause }
func (e *internalError) Is(target error) bool { return target == ErrInternal }

// RejectedError reports a CSV that failed validation. Nothing was saved.
type RejectedError struct {
	Errors    []csvingest.RowError
	Truncated bool
}

func (e *RejectedError) Error() string { return "csv import rejected" }
