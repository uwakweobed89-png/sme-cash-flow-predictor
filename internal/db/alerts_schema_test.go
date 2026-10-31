// internal/db/alerts_schema_test.go
package db

import (
	"strings"
	"testing"

	"github.com/uwakweobed89-png/sme-cash-flow-predictor/migrations"
)

const insertAlert = `
	INSERT INTO alerts (business_id, forecast_run_id, kind, severity, status, first_breach_day, reserve_kobo, lower_kobo, median_kobo)
	VALUES ($1, gen_random_uuid(), 'low_balance', 'warning', $2, DATE '2026-02-01', 100, 50, 80)`

func TestAlertsSchemaOneActiveAlertPerBusinessKind(t *testing.T) {
	pool, ctx := migratedPool(t)
	biz := seedBusiness(t, pool, ctx)
	if _, err := pool.Exec(ctx, insertAlert, biz, "open"); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, insertAlert, biz, "acknowledged"); err == nil {
		t.Fatal("a second non-resolved low_balance alert for the same business must be rejected")
	}
	if _, err := pool.Exec(ctx, `UPDATE alerts SET status = 'resolved', resolved_at = now() WHERE business_id = $1`, biz); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, insertAlert, biz, "open"); err != nil {
		t.Fatalf("a new alert after the old one resolved must be accepted: %v", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE alerts SET severity = 'urgent' WHERE business_id = $1`, biz); err == nil {
		t.Fatal("an unknown severity must be rejected")
	}
}

func TestBusinessReserveAndDemoColumns(t *testing.T) {
	pool, ctx := migratedPool(t)
	biz := seedBusiness(t, pool, ctx)
	var reserve int64
	var demo bool
	if err := pool.QueryRow(ctx, `SELECT operating_reserve_kobo, is_demo FROM businesses WHERE id = $1`, biz).Scan(&reserve, &demo); err != nil || reserve != 0 || demo {
		t.Fatalf("defaults: reserve=%d demo=%v err=%v", reserve, demo, err)
	}
	for _, bad := range []string{"-1", "10000000000001"} {
		if _, err := pool.Exec(ctx, `UPDATE businesses SET operating_reserve_kobo = `+bad+` WHERE id = $1`, biz); err == nil {
			t.Errorf("reserve %s must be rejected", bad)
		}
	}
	const insertDemo = `INSERT INTO businesses (name, created_by, is_demo) VALUES ('Demo', '00000000-0000-0000-0000-000000000001', true)`
	if _, err := pool.Exec(ctx, insertDemo); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, insertDemo); err == nil {
		t.Fatal("a second live demo business for the same user must be rejected")
	}
}

func TestPruneSucceedsWhenAResolvedAlertNamesThePrunedRun(t *testing.T) {
	pool, ctx := migratedPool(t)
	biz := seedBusiness(t, pool, ctx)
	storeRun := func(asOf string) string {
		tx, err := pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback(ctx) //nolint:errcheck // rollback after a finished commit is a no-op, and it frees the pool if the test fails
		var run string
		if err := tx.QueryRow(ctx, `
			INSERT INTO forecast_runs (business_id, requested_by, model, model_params, as_of, horizon_days, history_days, input_hash, opening_balance_kobo)
			VALUES ($1, gen_random_uuid(), 'm', '', $2::date, 1, 56, md5($2::text) || md5($2::text), 0) RETURNING id`, biz, asOf).Scan(&run); err != nil {
			t.Fatal(err)
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO forecast_points (run_id, business_id, day, net_kobo, balance_lower_kobo, balance_median_kobo, balance_upper_kobo)
			VALUES ($1, $2, ($3::date + 1), 0, 1, 5, 9)`, run, biz, asOf); err != nil {
			t.Fatal(err)
		}
		if err := tx.Commit(ctx); err != nil {
			t.Fatal(err)
		}
		return run
	}
	older := storeRun("2026-01-31")
	storeRun("2026-02-01")
	// Setup only: bypass the append-only trigger to age the runs past the 30 day window.
	for _, stmt := range []string{
		`ALTER TABLE forecast_runs DISABLE TRIGGER forecast_runs_no_change`,
		`UPDATE forecast_runs SET created_at = created_at - interval '40 days'`,
		`ALTER TABLE forecast_runs ENABLE TRIGGER forecast_runs_no_change`,
	} {
		if _, err := pool.Exec(ctx, stmt); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO alerts (business_id, forecast_run_id, kind, severity, status, first_breach_day, reserve_kobo, lower_kobo, median_kobo, resolved_at)
		VALUES ($1, $2, 'low_balance', 'warning', 'resolved', DATE '2026-03-01', 100, 50, 80, now())`, biz, older); err != nil {
		t.Fatal(err)
	}
	var removed int
	if err := pool.QueryRow(ctx, `SELECT prune_forecasts($1)`, biz).Scan(&removed); err != nil || removed != 1 {
		t.Fatalf("prune removed %d, err %v, want the older run removed", removed, err)
	}
}

// gooseSection returns the SQL under one goose marker ("Up" or "Down") of a migration file.
func gooseSection(t *testing.T, name, marker string) string {
	t.Helper()
	raw, err := migrations.FS.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	up, down := "-- +goose Up", "-- +goose Down"
	start, end := strings.Index(text, up)+len(up), strings.Index(text, down)
	if marker == "Down" {
		return text[end+len(down):]
	}
	return text[start:end]
}

func TestAckSeverityMigrationBackfillsExistingAcknowledgements(t *testing.T) {
	pool, ctx := migratedPool(t)
	const file = "00008_alert_ack_severity.sql"
	if _, err := pool.Exec(ctx, gooseSection(t, file, "Down")); err != nil {
		t.Fatal(err)
	}
	// Rows as 00007 left them: one acknowledged and open, one acknowledged and since resolved, one never acknowledged.
	acked, resolvedAfterAck, untouched := seedBusiness(t, pool, ctx), seedBusiness(t, pool, ctx), seedBusiness(t, pool, ctx)
	for _, biz := range []string{acked, resolvedAfterAck, untouched} {
		if _, err := pool.Exec(ctx, insertAlert, biz, "open"); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := pool.Exec(ctx, `UPDATE alerts SET severity = 'critical', status = 'acknowledged', acknowledged_by = gen_random_uuid(), acknowledged_at = now() WHERE business_id = $1`, acked); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE alerts SET status = 'resolved', resolved_at = now(), acknowledged_by = gen_random_uuid(), acknowledged_at = now() WHERE business_id = $1`, resolvedAfterAck); err != nil {
		t.Fatal(err)
	}

	if _, err := pool.Exec(ctx, gooseSection(t, file, "Up")); err != nil {
		t.Fatalf("00008 up over existing acknowledged rows: %v", err)
	}
	want := map[string]string{acked: "critical", resolvedAfterAck: "warning", untouched: ""}
	for biz, severity := range want {
		var got *string
		if err := pool.QueryRow(ctx, `SELECT acknowledged_severity FROM alerts WHERE business_id = $1`, biz).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if (severity == "" && got != nil) || (severity != "" && (got == nil || *got != severity)) {
			t.Errorf("business %s acknowledged_severity %v, want %q", biz, got, severity)
		}
	}
	if _, err := pool.Exec(ctx, `UPDATE alerts SET status = 'acknowledged', acknowledged_severity = NULL WHERE business_id = $1`, untouched); err == nil {
		t.Error("an acknowledged alert without an acknowledged severity must be rejected")
	}
	if _, err := pool.Exec(ctx, `UPDATE alerts SET acknowledged_severity = 'urgent' WHERE business_id = $1`, untouched); err == nil {
		t.Error("an unknown acknowledged severity must be rejected")
	}
}
