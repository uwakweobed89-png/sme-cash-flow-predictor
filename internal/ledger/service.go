// internal/ledger/service.go
package ledger

import (
	"context"
	"errors"
	"math/big"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/audit"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/authz"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/money"
)

const (
	maxConcurrentImports = 4
	// maxConcurrentUploads bounds the memory held by request bodies being read (16 x 5 MiB). Uploads
	// do not use import slots, so slow uploads cannot lock other tenants out of importing.
	maxConcurrentUploads = 16
)

// Limits caps what one business can import. The defaults suit a small business with years of history
// and keep stored volume (and so database cost) bounded per tenant.
type Limits struct {
	ImportsPerHour  int
	MaxTransactions int
	// MaxTransactionsPerUser bounds the rows stored across every business a user created, deleted ones
	// included, so deleting and recreating a business cannot reset the per-business cap. Zero means the default.
	MaxTransactionsPerUser int
}

func DefaultLimits() Limits {
	return Limits{ImportsPerHour: 20, MaxTransactions: 200_000, MaxTransactionsPerUser: 500_000}
}

type Service struct {
	pool     *pgxpool.Pool
	slots    chan struct{} // bounds concurrent imports (memory and database load)
	now      func() time.Time
	limits   Limits
	mu       sync.Mutex
	inFlight map[uuid.UUID]struct{} // businesses with an import running in this process

	uploads     chan struct{}
	uploadUsers map[uuid.UUID]struct{} // users with an upload being read in this process
}

func NewService(pool *pgxpool.Pool) *Service {
	return &Service{
		pool: pool, slots: make(chan struct{}, maxConcurrentImports), now: time.Now,
		limits: DefaultLimits(), inFlight: map[uuid.UUID]struct{}{},
		uploads: make(chan struct{}, maxConcurrentUploads), uploadUsers: map[uuid.UUID]struct{}{},
	}
}

// WithLimits replaces the per-business limits and returns the service. Call it before serving.
func (s *Service) WithLimits(l Limits) *Service {
	if l.MaxTransactionsPerUser == 0 {
		l.MaxTransactionsPerUser = DefaultLimits().MaxTransactionsPerUser
	}
	s.limits = l
	return s
}

// expose passes typed sentinels through and hides everything else (driver and SQL text) behind ErrInternal.
func expose(err error) error {
	if err == nil {
		return nil
	}
	for _, known := range []error{
		ErrNotFound, ErrForbidden, ErrInvalidAccount, ErrAccountExists, ErrAccountLimit,
		ErrInvalidCursor, ErrInvalidLimit, ErrBusy, ErrImportRateLimit, ErrTransactionLimit, authz.ErrNoMembership,
	} {
		if errors.Is(err, known) {
			return known
		}
	}
	var rejected *RejectedError
	if errors.As(err, &rejected) {
		return rejected
	}
	return &internalError{cause: err}
}

func notFoundOr(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	return err
}

// requireRole locks the live business row (a concurrent soft delete waits), re-reads the caller's
// membership under a share lock, and enforces action against the role actually stored.
func requireRole(ctx context.Context, tx pgx.Tx, c Caller, businessID uuid.UUID, action authz.Action) error {
	var live int
	if err := tx.QueryRow(ctx, `SELECT 1 FROM businesses WHERE id = $1 AND deleted_at IS NULL FOR SHARE`, businessID).Scan(&live); err != nil {
		return notFoundOr(err)
	}
	var role string
	err := tx.QueryRow(ctx, `SELECT role FROM memberships WHERE business_id = $1 AND user_id = $2 FOR SHARE`, businessID, c.UserID).Scan(&role)
	if errors.Is(err, pgx.ErrNoRows) {
		return authz.ErrNoMembership
	}
	if err != nil {
		return err
	}
	stored, ok := authz.ParseRole(role)
	if !ok || !authz.Can(stored, action) {
		return ErrForbidden
	}
	return nil
}

func auditAllowed(ctx context.Context, tx pgx.Tx, c Caller, businessID uuid.UUID, entityType, entityID, action string, before, after any) error {
	return audit.Write(ctx, tx, audit.Event{
		BusinessID: &businessID, UserID: &c.UserID, EntityType: entityType, EntityID: entityID,
		Action: action, Result: audit.ResultAllowed, RequestID: c.RequestID, Before: before, After: after,
	})
}

type rowQuerier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// accountBalance is opening balance plus the sum of the account's transactions. The sum is taken
// as numeric and range-checked here, so an out-of-range total is an error, never a wrapped number.
func accountBalance(ctx context.Context, q rowQuerier, businessID, accountID uuid.UUID) (money.Kobo, error) {
	var text string
	err := q.QueryRow(ctx, `
		SELECT (a.opening_balance_kobo + COALESCE(SUM(t.amount_kobo), 0))::text
		FROM financial_accounts a LEFT JOIN transactions t ON t.account_id = a.id
		WHERE a.id = $1 AND a.business_id = $2
		GROUP BY a.id`, accountID, businessID).Scan(&text)
	if err != nil {
		return 0, notFoundOr(err)
	}
	return parseBalance(text)
}

var errBalanceRange = errors.New("balance is outside the int64 range")

func parseBalance(text string) (money.Kobo, error) {
	n, ok := new(big.Int).SetString(text, 10)
	if !ok || !n.IsInt64() {
		return 0, errBalanceRange
	}
	return money.Kobo(n.Int64()), nil
}
