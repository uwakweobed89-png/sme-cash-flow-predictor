// internal/business/model.go
package business

import (
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/authz"
)

type Business struct {
	ID        uuid.UUID `json:"id"`
	Name      string    `json:"name"`
	Currency  string    `json:"currency"`
	CreatedAt time.Time `json:"created_at"`
}

type Member struct {
	UserID    uuid.UUID  `json:"user_id"`
	Role      authz.Role `json:"role"`
	CreatedAt time.Time  `json:"created_at"`
}

// Caller identifies who is acting. Role is the caller's role as the handler saw it; the
// service re-reads the real role under lock inside each transaction and never trusts this field.
type Caller struct {
	UserID    uuid.UUID
	Role      authz.Role
	RequestID string
}

// MaxBusinessesPerUser caps the live businesses one user may create. Each business brings its own
// import quota, so without a cap one account could multiply every per-business limit.
const MaxBusinessesPerUser = 10

var (
	ErrNotFound       = errors.New("not found")
	ErrSelfRoleChange = errors.New("you cannot change your own role")
	ErrOwnerOnly      = errors.New("only an owner can change owners")
	ErrLastOwner      = errors.New("a business must keep at least one owner")
	ErrAlreadyMember  = errors.New("already a member")
	ErrInvalidName    = errors.New("name must be 1 to 120 characters")
	// ErrBusinessLimit means the user already created MaxBusinessesPerUser live businesses.
	ErrBusinessLimit = errors.New("business limit reached")
	// ErrForbidden means the caller's current role may not perform the action.
	ErrForbidden = errors.New("not allowed")
	// ErrInternal wraps any unexpected failure. Its message is fixed; the cause is reachable
	// with errors.Unwrap for server-side logging only.
	ErrInternal = errors.New("internal error")
)

// internalError hides driver and SQL text behind a fixed message.
type internalError struct{ cause error }

func (e *internalError) Error() string        { return ErrInternal.Error() }
func (e *internalError) Unwrap() error        { return e.cause }
func (e *internalError) Is(target error) bool { return target == ErrInternal }
