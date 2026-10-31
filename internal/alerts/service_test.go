// internal/alerts/service_test.go
package alerts_test

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/alerts"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/db"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/testdb"
)

const reserve = int64(1_000_000)

type env struct {
	svc  *alerts.Service
	pool *pgxpool.Pool
	ctx  context.Context
	biz  uuid.UUID
}

func newEnv(t *testing.T) *env {
	t.Helper()
	dsn := testdb.Start(t)
	ctx := context.Background()
	if err := db.Migrate(ctx, dsn); err != nil {
		t.Fatal(err)
	}
	pool, err := db.Connect(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	e := &env{svc: alerts.NewService(pool), pool: pool, ctx: ctx}
	if err := pool.QueryRow(ctx, `INSERT INTO businesses (name, created_by, operating_reserve_kobo) VALUES ('Shop', $1, $2) RETURNING id`, uuid.New(), reserve).Scan(&e.biz); err != nil {
		t.Fatal(err)
	}
	return e
}

// band describes a run's balance band: the lower and median balance of every day (upper is median + 1).
type band struct{ lower, median int64 }

// healthy is a band comfortably above the reserve; dipping is a warning-level band that falls under it on
// day 11 (2026-11-11 for a run as of 2026-10-31) while the median stays above.
func healthy(days int) []band {
	out := make([]band, days)
	for i := range out {
		out[i] = band{lower: reserve * 3, median: reserve * 4}
	}
	return out
}

func dipping(days int) []band {
	out := healthy(days)
	for i := 10; i < days; i++ {
		out[i] = band{lower: reserve / 2, median: reserve * 2}
	}
	return out
}

// seedRun stores a run as of asOf (YYYY-MM-DD) with one point per band entry, in one transaction because
// the run is sealed at commit.
func (e *env) seedRun(t *testing.T, asOf string, horizon int, bands []band) uuid.UUID {
	t.Helper()
	lowers := make([]int64, len(bands))
	medians := make([]int64, len(bands))
	uppers := make([]int64, len(bands))
	for i, b := range bands {
		lowers[i], medians[i], uppers[i] = b.lower, b.median, b.median+1
	}
	var id uuid.UUID
	err := db.WithTx(e.ctx, e.pool, func(tx pgx.Tx) error {
		if err := tx.QueryRow(e.ctx, `
			INSERT INTO forecast_runs (business_id, requested_by, model, model_params, as_of, horizon_days, history_days, input_hash, opening_balance_kobo)
			VALUES ($1, $2, 'baseline', 'p=' || gen_random_uuid()::text, $3::date, $4, 60, repeat('a', 64), 0) RETURNING id`,
			e.biz, uuid.New(), asOf, horizon).Scan(&id); err != nil {
			return err
		}
		_, err := tx.Exec(e.ctx, `
			INSERT INTO forecast_points (run_id, business_id, day, net_kobo, balance_lower_kobo, balance_median_kobo, balance_upper_kobo)
			SELECT $1, $2, $3::date + g::int, 0, l, m, u
			FROM unnest($4::bigint[], $5::bigint[], $6::bigint[]) WITH ORDINALITY AS x(l, m, u, g)`,
			id, e.biz, asOf, lowers, medians, uppers)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func (e *env) evaluate(t *testing.T, run uuid.UUID) {
	t.Helper()
	if err := e.svc.EvaluateRun(e.ctx, run, "job:test"); err != nil {
		t.Fatal(err)
	}
}

type row struct {
	id, run         uuid.UUID
	status          string
	severity        string
	day             string
	lower, median   int64
	acknowledgedBy  *uuid.UUID
	resolvedAtIsSet bool
}

func (e *env) alertRows(t *testing.T) []row {
	t.Helper()
	rows, err := e.pool.Query(e.ctx, `
		SELECT id, forecast_run_id, status, severity, to_char(first_breach_day, 'YYYY-MM-DD'), lower_kobo, median_kobo, acknowledged_by, resolved_at IS NOT NULL
		FROM alerts WHERE business_id = $1 ORDER BY created_at, id`, e.biz)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []row
	for rows.Next() {
		var r row
		if err := rows.Scan(&r.id, &r.run, &r.status, &r.severity, &r.day, &r.lower, &r.median, &r.acknowledgedBy, &r.resolvedAtIsSet); err != nil {
			t.Fatal(err)
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func (e *env) only(t *testing.T) row {
	t.Helper()
	rows := e.alertRows(t)
	if len(rows) != 1 {
		t.Fatalf("alerts %+v, want exactly one", rows)
	}
	return rows[0]
}

func TestEvaluateOpensOneAlertAndIsIdempotent(t *testing.T) {
	e := newEnv(t)
	run := e.seedRun(t, "2026-10-31", 30, dipping(30))
	e.evaluate(t, run)
	e.evaluate(t, run)

	got := e.only(t)
	if got.status != "open" || got.severity != "warning" || got.day != "2026-11-11" || got.lower != reserve/2 || got.median != reserve*2 || got.run != run || got.resolvedAtIsSet {
		t.Fatalf("alert %+v", got)
	}
}

func TestEvaluateRefreshesAnActiveAlertInsteadOfAddingOne(t *testing.T) {
	e := newEnv(t)
	first := e.seedRun(t, "2026-10-30", 30, dipping(30))
	e.evaluate(t, first)
	original := e.only(t)

	worse := healthy(30)
	for i := 3; i < 30; i++ {
		worse[i] = band{lower: -10, median: 5}
	}
	second := e.seedRun(t, "2026-10-31", 30, worse)
	e.evaluate(t, second)

	got := e.only(t)
	if got.id != original.id || got.run != second || got.day != "2026-11-04" || got.severity != "critical" || got.lower != -10 || got.median != 5 || got.status != "open" {
		t.Fatalf("alert %+v, want the same alert refreshed from the newer run", got)
	}
}

func TestEvaluateResolvesWhenBreachClears(t *testing.T) {
	e := newEnv(t)
	e.evaluate(t, e.seedRun(t, "2026-10-30", 30, dipping(30)))
	e.evaluate(t, e.seedRun(t, "2026-10-31", 30, healthy(30)))

	got := e.only(t)
	if got.status != "resolved" || !got.resolvedAtIsSet {
		t.Fatalf("alert %+v, want resolved", got)
	}
	// Evaluating a clear run again with nothing active writes nothing new.
	e.evaluate(t, e.seedRun(t, "2026-11-01", 30, healthy(30)))
	if len(e.alertRows(t)) != 1 {
		t.Fatalf("alerts %+v", e.alertRows(t))
	}
}

func TestAcknowledgedAlertStaysAcknowledgedWhileBreachPersists(t *testing.T) {
	e := newEnv(t)
	e.evaluate(t, e.seedRun(t, "2026-10-30", 30, dipping(30)))
	user := uuid.New()
	if _, err := e.pool.Exec(e.ctx, `UPDATE alerts SET status = 'acknowledged', acknowledged_by = $2, acknowledged_at = now(), acknowledged_severity = severity WHERE business_id = $1`, e.biz, user); err != nil {
		t.Fatal(err)
	}

	newer := e.seedRun(t, "2026-10-31", 30, dipping(30))
	e.evaluate(t, newer)

	got := e.only(t)
	if got.status != "acknowledged" || got.acknowledgedBy == nil || *got.acknowledgedBy != user || got.run != newer {
		t.Fatalf("alert %+v, want still acknowledged by %v and refreshed from the newer run", got, user)
	}
}

func TestNewBreachAfterResolveOpensFreshAlert(t *testing.T) {
	e := newEnv(t)
	e.evaluate(t, e.seedRun(t, "2026-10-29", 30, dipping(30)))
	e.evaluate(t, e.seedRun(t, "2026-10-30", 30, healthy(30)))
	e.evaluate(t, e.seedRun(t, "2026-10-31", 30, dipping(30)))

	rows := e.alertRows(t)
	if len(rows) != 2 || rows[0].status != "resolved" || rows[1].status != "open" || rows[0].id == rows[1].id {
		t.Fatalf("alerts %+v, want a resolved alert and a fresh open one", rows)
	}
}

func TestOlderRunEvaluatedLateDoesNotOverwrite(t *testing.T) {
	e := newEnv(t)
	older := e.seedRun(t, "2026-10-30", 30, dipping(30))
	e.evaluate(t, older)
	newer := e.seedRun(t, "2026-10-31", 30, healthy(30))
	e.evaluate(t, newer)
	if got := e.only(t); got.status != "resolved" {
		t.Fatalf("alert %+v, want resolved by the newer run", got)
	}

	// A retried job for the older run arrives after the newer one: it must change nothing.
	e.evaluate(t, older)
	if got := e.only(t); got.status != "resolved" || got.run != newer {
		t.Fatalf("alert %+v, want it left resolved", got)
	}
	if len(e.alertRows(t)) != 1 {
		t.Fatalf("alerts %+v", e.alertRows(t))
	}
}

func TestNon30DayRunIsIgnored(t *testing.T) {
	e := newEnv(t)
	e.evaluate(t, e.seedRun(t, "2026-10-31", 7, dipping(7)))
	e.evaluate(t, e.seedRun(t, "2026-10-31", 90, dipping(90)))
	if rows := e.alertRows(t); len(rows) != 0 {
		t.Fatalf("alerts %+v, want none", rows)
	}

	// A newer 7-day run does not shadow the latest 30-day run either.
	e.evaluate(t, e.seedRun(t, "2026-10-30", 30, dipping(30)))
	e.seedRun(t, "2026-10-31", 7, healthy(7))
	if got := e.only(t); got.status != "open" {
		t.Fatalf("alert %+v", got)
	}
}

func TestEvaluateWritesAuditEventWithJobRequestID(t *testing.T) {
	e := newEnv(t)
	if err := e.svc.EvaluateRun(e.ctx, e.seedRun(t, "2026-10-31", 30, dipping(30)), "job:1234"); err != nil {
		t.Fatal(err)
	}
	alert := e.only(t)

	var entity, entityID, requestID, result, summary string
	var userID *uuid.UUID
	var business uuid.UUID
	if err := e.pool.QueryRow(e.ctx, `
		SELECT business_id, user_id, entity_type, entity_id, request_id, result, after_state->>'summary'
		FROM audit_events WHERE entity_type = 'alert'`).Scan(&business, &userID, &entity, &entityID, &requestID, &result, &summary); err != nil {
		t.Fatal(err)
	}
	if business != e.biz || userID != nil || entityID != alert.id.String() || requestID != "job:1234" || result != "allowed" {
		t.Fatalf("audit: biz %v user %v entity %s/%s request %s result %s", business, userID, entity, entityID, requestID, result)
	}
	if !strings.Contains(summary, "11 Nov 2026") || strings.Contains(summary, "already") {
		t.Fatalf("summary %q", summary)
	}

	// A run that is already under the reserve on its first day says so.
	other := newEnv(t)
	low := healthy(30)
	low[0] = band{lower: 10, median: reserve * 2}
	if err := other.svc.EvaluateRun(other.ctx, other.seedRun(t, "2026-10-31", 30, low), "job:5"); err != nil {
		t.Fatal(err)
	}
	if err := other.pool.QueryRow(other.ctx, `SELECT after_state->>'summary' FROM audit_events WHERE entity_type = 'alert'`).Scan(&summary); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(summary, "1 Nov 2026") || !strings.Contains(summary, "It is already below your reserve.") {
		t.Fatalf("summary %q", summary)
	}
}

func (e *env) setReserve(t *testing.T, kobo int64) {
	t.Helper()
	if _, err := e.pool.Exec(e.ctx, `UPDATE businesses SET operating_reserve_kobo = $2 WHERE id = $1`, e.biz, kobo); err != nil {
		t.Fatal(err)
	}
}

func (e *env) evaluateLatest(t *testing.T) {
	t.Helper()
	if err := e.svc.EvaluateLatest(e.ctx, e.biz, "job:latest"); err != nil {
		t.Fatal(err)
	}
}

func TestEvaluateLatestOpensAndResolvesOnReserveChangeWithoutANewRun(t *testing.T) {
	e := newEnv(t)
	e.seedRun(t, "2026-10-31", 30, healthy(30))
	e.evaluateLatest(t)
	if rows := e.alertRows(t); len(rows) != 0 {
		t.Fatalf("alerts %+v, want none for a healthy run", rows)
	}

	// Raise the reserve above the whole band: an alert opens although no run was added.
	e.setReserve(t, reserve*10)
	e.evaluateLatest(t)
	if got := e.only(t); got.status != "open" || got.severity != "critical" {
		t.Fatalf("alert %+v, want an open critical alert", got)
	}

	e.setReserve(t, 0)
	e.evaluateLatest(t)
	if got := e.only(t); got.status != "resolved" || !got.resolvedAtIsSet {
		t.Fatalf("alert %+v, want resolved", got)
	}
}

func TestEvaluateLatestWithNoRunDoesNothing(t *testing.T) {
	e := newEnv(t)
	e.evaluateLatest(t)
	if err := e.svc.EvaluateLatest(e.ctx, uuid.New(), "job:none"); err != nil {
		t.Fatal(err)
	}
	if rows := e.alertRows(t); len(rows) != 0 {
		t.Fatalf("alerts %+v", rows)
	}
}
