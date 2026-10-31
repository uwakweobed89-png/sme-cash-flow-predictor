// internal/alerts/refresh_test.go
package alerts_test

import (
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/db"
)

func TestEvaluateRunWithNoPointsLeavesTheAlertAlone(t *testing.T) {
	e := newEnv(t)
	e.evaluate(t, e.seedRun(t, "2026-10-30", 30, dipping(30)))

	// A newer run whose points were pruned (retention) must not read as "no breach".
	pruned := e.seedRun(t, "2026-10-31", 30, healthy(30))
	err := db.WithTx(e.ctx, e.pool, func(tx pgx.Tx) error {
		for _, statement := range []string{
			`ALTER TABLE forecast_points DISABLE TRIGGER forecast_points_no_change`,
			`DELETE FROM forecast_points WHERE run_id = '` + pruned.String() + `'`,
			`ALTER TABLE forecast_points ENABLE TRIGGER forecast_points_no_change`,
		} {
			if _, err := tx.Exec(e.ctx, statement); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	e.evaluate(t, pruned)
	if got := e.only(t); got.status != "open" || got.resolvedAtIsSet {
		t.Fatalf("alert %+v, want it untouched by a run with no points", got)
	}
}

func (e *env) ack(t *testing.T) uuid.UUID {
	t.Helper()
	user := uuid.New()
	if _, err := e.pool.Exec(e.ctx, `UPDATE alerts SET status = 'acknowledged', acknowledged_by = $2, acknowledged_at = now(), acknowledged_severity = severity WHERE business_id = $1`, e.biz, user); err != nil {
		t.Fatal(err)
	}
	return user
}

func critical() []band {
	out := healthy(30)
	for i := 3; i < 30; i++ {
		out[i] = band{lower: -10, median: 5}
	}
	return out
}

func TestEscalationReopensAnAcknowledgedAlert(t *testing.T) {
	e := newEnv(t)
	e.evaluate(t, e.seedRun(t, "2026-10-30", 30, dipping(30)))
	e.ack(t)
	e.evaluate(t, e.seedRun(t, "2026-10-31", 30, critical()))

	got := e.only(t)
	if got.status != "open" || got.severity != "critical" || got.acknowledgedBy != nil {
		t.Fatalf("alert %+v, want open critical with the acknowledgement cleared", got)
	}
	var ackedAtSet bool
	var beforeSeverity, beforeStatus, afterSeverity, afterStatus string
	if err := e.pool.QueryRow(e.ctx, `SELECT acknowledged_at IS NOT NULL FROM alerts WHERE business_id = $1`, e.biz).Scan(&ackedAtSet); err != nil || ackedAtSet {
		t.Fatalf("acknowledged_at set = %v (%v), want cleared", ackedAtSet, err)
	}
	if err := e.pool.QueryRow(e.ctx, `
		SELECT before_state->>'severity', before_state->>'status', after_state->>'severity', after_state->>'status'
		FROM audit_events WHERE entity_type = 'alert' AND action = 'reopen_alert'`).Scan(&beforeSeverity, &beforeStatus, &afterSeverity, &afterStatus); err != nil {
		t.Fatal(err)
	}
	if beforeSeverity != "warning" || beforeStatus != "acknowledged" || afterSeverity != "critical" || afterStatus != "open" {
		t.Fatalf("audit before %s/%s after %s/%s", beforeSeverity, beforeStatus, afterSeverity, afterStatus)
	}
}

func TestDeescalationKeepsAnAcknowledgedAlertAcknowledged(t *testing.T) {
	e := newEnv(t)
	e.evaluate(t, e.seedRun(t, "2026-10-30", 30, critical()))
	user := e.ack(t)
	e.evaluate(t, e.seedRun(t, "2026-10-31", 30, dipping(30)))

	got := e.only(t)
	if got.status != "acknowledged" || got.severity != "warning" || got.acknowledgedBy == nil || *got.acknowledgedBy != user {
		t.Fatalf("alert %+v, want still acknowledged at the lower severity", got)
	}
	var n int
	if err := e.pool.QueryRow(e.ctx, `SELECT count(*) FROM audit_events WHERE action = 'reopen_alert'`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("reopen audit rows = %d (%v), want 0", n, err)
	}
}

func TestSeverityHoldingCriticalKeepsAnAcknowledgedAlertAcknowledged(t *testing.T) {
	e := newEnv(t)
	e.evaluate(t, e.seedRun(t, "2026-10-30", 30, critical()))
	user := e.ack(t)
	e.evaluate(t, e.seedRun(t, "2026-10-31", 30, critical()))

	got := e.only(t)
	if got.status != "acknowledged" || got.acknowledgedBy == nil || *got.acknowledgedBy != user {
		t.Fatalf("alert %+v, want still acknowledged when severity did not rise", got)
	}
	var n int
	if err := e.pool.QueryRow(e.ctx, `SELECT count(*) FROM audit_events WHERE action IN ('reopen_alert', 'escalate_alert')`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("escalation audit rows = %d (%v), want 0", n, err)
	}
}

func TestEscalationOfAnOpenAlertIsAuditedAsEscalationNotReopen(t *testing.T) {
	e := newEnv(t)
	e.evaluate(t, e.seedRun(t, "2026-10-30", 30, dipping(30)))
	e.evaluate(t, e.seedRun(t, "2026-10-31", 30, critical()))

	var reopened, escalated int
	if err := e.pool.QueryRow(e.ctx, `
		SELECT count(*) FILTER (WHERE action = 'reopen_alert'), count(*) FILTER (WHERE action = 'escalate_alert')
		FROM audit_events WHERE entity_type = 'alert'`).Scan(&reopened, &escalated); err != nil {
		t.Fatal(err)
	}
	if reopened != 0 || escalated != 1 {
		t.Fatalf("reopen rows %d, escalate rows %d, want 0 and 1", reopened, escalated)
	}
}
