// internal/forecastrun/service.go
// Package forecastrun computes a baseline forecast for a business from its ledger and stores it as an
// immutable snapshot (the run, its input hash, and one point per day).
package forecastrun

import (
	"context"
	"errors"
	"math"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/audit"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/authz"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/db"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/forecast"
)

// maxRunsPerBusiness bounds stored runs per business (my default, not an owner decision). Re-running
// unchanged data stores nothing, so only changed data, models or horizons count toward it.
const maxRunsPerBusiness = 500

// dailyRunsPerBusiness bounds new runs per business in any 24 hours. Runs older than 30 days that a newer
// run has superseded are pruned (see forecast_run_prunable), so at most 16 * 30 plus one latest run per
// horizon stay stored, which is under maxRunsPerBusiness: a writer can slow a business down for a day
// but can no longer fill it up for good.
const dailyRunsPerBusiness = 16

// AllowedHorizons is every horizon a run may use. Runs are immutable and a new one is stored for each
// day, each ledger change and each horizon, so a fixed short list keeps storage growth bounded.
var AllowedHorizons = []int{7, 14, 30, 90}

// maxHistoryDays bounds how much history feeds a run; older days still count toward the balance.
const maxHistoryDays = 365

var (
	ErrNotFound            = errors.New("not found")
	ErrForbidden           = errors.New("forbidden")
	ErrInsufficientHistory = forecast.ErrInsufficientHistory
	ErrBadHorizon          = forecast.ErrBadHorizon
	ErrTooManyRuns         = errors.New("too many stored forecasts for this business")
	ErrRunLimitToday       = errors.New("too many new forecasts for this business in 24 hours")
	ErrInternal            = errors.New("internal error")
)

// RunLimitError is ErrRunLimitToday plus how long until a new run would be accepted.
type RunLimitError struct{ RetryAfter time.Duration }

func (e *RunLimitError) Error() string        { return ErrRunLimitToday.Error() }
func (e *RunLimitError) Is(target error) bool { return target == ErrRunLimitToday }

type internalError struct{ cause error }

func (e *internalError) Error() string        { return ErrInternal.Error() }
func (e *internalError) Unwrap() error        { return e.cause }
func (e *internalError) Is(target error) bool { return target == ErrInternal }

// Caller identifies who is acting. Every call re-reads the real role inside its own transaction.
type Caller struct {
	UserID    uuid.UUID
	RequestID string
}

type Point struct {
	Day               time.Time `json:"day"`
	NetKobo           int64     `json:"net_kobo"`
	BalanceLowerKobo  int64     `json:"balance_lower_kobo"`
	BalanceMedianKobo int64     `json:"balance_median_kobo"`
	BalanceUpperKobo  int64     `json:"balance_upper_kobo"`
}

type Run struct {
	ID                 uuid.UUID `json:"id"`
	BusinessID         uuid.UUID `json:"business_id"`
	Model              string    `json:"model"`
	ModelParams        string    `json:"model_params"`
	AsOf               time.Time `json:"as_of"`
	HorizonDays        int       `json:"horizon_days"`
	HistoryDays        int       `json:"history_days"`
	InputHash          string    `json:"input_hash"`
	OpeningBalanceKobo int64     `json:"opening_balance_kobo"`
	CreatedAt          time.Time `json:"created_at"`
	// StaleDays is how many days the run's as_of is behind the newest day a run could use. Only Latest sets it.
	StaleDays int `json:"stale_days"`
	// Created is true when this call stored the run, false when it returned an existing one.
	Created bool    `json:"-"`
	Points  []Point `json:"points"`
}

type Service struct {
	pool       *pgxpool.Pool
	forecaster forecast.Forecaster
	now        func() time.Time
	maxRuns    int
	dailyRuns  int
	onCreate   OnCreate
}

func NewService(pool *pgxpool.Pool) *Service {
	return &Service{pool: pool, forecaster: forecast.Baseline{}, now: func() time.Time { return time.Now().UTC() }, maxRuns: maxRunsPerBusiness, dailyRuns: dailyRunsPerBusiness}
}

// WithDailyRuns lowers the per-business limit on new runs in 24 hours; tests use it.
func (s *Service) WithDailyRuns(n int) *Service {
	copied := *s
	copied.dailyRuns = n
	return &copied
}

// WithMaxRuns lowers the per-business run cap; tests use it.
func (s *Service) WithMaxRuns(n int) *Service {
	copied := *s
	copied.maxRuns = n
	return &copied
}

// WithForecaster swaps the model; tests use it to prove the idempotency key sees model settings.
func (s *Service) WithForecaster(f forecast.Forecaster) *Service {
	copied := *s
	copied.forecaster = f
	return &copied
}

func (s *Service) WithClock(now func() time.Time) *Service {
	copied := *s
	copied.now = now
	return &copied
}

func expose(err error) error {
	if err == nil {
		return nil
	}
	var limited *RunLimitError
	if errors.As(err, &limited) {
		return limited
	}
	for _, known := range []error{ErrNotFound, ErrForbidden, ErrInsufficientHistory, ErrBadHorizon, ErrTooManyRuns, ErrRunLimitToday, authz.ErrNoMembership} {
		if errors.Is(err, known) {
			return known
		}
	}
	return &internalError{cause: err}
}

func notFoundOr(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	return err
}

// requireRole locks the live business row, re-reads the caller's membership under a share lock and
// enforces action against the role actually stored.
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

// Run forecasts the next horizon days from the business's ledger as of yesterday (UTC) and stores the
// result. Running again on unchanged data returns the existing run and writes nothing.
func (s *Service) Run(ctx context.Context, c Caller, businessID uuid.UUID, horizon int) (Run, error) {
	if !slices.Contains(AllowedHorizons, horizon) {
		return Run{}, ErrBadHorizon
	}
	var out Run
	err := db.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		if err := requireRole(ctx, tx, c, businessID, authz.RunForecast); err != nil {
			return err
		}
		asOf := s.now().UTC().Truncate(24*time.Hour).AddDate(0, 0, -1)
		history, balance, err := loadHistory(ctx, tx, businessID, asOf)
		if err != nil {
			return err
		}
		result, err := s.forecaster.Forecast(history, horizon)
		if err != nil {
			return err
		}
		hash := forecast.Hash(history)

		// Serialize runs per business before reading or writing any run, so the cap and the daily limit
		// hold under concurrent runs and a concurrent prune cannot remove the run this call returns.
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1::text, 0))`, businessID.String()); err != nil {
			return err
		}
		var id uuid.UUID
		err = tx.QueryRow(ctx, `
			INSERT INTO forecast_runs (business_id, requested_by, model, model_params, as_of, horizon_days, history_days, input_hash, opening_balance_kobo)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
			ON CONFLICT (business_id, model, model_params, horizon_days, input_hash, opening_balance_kobo) DO NOTHING
			RETURNING id`,
			businessID, c.UserID, result.Model, result.Params, asOf, horizon, len(history), hash, balance).Scan(&id)
		created := err == nil
		if errors.Is(err, pgx.ErrNoRows) {
			err = tx.QueryRow(ctx, `
				SELECT id FROM forecast_runs
				WHERE business_id = $1 AND model = $2 AND model_params = $3 AND horizon_days = $4 AND input_hash = $5 AND opening_balance_kobo = $6`,
				businessID, result.Model, result.Params, horizon, hash, balance).Scan(&id)
		}
		if err != nil {
			return err
		}
		if created {
			// Old superseded runs go first, so a long-lived business never fills up (the new run is the
			// newest and is never prunable).
			if _, err := tx.Exec(ctx, `SELECT prune_forecasts($1)`, businessID); err != nil {
				return err
			}
			var stored, today int
			if err := tx.QueryRow(ctx, `SELECT count(*), count(*) FILTER (WHERE created_at > now() - interval '24 hours') FROM forecast_runs WHERE business_id = $1`, businessID).Scan(&stored, &today); err != nil {
				return err
			}
			if today > s.dailyRuns {
				wait, err := s.waitForSlot(ctx, tx, businessID, today)
				if err != nil {
					return err
				}
				return &RunLimitError{RetryAfter: wait}
			}
			if stored > s.maxRuns {
				return ErrTooManyRuns
			}
			if err := insertPoints(ctx, tx, id, businessID, balance, result.Points); err != nil {
				return err
			}
			if s.onCreate != nil {
				if err := s.onCreate(ctx, tx, businessID, id, horizon); err != nil {
					return err
				}
			}
			if err := audit.Write(ctx, tx, audit.Event{
				BusinessID: &businessID, UserID: &c.UserID, EntityType: "forecast_run", EntityID: id.String(),
				Action: string(authz.RunForecast), Result: audit.ResultAllowed, RequestID: c.RequestID,
				After: map[string]any{"model": result.Model, "horizon_days": horizon, "history_days": len(history), "input_hash": hash},
			}); err != nil {
				return err
			}
		}
		out, err = loadRun(ctx, tx, businessID, id)
		out.Created = created
		return err
	})
	if err != nil {
		return Run{}, expose(err)
	}
	return out, nil
}

// waitForSlot returns how long until enough runs in the 24 hour window age out for one more to fit. The run
// this call just inserted is the newest and is rolled back, so the runs to age out are the oldest
// today-dailyRuns of those counted.
func (s *Service) waitForSlot(ctx context.Context, tx pgx.Tx, businessID uuid.UUID, today int) (time.Duration, error) {
	var seconds float64
	err := tx.QueryRow(ctx, `
		SELECT EXTRACT(EPOCH FROM created_at + interval '24 hours' - now())::float8
		FROM forecast_runs WHERE business_id = $1 AND created_at > now() - interval '24 hours'
		ORDER BY created_at, id OFFSET $2 LIMIT 1`, businessID, today-s.dailyRuns-1).Scan(&seconds)
	if errors.Is(err, pgx.ErrNoRows) {
		return time.Second, nil
	}
	if err != nil {
		return 0, err
	}
	return max(time.Second, time.Duration(math.Ceil(seconds))*time.Second), nil
}

// Latest returns the newest stored run for the business at the given horizon (newest as_of first), with
// how many days it lags behind today's possible as_of.
func (s *Service) Latest(ctx context.Context, c Caller, businessID uuid.UUID, horizon int) (Run, error) {
	if !slices.Contains(AllowedHorizons, horizon) {
		return Run{}, ErrBadHorizon
	}
	var out Run
	err := db.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		if err := requireRole(ctx, tx, c, businessID, authz.ViewForecast); err != nil {
			return err
		}
		var id uuid.UUID
		if err := tx.QueryRow(ctx, `
			SELECT id FROM forecast_runs WHERE business_id = $1 AND horizon_days = $2
			ORDER BY as_of DESC, created_at DESC, id DESC LIMIT 1`,
			businessID, horizon).Scan(&id); err != nil {
			return notFoundOr(err)
		}
		var err error
		out, err = loadRun(ctx, tx, businessID, id)
		if err != nil {
			return err
		}
		newest := s.now().UTC().Truncate(24*time.Hour).AddDate(0, 0, -1)
		out.StaleDays = max(0, int(newest.Sub(out.AsOf.UTC()).Hours()/24))
		return nil
	})
	if err != nil {
		return Run{}, expose(err)
	}
	return out, nil
}

// loadHistory returns the dense daily net flow of the business's live accounts up to and including asOf
// (at most maxHistoryDays of it) and the balance on that day: opening balances plus every transaction.
func loadHistory(ctx context.Context, tx pgx.Tx, businessID uuid.UUID, asOf time.Time) ([]forecast.DailyFlow, int64, error) {
	// One statement, so the balance and the daily rows come from the same snapshot. The 'balance' row holds
	// the balance, summed in the database over the whole ledger, and the date of the earliest transaction;
	// the 'day' rows are the days inside the history window, so a long ledger is not pulled into Go.
	// sum()::bigint errors on overflow instead of wrapping.
	rows, err := tx.Query(ctx, `
		WITH live AS (
			SELECT id, business_id, opening_balance_kobo FROM financial_accounts
			WHERE business_id = $1 AND deleted_at IS NULL
		)
		SELECT 'balance' AS kind, (SELECT min(t.posted_on) FROM transactions t JOIN live a ON a.id = t.account_id
		                                AND a.business_id = t.business_id WHERE t.business_id = $1 AND t.posted_on <= $2) AS day, (
			COALESCE((SELECT sum(opening_balance_kobo) FROM live), 0)
			+ COALESCE((SELECT sum(t.amount_kobo) FROM transactions t
			            JOIN live a ON a.id = t.account_id AND a.business_id = t.business_id
			            WHERE t.business_id = $1 AND t.posted_on <= $2), 0)
		)::bigint AS kobo
		UNION ALL
		SELECT * FROM (
			SELECT 'day', t.posted_on, sum(t.amount_kobo)::bigint
			FROM transactions t
			JOIN live a ON a.id = t.account_id AND a.business_id = t.business_id
			WHERE t.business_id = $1 AND t.posted_on <= $2 AND t.posted_on >= $3
			GROUP BY t.posted_on ORDER BY t.posted_on
		) days`, businessID, asOf, asOf.AddDate(0, 0, -(maxHistoryDays-1)))
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	byDay := map[time.Time]int64{}
	var balance int64
	var first time.Time
	for rows.Next() {
		var kind string
		var day *time.Time
		var kobo int64
		if err := rows.Scan(&kind, &day, &kobo); err != nil {
			return nil, 0, err
		}
		if kind == "balance" {
			balance = kobo
			if day != nil {
				first = day.UTC()
			}
			continue
		}
		byDay[day.UTC()] = kobo
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	if first.IsZero() {
		return nil, balance, nil
	}
	if earliest := asOf.AddDate(0, 0, -(maxHistoryDays - 1)); first.Before(earliest) {
		first = earliest
	}
	var history []forecast.DailyFlow
	for day := first; !day.After(asOf); day = day.AddDate(0, 0, 1) {
		history = append(history, forecast.DailyFlow{Date: day, NetKobo: byDay[day]})
	}
	return history, balance, nil
}

func insertPoints(ctx context.Context, tx pgx.Tx, runID, businessID uuid.UUID, opening int64, points []forecast.Point) error {
	days := make([]time.Time, len(points))
	nets := make([]int64, len(points))
	lowers := make([]int64, len(points))
	medians := make([]int64, len(points))
	uppers := make([]int64, len(points))
	for i, p := range points {
		days[i], nets[i] = p.Date, p.NetKobo
		lowers[i], medians[i], uppers[i] = opening+p.CumLower, opening+p.CumMedian, opening+p.CumUpper
	}
	_, err := tx.Exec(ctx, `
		INSERT INTO forecast_points (run_id, business_id, day, net_kobo, balance_lower_kobo, balance_median_kobo, balance_upper_kobo)
		SELECT $1, $2, d, n, l, m, u FROM unnest($3::date[], $4::bigint[], $5::bigint[], $6::bigint[], $7::bigint[]) AS x(d, n, l, m, u)`,
		runID, businessID, days, nets, lowers, medians, uppers)
	return err
}

func loadRun(ctx context.Context, tx pgx.Tx, businessID, id uuid.UUID) (Run, error) {
	run := Run{Points: []Point{}}
	if err := tx.QueryRow(ctx, `
		SELECT id, business_id, model, model_params, as_of, horizon_days, history_days, input_hash, opening_balance_kobo, created_at
		FROM forecast_runs WHERE id = $1 AND business_id = $2`, id, businessID).
		Scan(&run.ID, &run.BusinessID, &run.Model, &run.ModelParams, &run.AsOf, &run.HorizonDays, &run.HistoryDays, &run.InputHash, &run.OpeningBalanceKobo, &run.CreatedAt); err != nil {
		return Run{}, notFoundOr(err)
	}
	rows, err := tx.Query(ctx, `
		SELECT day, net_kobo, balance_lower_kobo, balance_median_kobo, balance_upper_kobo
		FROM forecast_points WHERE run_id = $1 AND business_id = $2 ORDER BY day`, id, businessID)
	if err != nil {
		return Run{}, err
	}
	defer rows.Close()
	for rows.Next() {
		var p Point
		if err := rows.Scan(&p.Day, &p.NetKobo, &p.BalanceLowerKobo, &p.BalanceMedianKobo, &p.BalanceUpperKobo); err != nil {
			return Run{}, err
		}
		run.Points = append(run.Points, p)
	}
	return run, rows.Err()
}
