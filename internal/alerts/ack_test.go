// internal/alerts/ack_test.go
package alerts_test

import (
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/alerts"
)

// owner adds an owner membership and returns the caller for it.
func (e *env) owner(t *testing.T) alerts.Caller {
	t.Helper()
	user := uuid.New()
	if _, err := e.pool.Exec(e.ctx, `INSERT INTO memberships (user_id, business_id, role) VALUES ($1, $2, 'owner')`, user, e.biz); err != nil {
		t.Fatal(err)
	}
	return alerts.Caller{UserID: user, RequestID: "req:test"}
}

func (e *env) ackFields(t *testing.T) (status string, severity, ackSeverity *string, auditRows int) {
	t.Helper()
	if err := e.pool.QueryRow(e.ctx, `SELECT status, severity, acknowledged_severity FROM alerts WHERE business_id = $1`, e.biz).Scan(&status, &severity, &ackSeverity); err != nil {
		t.Fatal(err)
	}
	if err := e.pool.QueryRow(e.ctx, `SELECT count(*) FROM audit_events WHERE business_id = $1 AND action = 'acknowledge_alert'`, e.biz).Scan(&auditRows); err != nil {
		t.Fatal(err)
	}
	return status, severity, ackSeverity, auditRows
}

func TestAcknowledgeStoresTheSeverityTheUserSaw(t *testing.T) {
	e := newEnv(t)
	e.evaluate(t, e.seedRun(t, "2026-10-31", 30, dipping(30)))
	caller := e.owner(t)

	got, err := e.svc.Acknowledge(e.ctx, caller, e.biz, e.only(t).id, alerts.SeverityWarning)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != alerts.StatusAcknowledged || got.AcknowledgedSeverity == nil || *got.AcknowledgedSeverity != alerts.SeverityWarning {
		t.Fatalf("alert %+v, want acknowledged at warning", got)
	}
	var stored string
	if err := e.pool.QueryRow(e.ctx, `SELECT after_state->>'acknowledged_severity' FROM audit_events WHERE action = 'acknowledge_alert'`).Scan(&stored); err != nil || stored != "warning" {
		t.Fatalf("audit acknowledged_severity %q (%v), want warning", stored, err)
	}
}

func TestAcknowledgeWithOutdatedSeverityIsRefusedAndChangesNothing(t *testing.T) {
	e := newEnv(t)
	e.evaluate(t, e.seedRun(t, "2026-10-31", 30, critical()))
	caller := e.owner(t)

	// The user saw a warning; the alert is critical now.
	_, err := e.svc.Acknowledge(e.ctx, caller, e.biz, e.only(t).id, alerts.SeverityWarning)
	if !errors.Is(err, alerts.ErrSeverityChanged) {
		t.Fatalf("err = %v, want ErrSeverityChanged", err)
	}
	var changed *alerts.SeverityChangedError
	if !errors.As(err, &changed) || changed.Current.Severity != alerts.SeverityCritical || changed.Current.Status != alerts.StatusOpen {
		t.Fatalf("err %v carries %+v, want the current open critical alert", err, changed)
	}
	status, _, ackSeverity, auditRows := e.ackFields(t)
	if status != alerts.StatusOpen || ackSeverity != nil || auditRows != 0 {
		t.Fatalf("status %s, ack severity %v, audit rows %d: a refused ack must change nothing", status, ackSeverity, auditRows)
	}
}

func TestAcknowledgeOnAnAcknowledgedAlertIgnoresTheExpectedSeverity(t *testing.T) {
	e := newEnv(t)
	e.evaluate(t, e.seedRun(t, "2026-10-31", 30, critical()))
	caller := e.owner(t)
	first, err := e.svc.Acknowledge(e.ctx, caller, e.biz, e.only(t).id, alerts.SeverityCritical)
	if err != nil {
		t.Fatal(err)
	}
	again, err := e.svc.Acknowledge(e.ctx, e.owner(t), e.biz, first.ID, alerts.SeverityWarning)
	if err != nil {
		t.Fatalf("repeat ack: %v, want it idempotent", err)
	}
	if again.AcknowledgedBy == nil || *again.AcknowledgedBy != caller.UserID || again.AcknowledgedSeverity == nil || *again.AcknowledgedSeverity != alerts.SeverityCritical {
		t.Fatalf("repeat ack %+v, want the first acknowledger and severity kept", again)
	}
	if _, _, _, auditRows := e.ackFields(t); auditRows != 1 {
		t.Fatalf("audit rows %d, want 1", auditRows)
	}
}

func TestAcknowledgeResolvedAlertIsResolvedEvenWithAWrongSeverity(t *testing.T) {
	e := newEnv(t)
	e.evaluate(t, e.seedRun(t, "2026-10-30", 30, dipping(30)))
	id := e.only(t).id
	e.evaluate(t, e.seedRun(t, "2026-10-31", 30, healthy(30)))

	_, err := e.svc.Acknowledge(e.ctx, e.owner(t), e.biz, id, alerts.SeverityCritical)
	if !errors.Is(err, alerts.ErrResolved) {
		t.Fatalf("err = %v, want ErrResolved", err)
	}
}

func TestAcknowledgedAtCriticalStaysAcknowledgedThroughFlapping(t *testing.T) {
	e := newEnv(t)
	e.evaluate(t, e.seedRun(t, "2026-10-30", 30, critical()))
	caller := e.owner(t)
	if _, err := e.svc.Acknowledge(e.ctx, caller, e.biz, e.only(t).id, alerts.SeverityCritical); err != nil {
		t.Fatal(err)
	}

	e.evaluate(t, e.seedRun(t, "2026-10-31", 30, dipping(30)))
	if got := e.only(t); got.status != "acknowledged" || got.severity != "warning" {
		t.Fatalf("after de-escalation %+v, want acknowledged and warning", got)
	}
	e.evaluate(t, e.seedRun(t, "2026-11-01", 30, critical()))
	got := e.only(t)
	if got.status != "acknowledged" || got.severity != "critical" || got.acknowledgedBy == nil || *got.acknowledgedBy != caller.UserID {
		t.Fatalf("after the flip back %+v, want still acknowledged by %v at critical", got, caller.UserID)
	}
}

func TestEscalationAboveTheAcknowledgedSeverityClearsTheAcknowledgement(t *testing.T) {
	e := newEnv(t)
	e.evaluate(t, e.seedRun(t, "2026-10-30", 30, dipping(30)))
	if _, err := e.svc.Acknowledge(e.ctx, e.owner(t), e.biz, e.only(t).id, alerts.SeverityWarning); err != nil {
		t.Fatal(err)
	}
	e.evaluate(t, e.seedRun(t, "2026-10-31", 30, critical()))

	status, severity, ackSeverity, _ := e.ackFields(t)
	if status != "open" || severity == nil || *severity != "critical" || ackSeverity != nil {
		t.Fatalf("status %s, severity %v, ack severity %v, want open critical with the acknowledged severity cleared", status, severity, ackSeverity)
	}
}
