// internal/alerts/service.go
package alerts

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/audit"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/db"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/forecastrun"
)

const (
	KindLowBalance = "low_balance"

	StatusOpen         = "open"
	StatusAcknowledged = "acknowledged"
	StatusResolved     = "resolved"

	// evaluatedHorizon is the only horizon that raises alerts: the 30 day run is the one owners see.
	evaluatedHorizon = 30

	entityAlert     = "alert"
	actionOpenAlert = "open_alert"
	actionRefresh   = "refresh_alert"
	actionResolve   = "resolve_alert"
	actionReopen    = "reopen_alert"
	actionEscalate  = "escalate_alert"

	summaryDateLayout = "2 Jan 2006"
)

// Alert is one row of the alerts table plus the sentence shown to the owner.
type Alert struct {
	ID             uuid.UUID  `json:"id"`
	BusinessID     uuid.UUID  `json:"business_id"`
	ForecastRunID  uuid.UUID  `json:"forecast_run_id"`
	Kind           string     `json:"kind"`
	Severity       string     `json:"severity"`
	Status         string     `json:"status"`
	FirstBreachDay time.Time  `json:"first_breach_day"`
	ReserveKobo    int64      `json:"reserve_kobo"`
	LowerKobo      int64      `json:"lower_kobo"`
	MedianKobo     int64      `json:"median_kobo"`
	AcknowledgedBy *uuid.UUID `json:"acknowledged_by"`
	AcknowledgedAt *time.Time `json:"acknowledged_at"`
	// AcknowledgedSeverity is the severity the acknowledger saw; nil unless the alert was acknowledged.
	AcknowledgedSeverity *string `json:"acknowledged_severity"`
	ResolvedAt     *time.Time `json:"resolved_at"`
	CreatedAt      time.Time  `json:"created_at"`
	UpdatedAt      time.Time  `json:"updated_at"`
	Summary        string     `json:"summary"`
}

type Service struct {
	pool *pgxpool.Pool
}

func NewService(pool *pgxpool.Pool) *Service {
	return &Service{pool: pool}
}

// summarize is the plain sentence for a breach. alreadyBelow is true when the breach is the first
// forecast day, meaning the balance band is under the reserve now.
func summarize(day time.Time, alreadyBelow bool) string {
	text := "Your balance could fall below your reserve on " + day.Format(summaryDateLayout) + "."
	if alreadyBelow {
		text += " It is already below your reserve."
	}
	return text
}

// EvaluateRun applies the danger-zone rule to one stored run and keeps the business's single live
// low-balance alert in step with it. It is a system path: there is no caller, the audit row carries no user
// and the request id the job passed in. Runs that are not 30 day runs, or that a newer 30 day run has
// superseded, change nothing, so a job retried late cannot undo a newer evaluation.
func (s *Service) EvaluateRun(ctx context.Context, runID uuid.UUID, requestID string) error {
	return db.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		var businessID uuid.UUID
		var horizon int
		if err := tx.QueryRow(ctx, `SELECT business_id, horizon_days FROM forecast_runs WHERE id = $1`, runID).Scan(&businessID, &horizon); err != nil {
			return ignoreNoRows(err)
		}
		if horizon != evaluatedHorizon {
			return nil
		}
		return evaluateLatestRun(ctx, tx, businessID, runID, requestID)
	})
}

// EvaluateLatest applies the same rule to the business's latest 30 day run. It is what a reserve change
// queues: the run is unchanged but the line it is compared to moved. A business with no such run, or one
// that no longer exists, has nothing to evaluate.
func (s *Service) EvaluateLatest(ctx context.Context, businessID uuid.UUID, requestID string) error {
	return db.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		return evaluateLatestRun(ctx, tx, businessID, uuid.Nil, requestID)
	})
}

// evaluateLatestRun is the one place the rule is applied. The business row is locked so evaluations of one
// business, role changes and acks take turns. A newer run may commit while this transaction is open (the lock
// does not block the foreign key check), but its own evaluation queues behind this one and runs last. When
// onlyRun is set, the evaluation goes ahead only if that run is still the latest 30 day run.
func evaluateLatestRun(ctx context.Context, tx pgx.Tx, businessID, onlyRun uuid.UUID, requestID string) error {
	var reserve int64
	if err := tx.QueryRow(ctx, `SELECT operating_reserve_kobo FROM businesses WHERE id = $1 AND deleted_at IS NULL FOR NO KEY UPDATE`, businessID).Scan(&reserve); err != nil {
		return ignoreNoRows(err)
	}
	var latest uuid.UUID
	if err := tx.QueryRow(ctx, `
		SELECT id FROM forecast_runs WHERE business_id = $1 AND horizon_days = $2
		ORDER BY as_of DESC, created_at DESC, id DESC LIMIT 1`, businessID, evaluatedHorizon).Scan(&latest); err != nil {
		return ignoreNoRows(err)
	}
	if onlyRun != uuid.Nil && latest != onlyRun {
		return nil
	}
	points, err := loadPoints(ctx, tx, businessID, latest)
	if err != nil {
		return err
	}
	// A run whose points are gone (pruned) says nothing about the balance, so it must not read as "no breach"
	// and resolve a live alert. A partial set cannot occur: sealing a run requires exactly one point per day.
	if len(points) == 0 {
		return nil
	}
	breach, found := FindBreach(points, reserve)
	if !found {
		return resolveActive(ctx, tx, businessID, latest, requestID)
	}
	return upsertActive(ctx, tx, businessID, latest, requestID, reserve, breach, breach.Day.Equal(points[0].Day))
}

func ignoreNoRows(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	return err
}

func loadPoints(ctx context.Context, tx pgx.Tx, businessID, runID uuid.UUID) ([]forecastrun.Point, error) {
	rows, err := tx.Query(ctx, `
		SELECT day, net_kobo, balance_lower_kobo, balance_median_kobo, balance_upper_kobo
		FROM forecast_points WHERE run_id = $1 AND business_id = $2 ORDER BY day`, runID, businessID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var points []forecastrun.Point
	for rows.Next() {
		var p forecastrun.Point
		if err := rows.Scan(&p.Day, &p.NetKobo, &p.BalanceLowerKobo, &p.BalanceMedianKobo, &p.BalanceUpperKobo); err != nil {
			return nil, err
		}
		points = append(points, p)
	}
	return points, rows.Err()
}

// severityRank orders severities so a refresh can tell a worse situation from a repeat of one already seen.
func severityRank(severity string) int {
	switch severity {
	case SeverityCritical:
		return 2
	case SeverityWarning:
		return 1
	default:
		return 0
	}
}

// upsertActive opens the business's alert, or refreshes the live one in place. A refresh keeps the status
// and the acknowledgement fields, so an acknowledged alert stays acknowledged while the breach persists,
// unless the new severity is above the one the acknowledger saw: that reopens the alert and clears the
// acknowledgement, so an earlier "seen" cannot hide a worse situation. Falling back and rising again to a
// severity already acknowledged does not reopen it.
func upsertActive(ctx context.Context, tx pgx.Tx, businessID, runID uuid.UUID, requestID string, reserve int64, breach Breach, alreadyBelow bool) error {
	// The business row is locked by the caller, so the live alert cannot change between this read and the upsert.
	var beforeSeverity, beforeStatus string
	var ackSeverity *string
	hadLive := true
	err := tx.QueryRow(ctx, `SELECT severity, status, acknowledged_severity FROM alerts WHERE business_id = $1 AND kind = $2 AND status <> $3`,
		businessID, KindLowBalance, StatusResolved).Scan(&beforeSeverity, &beforeStatus, &ackSeverity)
	if errors.Is(err, pgx.ErrNoRows) {
		hadLive = false
	} else if err != nil {
		return err
	}
	escalated := hadLive && beforeSeverity == SeverityWarning && breach.Severity == SeverityCritical
	reopen := hadLive && beforeStatus == StatusAcknowledged && ackSeverity != nil && severityRank(breach.Severity) > severityRank(*ackSeverity)

	var id uuid.UUID
	var status string
	var inserted bool
	if err := tx.QueryRow(ctx, `
		INSERT INTO alerts (business_id, forecast_run_id, kind, severity, status, first_breach_day, reserve_kobo, lower_kobo, median_kobo)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		ON CONFLICT (business_id, kind) WHERE status <> 'resolved' DO UPDATE SET
			forecast_run_id = EXCLUDED.forecast_run_id, severity = EXCLUDED.severity,
			first_breach_day = EXCLUDED.first_breach_day, reserve_kobo = EXCLUDED.reserve_kobo,
			lower_kobo = EXCLUDED.lower_kobo, median_kobo = EXCLUDED.median_kobo, updated_at = now(),
			status = CASE WHEN $10::boolean THEN $5 ELSE alerts.status END,
			acknowledged_by = CASE WHEN $10::boolean THEN NULL ELSE alerts.acknowledged_by END,
			acknowledged_at = CASE WHEN $10::boolean THEN NULL ELSE alerts.acknowledged_at END,
			acknowledged_severity = CASE WHEN $10::boolean THEN NULL ELSE alerts.acknowledged_severity END
		RETURNING id, status, (xmax = 0)`,
		businessID, runID, KindLowBalance, breach.Severity, StatusOpen, breach.Day, reserve, breach.LowerKobo, breach.MedianKobo, reopen).
		Scan(&id, &status, &inserted); err != nil {
		return err
	}
	action := actionRefresh
	var before map[string]any
	switch {
	case inserted:
		action = actionOpenAlert
	case reopen:
		action = actionReopen
		before = map[string]any{"severity": beforeSeverity, "status": beforeStatus}
	case escalated && beforeStatus == StatusOpen:
		action = actionEscalate
		before = map[string]any{"severity": beforeSeverity, "status": beforeStatus}
	}
	return audit.Write(ctx, tx, audit.Event{
		BusinessID: &businessID, EntityType: entityAlert, EntityID: id.String(),
		Action: action, Result: audit.ResultAllowed, RequestID: requestID, Before: before,
		After: map[string]any{
			"forecast_run_id": runID, "kind": KindLowBalance, "severity": breach.Severity, "status": status,
			"first_breach_day": breach.Day.Format(time.DateOnly), "reserve_kobo": reserve,
			"lower_kobo": breach.LowerKobo, "median_kobo": breach.MedianKobo,
			"summary": summarize(breach.Day, alreadyBelow),
		},
	})
}

// resolveActive closes the live alert when the latest run no longer breaches. With no live alert it does
// nothing.
func resolveActive(ctx context.Context, tx pgx.Tx, businessID, runID uuid.UUID, requestID string) error {
	var id uuid.UUID
	var before string
	err := tx.QueryRow(ctx, `
		UPDATE alerts a SET status = $3, resolved_at = now(), updated_at = now(), forecast_run_id = $4
		FROM (SELECT id, status FROM alerts WHERE business_id = $1 AND kind = $2 AND status <> $3 FOR UPDATE) old
		WHERE a.id = old.id
		RETURNING a.id, old.status`, businessID, KindLowBalance, StatusResolved, runID).Scan(&id, &before)
	if err != nil {
		return ignoreNoRows(err)
	}
	return audit.Write(ctx, tx, audit.Event{
		BusinessID: &businessID, EntityType: entityAlert, EntityID: id.String(),
		Action: actionResolve, Result: audit.ResultAllowed, RequestID: requestID,
		Before: map[string]any{"status": before},
		After:  map[string]any{"status": StatusResolved, "forecast_run_id": runID},
	})
}
