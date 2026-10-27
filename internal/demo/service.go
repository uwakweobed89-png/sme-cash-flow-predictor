// internal/demo/service.go
package demo

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/alerts"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/audit"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/business"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/db"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/forecastrun"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/ledger"
)

const (
	uniqueViolation = "23505"
	// demoIndex is the partial unique index that allows one live demo business per user (migration 00007).
	demoIndex = "businesses_one_demo_per_user_idx"

	forecastHorizonDays = 30
	// evaluateRequestID labels the audit rows the alert evaluation writes for a demo.
	evaluateRequestID = "demo"

	actionCreateDemo = "create_demo_business"
)

// ErrDemoUnavailable means the user's demo business exists but they can no longer see it (their
// membership was removed), so it can be neither returned nor created again.
var ErrDemoUnavailable = errors.New("demo business unavailable")

type Service struct {
	pool       *pgxpool.Pool
	businesses *business.Service
	ledger     *ledger.Service
	forecasts  *forecastrun.Service
	alerts     *alerts.Service
	now        func() time.Time
	logger     *slog.Logger
}

func NewService(pool *pgxpool.Pool, businesses *business.Service, ledgerSvc *ledger.Service, forecasts *forecastrun.Service, alertsSvc *alerts.Service) *Service {
	return &Service{
		pool: pool, businesses: businesses, ledger: ledgerSvc, forecasts: forecasts, alerts: alertsSvc,
		now: func() time.Time { return time.Now().UTC() }, logger: slog.Default(),
	}
}

// WithClock sets the clock the demo history is anchored to; tests use it.
func (s *Service) WithClock(now func() time.Time) *Service {
	copied := *s
	copied.now = now
	return &copied
}

// Create returns the caller's demo business, building it first when they have none. created is true only for
// the call that built it. The business, owner membership, account, rows and reserve are one transaction; the
// forecast run and the alert evaluation follow once it has committed.
func (s *Service) Create(ctx context.Context, userID uuid.UUID, requestID string) (business.Business, bool, error) {
	existing, found, err := s.findLive(ctx, userID)
	if err != nil {
		return business.Business{}, false, business.Expose(err)
	}
	if found {
		s.finishIfMissing(ctx, userID, requestID, existing.ID)
		return existing, false, nil
	}

	biz, err := s.build(ctx, userID, requestID)
	if err != nil {
		if isDemoConflict(err) {
			// A concurrent call won the race and its transaction is committed (our unique index check
			// waited for it), so the winner's business is now visible.
			winner, found, lookupErr := s.findLive(ctx, userID)
			if lookupErr != nil {
				return business.Business{}, false, business.Expose(lookupErr)
			}
			if !found {
				return business.Business{}, false, ErrDemoUnavailable
			}
			return winner, false, nil
		}
		return business.Business{}, false, business.Expose(err)
	}

	// The business is committed and visible. A failure below must not hide it or undo it: the owner has a
	// valid (if not yet forecast) business, and the next call to Create finishes the run and the evaluation
	// (finishIfMissing), as does the forecast job path. So the cause is logged and the business returned.
	s.finish(ctx, userID, requestID, biz.ID)
	return biz, true, nil
}

// build creates the whole demo business in one transaction.
func (s *Service) build(ctx context.Context, userID uuid.UUID, requestID string) (business.Business, error) {
	var biz business.Business
	err := db.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		// CreateTx takes the per-user advisory lock (seed 0) first; InsertProviderRows takes the creator lock
		// (seed 1) later. No other path takes them in the opposite order, so they cannot deadlock.
		created, err := s.businesses.CreateTx(ctx, tx, userID, requestID, BusinessName)
		if err != nil {
			return err
		}
		biz = created
		if _, err := tx.Exec(ctx, `UPDATE businesses SET is_demo = true, operating_reserve_kobo = $2, updated_at = now() WHERE id = $1`,
			biz.ID, OperatingReserveKobo); err != nil {
			return err
		}
		biz.OperatingReserveKobo = OperatingReserveKobo
		// The ledger's CreateAccount opens its own transaction, so the account row is inserted here with the
		// same columns and constraints, inside this one.
		var accountID uuid.UUID
		if err := tx.QueryRow(ctx, `
			INSERT INTO financial_accounts (business_id, name, kind, opening_balance_kobo, created_by)
			VALUES ($1, $2, $3, $4, $5) RETURNING id`,
			biz.ID, AccountName, AccountKind, OpeningBalanceKobo, userID).Scan(&accountID); err != nil {
			return err
		}
		if _, _, err := s.ledger.InsertProviderRows(ctx, tx, biz.ID, accountID, Rows(Seed, s.now(), HistoryDays)); err != nil {
			return err
		}
		return audit.Write(ctx, tx, audit.Event{
			BusinessID: &biz.ID, UserID: &userID, EntityType: "business", EntityID: biz.ID.String(),
			Action: actionCreateDemo, Result: audit.ResultAllowed, RequestID: requestID,
			After: map[string]any{"business_id": biz.ID, "history_days": HistoryDays},
		})
	})
	if err != nil {
		return business.Business{}, err
	}
	return biz, nil
}

// findLive returns the user's live demo business if they are still a member of it.
func (s *Service) findLive(ctx context.Context, userID uuid.UUID) (business.Business, bool, error) {
	var biz business.Business
	err := s.pool.QueryRow(ctx, `
		SELECT b.id, b.name, b.currency, b.created_at, b.operating_reserve_kobo
		FROM businesses b JOIN memberships m ON m.business_id = b.id AND m.user_id = $1
		WHERE b.created_by = $1 AND b.is_demo AND b.deleted_at IS NULL`, userID).
		Scan(&biz.ID, &biz.Name, &biz.Currency, &biz.CreatedAt, &biz.OperatingReserveKobo)
	if errors.Is(err, pgx.ErrNoRows) {
		return business.Business{}, false, nil
	}
	if err != nil {
		return business.Business{}, false, err
	}
	return biz, true, nil
}

// finishIfMissing completes the run and evaluation for a demo business that has no 30 day run yet (a
// previous call failed after committing). A business with a run is left alone, so repeat calls stay cheap.
func (s *Service) finishIfMissing(ctx context.Context, userID uuid.UUID, requestID string, businessID uuid.UUID) {
	var hasRun bool
	if err := s.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM forecast_runs WHERE business_id = $1 AND horizon_days = $2)`,
		businessID, forecastHorizonDays).Scan(&hasRun); err != nil {
		s.logger.Error("demo run check failed", "error", err, "request_id", requestID)
		return
	}
	if !hasRun {
		s.finish(ctx, userID, requestID, businessID)
	}
}

// finish stores the 30 day run and evaluates it for alerts. Failures are logged, never returned.
func (s *Service) finish(ctx context.Context, userID uuid.UUID, requestID string, businessID uuid.UUID) {
	run, err := s.forecasts.Run(ctx, forecastrun.Caller{UserID: userID, RequestID: requestID}, businessID, forecastHorizonDays)
	if err != nil {
		s.logger.Error("demo forecast run failed", "error", cause(err), "request_id", requestID)
		return
	}
	if err := s.alerts.EvaluateRun(ctx, run.ID, evaluateRequestID); err != nil {
		s.logger.Error("demo alert evaluation failed", "error", cause(err), "request_id", requestID)
	}
}

func cause(err error) error {
	if inner := errors.Unwrap(err); inner != nil {
		return inner
	}
	return err
}

func isDemoConflict(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == uniqueViolation && pgErr.ConstraintName == demoIndex
}
