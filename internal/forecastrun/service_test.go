// internal/forecastrun/service_test.go
package forecastrun_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/authz"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/db"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/forecast"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/forecastrun"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/testdb"
)

var today = time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC) // history ends on 2026-02-28

type env struct {
	svc  *forecastrun.Service
	pool *pgxpool.Pool
	ctx  context.Context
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
	return &env{svc: forecastrun.NewService(pool).WithClock(func() time.Time { return today }), pool: pool, ctx: ctx}
}

func caller(user uuid.UUID) forecastrun.Caller {
	return forecastrun.Caller{UserID: user, RequestID: "req-test"}
}

func (e *env) exec(t *testing.T, query string, args ...any) {
	t.Helper()
	if _, err := e.pool.Exec(e.ctx, query, args...); err != nil {
		t.Fatal(err)
	}
}

func (e *env) business(t *testing.T, owner uuid.UUID) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	if err := e.pool.QueryRow(e.ctx, `INSERT INTO businesses (name, created_by) VALUES ('Shop', $1) RETURNING id`, owner).Scan(&id); err != nil {
		t.Fatal(err)
	}
	e.member(t, id, owner, "owner")
	return id
}

func (e *env) member(t *testing.T, biz, user uuid.UUID, role string) {
	t.Helper()
	e.exec(t, `INSERT INTO memberships (user_id, business_id, role) VALUES ($1, $2, $3)`, user, biz, role)
}

func (e *env) account(t *testing.T, biz uuid.UUID, openingKobo int64) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	if err := e.pool.QueryRow(e.ctx, `
		INSERT INTO financial_accounts (business_id, name, kind, opening_balance_kobo, created_by)
		VALUES ($1, 'Acct ' || gen_random_uuid()::text, 'bank', $2, gen_random_uuid()) RETURNING id`, biz, openingKobo).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

// fill inserts one transaction per day for days days ending on 2026-02-28, each worth kobo.
func (e *env) fill(t *testing.T, biz, acct uuid.UUID, days int, kobo int64) {
	t.Helper()
	e.exec(t, `
		INSERT INTO transactions (business_id, account_id, source, external_id, posted_on, amount_kobo, narration, category, category_rule, categorizer_version)
		SELECT $1, $2, 'csv', 'd' || g, DATE '2026-02-28' - g, $4, 'seed', 'uncategorized', 'none', 1
		FROM generate_series(0, $3 - 1) AS g`, biz, acct, days, kobo)
}

func (e *env) count(t *testing.T, query string, args ...any) int {
	t.Helper()
	var n int
	if err := e.pool.QueryRow(e.ctx, query, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestRunStoresAnImmutableSnapshotAndReadsItBack(t *testing.T) {
	e := newEnv(t)
	owner := uuid.New()
	biz := e.business(t, owner)
	acct := e.account(t, biz, 1_000_000)
	e.fill(t, biz, acct, 70, 100_000) // 70 days of +100,000 kobo

	run, err := e.svc.Run(e.ctx, caller(owner), biz, 30)
	if err != nil {
		t.Fatal(err)
	}
	if run.HorizonDays != 30 || len(run.Points) != 30 || run.HistoryDays != 70 || len(run.InputHash) != 64 {
		t.Fatalf("run: %+v", run)
	}
	wantOpening := int64(1_000_000 + 70*100_000)
	if run.OpeningBalanceKobo != wantOpening {
		t.Fatalf("opening balance %d, want %d", run.OpeningBalanceKobo, wantOpening)
	}
	first := run.Points[0]
	if first.Day.Format("2006-01-02") != "2026-03-01" || first.NetKobo != 100_000 || first.BalanceMedianKobo != wantOpening+100_000 {
		t.Fatalf("first point: %+v", first)
	}
	if last := run.Points[29]; last.BalanceMedianKobo != wantOpening+30*100_000 {
		t.Fatalf("last point balance %d", last.BalanceMedianKobo)
	}
	if n := e.count(t, `SELECT count(*) FROM audit_events WHERE business_id = $1 AND action = 'run_forecast'`, biz); n != 1 {
		t.Fatalf("audit rows %d, want 1", n)
	}

	latest, err := e.svc.Latest(e.ctx, caller(owner), biz, 30)
	if err != nil || latest.ID != run.ID || len(latest.Points) != 30 {
		t.Fatalf("latest: %v %+v", err, latest)
	}
}

func TestLatestIsPerHorizonNewestAndSaysHowStale(t *testing.T) {
	e := newEnv(t)
	owner := uuid.New()
	biz := e.business(t, owner)
	acct := e.account(t, biz, 0)
	e.fill(t, biz, acct, 70, 100_000)

	thirty, err := e.svc.Run(e.ctx, caller(owner), biz, 30)
	if err != nil {
		t.Fatal(err)
	}
	seven, err := e.svc.Run(e.ctx, caller(owner), biz, 7)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := e.svc.Latest(e.ctx, caller(owner), biz, 30); err != nil || got.ID != thirty.ID {
		t.Fatalf("latest 30 after running 7: %v %+v", err, got)
	}
	if got, err := e.svc.Latest(e.ctx, caller(owner), biz, 7); err != nil || got.ID != seven.ID {
		t.Fatalf("latest 7: %v %+v", err, got)
	}
	if _, err := e.svc.Latest(e.ctx, caller(owner), biz, 14); !errors.Is(err, forecastrun.ErrNotFound) {
		t.Fatalf("latest 14 never run: %v", err)
	}
	if _, err := e.svc.Latest(e.ctx, caller(owner), biz, 0); !errors.Is(err, forecastrun.ErrBadHorizon) {
		t.Fatalf("latest 0: %v", err)
	}
	if got, _ := e.svc.Latest(e.ctx, caller(owner), biz, 30); got.StaleDays != 0 {
		t.Fatalf("fresh run reports %d stale days", got.StaleDays)
	}

	later := today.AddDate(0, 0, 3)
	laterSvc := forecastrun.NewService(e.pool).WithClock(func() time.Time { return later })
	if got, err := laterSvc.Latest(e.ctx, caller(owner), biz, 30); err != nil || got.ID != thirty.ID || got.StaleDays != 3 {
		t.Fatalf("three days on: %v id %v stale %d, want the same run and 3", err, got.ID, got.StaleDays)
	}
	newer, err := laterSvc.Run(e.ctx, caller(owner), biz, 30)
	if err != nil || newer.ID == thirty.ID {
		t.Fatalf("a later as_of must store a new run: %v", err)
	}
	if got, err := laterSvc.Latest(e.ctx, caller(owner), biz, 30); err != nil || got.ID != newer.ID || got.StaleDays != 0 {
		t.Fatalf("latest after re-run: %v id %v stale %d", err, got.ID, got.StaleDays)
	}
}

// variant is the baseline reporting different settings under the same model name.
type variant struct {
	forecast.Baseline
	params string
}

func (v variant) Forecast(history []forecast.DailyFlow, horizon int) (forecast.Result, error) {
	res, err := v.Baseline.Forecast(history, horizon)
	res.Params = v.params
	return res, err
}

func TestChangedModelSettingsStoreANewRun(t *testing.T) {
	e := newEnv(t)
	owner := uuid.New()
	biz := e.business(t, owner)
	acct := e.account(t, biz, 0)
	e.fill(t, biz, acct, 70, 100_000)

	a, err := e.svc.WithForecaster(variant{params: "window=56"}).Run(e.ctx, caller(owner), biz, 30)
	if err != nil {
		t.Fatal(err)
	}
	again, _ := e.svc.Run(e.ctx, caller(owner), biz, 30)
	same, _ := e.svc.WithForecaster(variant{params: "window=56"}).Run(e.ctx, caller(owner), biz, 30)
	other, err := e.svc.WithForecaster(variant{params: "window=84"}).Run(e.ctx, caller(owner), biz, 30)
	if err != nil {
		t.Fatal(err)
	}
	if same.ID != a.ID {
		t.Fatal("identical settings must reuse the run")
	}
	if other.ID == a.ID || other.ModelParams != "window=84" || a.ModelParams != "window=56" {
		t.Fatalf("changed settings must store a new run: %q %q", a.ModelParams, other.ModelParams)
	}
	if again.ID == a.ID {
		t.Fatalf("the real baseline reports its own settings, so it must not reuse a stub's run (%q)", again.ModelParams)
	}
}

func TestRunsPerBusinessAreCappedAndRerunsAreFree(t *testing.T) {
	e := newEnv(t)
	owner := uuid.New()
	biz := e.business(t, owner)
	acct := e.account(t, biz, 0)
	e.fill(t, biz, acct, 70, 100_000)
	capped := e.svc.WithMaxRuns(2)

	for _, horizon := range []int{7, 14} {
		if _, err := capped.Run(e.ctx, caller(owner), biz, horizon); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := capped.Run(e.ctx, caller(owner), biz, 14); err != nil {
		t.Fatalf("re-running unchanged data stores nothing and must not hit the cap: %v", err)
	}
	if _, err := capped.Run(e.ctx, caller(owner), biz, 30); !errors.Is(err, forecastrun.ErrTooManyRuns) {
		t.Fatalf("third run: %v, want ErrTooManyRuns", err)
	}
	if n := e.count(t, `SELECT count(*) FROM forecast_runs WHERE business_id = $1`, biz); n != 2 {
		t.Fatalf("%d runs stored, want 2 (the refused run must leave nothing behind)", n)
	}
}

func TestRunCapHoldsUnderConcurrentRuns(t *testing.T) {
	e := newEnv(t)
	owner := uuid.New()
	biz := e.business(t, owner)
	acct := e.account(t, biz, 0)
	e.fill(t, biz, acct, 70, 100_000)
	capped := e.svc.WithMaxRuns(2)

	var wg sync.WaitGroup
	for _, horizon := range forecastrun.AllowedHorizons {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, _ = capped.Run(e.ctx, caller(owner), biz, horizon)
		}()
	}
	wg.Wait()
	if n := e.count(t, `SELECT count(*) FROM forecast_runs WHERE business_id = $1`, biz); n > 2 {
		t.Fatalf("%d runs stored under a cap of 2", n)
	}
}

func TestForecastsCanBePurgedOnlyForADeletedBusiness(t *testing.T) {
	e := newEnv(t)
	owner := uuid.New()
	biz := e.business(t, owner)
	acct := e.account(t, biz, 0)
	e.fill(t, biz, acct, 70, 100_000)
	other := e.business(t, owner)
	otherAcct := e.account(t, other, 0)
	e.fill(t, other, otherAcct, 70, 100_000)
	for _, b := range []uuid.UUID{biz, other} {
		if _, err := e.svc.Run(e.ctx, caller(owner), b, 7); err != nil {
			t.Fatal(err)
		}
	}

	// A live business cannot be purged, and a plain delete is still refused even with the setting forged.
	if _, err := e.pool.Exec(e.ctx, `SELECT purge_forecasts($1)`, biz); err == nil {
		t.Fatal("purge of a live business must raise")
	}
	if err := db.WithTx(e.ctx, e.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(e.ctx, `SELECT set_config('app.forecast_purge', $1, true)`, biz.String()); err != nil {
			return err
		}
		_, err := tx.Exec(e.ctx, `DELETE FROM forecast_points WHERE business_id = $1`, biz)
		return err
	}); err == nil {
		t.Fatal("a forged purge setting must not delete a live business's points")
	}

	e.exec(t, `UPDATE businesses SET deleted_at = now() WHERE id = $1`, biz)
	var removed int
	if err := e.pool.QueryRow(e.ctx, `SELECT purge_forecasts($1)`, biz).Scan(&removed); err != nil || removed != 1 {
		t.Fatalf("purge: removed %d, err %v", removed, err)
	}
	if n := e.count(t, `SELECT count(*) FROM forecast_runs WHERE business_id = $1`, biz); n != 0 {
		t.Fatalf("%d runs left for the purged business", n)
	}
	if n := e.count(t, `SELECT count(*) FROM forecast_points WHERE business_id = $1`, biz); n != 0 {
		t.Fatalf("%d points left for the purged business", n)
	}
	if n := e.count(t, `SELECT count(*) FROM forecast_runs WHERE business_id = $1`, other); n != 1 {
		t.Fatalf("the other business has %d runs, want 1", n)
	}
	// The setting does not leak: a later delete on the other (live) business is still refused.
	if _, err := e.pool.Exec(e.ctx, `DELETE FROM forecast_runs WHERE business_id = $1`, other); err == nil {
		t.Fatal("deleting a live business's run must still be refused")
	}
	// A soft-deleted business's rows still cannot be edited.
	e.exec(t, `UPDATE businesses SET deleted_at = now() WHERE id = $1`, other)
	if _, err := e.pool.Exec(e.ctx, `UPDATE forecast_runs SET horizon_days = 8 WHERE business_id = $1`, other); err == nil {
		t.Fatal("update must stay refused for a deleted business")
	}
}

// A sealed run has exactly horizon_days points, one for each day after as_of, and no way to add more.
func TestSealedRunsRejectExtraAndMissingPoints(t *testing.T) {
	e := newEnv(t)
	owner := uuid.New()
	biz := e.business(t, owner)
	acct := e.account(t, biz, 0)
	e.fill(t, biz, acct, 70, 100_000)
	run, err := e.svc.Run(e.ctx, caller(owner), biz, 30)
	if err != nil {
		t.Fatal(err)
	}

	const insertPoint = `INSERT INTO forecast_points (run_id, business_id, day, net_kobo, balance_lower_kobo, balance_median_kobo, balance_upper_kobo)
		VALUES ($1, $2, $3, 0, 0, 0, 0)`
	for name, day := range map[string]string{
		"after the horizon": "2026-03-31", // as_of is 2026-02-28, so day 31 is out of range
		"far future":        "2030-01-01",
		"on as_of itself":   "2026-02-28",
		"duplicate day":     "2026-03-05",
	} {
		if _, err := e.pool.Exec(e.ctx, insertPoint, run.ID, biz, day); err == nil {
			t.Errorf("%s: extra point accepted", name)
		}
	}
	if n := e.count(t, `SELECT count(*) FROM forecast_points WHERE run_id = $1`, run.ID); n != 30 {
		t.Fatalf("run has %d points, want 30", n)
	}

	// A run committed with too few points, or none, must fail at commit.
	for name, points := range map[string]int{"no points": 0, "one of three points": 1} {
		err := db.WithTx(e.ctx, e.pool, func(tx pgx.Tx) error {
			var id uuid.UUID
			if err := tx.QueryRow(e.ctx, `
				INSERT INTO forecast_runs (business_id, requested_by, model, model_params, as_of, horizon_days, history_days, input_hash, opening_balance_kobo)
				VALUES ($1, $2, $3, '', DATE '2026-02-28', 3, 70, repeat('a', 64), 0) RETURNING id`, biz, owner, name).Scan(&id); err != nil {
				return err
			}
			for i := 0; i < points; i++ {
				if _, err := tx.Exec(e.ctx, insertPoint, id, biz, "2026-03-01"); err != nil {
					return err
				}
			}
			return nil
		})
		if err == nil {
			t.Errorf("%s: incomplete run committed", name)
		}
	}
}

func TestRunWithTheSameInputsReturnsTheSameRun(t *testing.T) {
	e := newEnv(t)
	owner := uuid.New()
	biz := e.business(t, owner)
	e.fill(t, biz, e.account(t, biz, 0), 60, 5_000)

	a, err := e.svc.Run(e.ctx, caller(owner), biz, 30)
	if err != nil {
		t.Fatal(err)
	}
	b, err := e.svc.Run(e.ctx, caller(owner), biz, 30)
	if err != nil || b.ID != a.ID {
		t.Fatalf("a repeat must return the same run: %v %v %v", err, a.ID, b.ID)
	}
	if n := e.count(t, `SELECT count(*) FROM forecast_runs WHERE business_id = $1`, biz); n != 1 {
		t.Fatalf("runs %d, want 1", n)
	}
	if n := e.count(t, `SELECT count(*) FROM audit_events WHERE business_id = $1 AND action = 'run_forecast'`, biz); n != 1 {
		t.Fatalf("a repeat must not add an audit row; got %d", n)
	}
	if _, err := e.svc.Run(e.ctx, caller(owner), biz, 14); err != nil {
		t.Fatal(err)
	}
	if n := e.count(t, `SELECT count(*) FROM forecast_runs WHERE business_id = $1`, biz); n != 2 {
		t.Fatalf("a different horizon is a different run; got %d", n)
	}
}

func TestRunRefusesUnderEightWeeksAndStoresNothing(t *testing.T) {
	e := newEnv(t)
	owner := uuid.New()
	biz := e.business(t, owner)
	e.fill(t, biz, e.account(t, biz, 0), 55, 5_000)

	if _, err := e.svc.Run(e.ctx, caller(owner), biz, 30); !errors.Is(err, forecastrun.ErrInsufficientHistory) {
		t.Fatalf("55 days: %v, want ErrInsufficientHistory", err)
	}
	if _, err := e.svc.Latest(e.ctx, caller(owner), biz, 30); !errors.Is(err, forecastrun.ErrNotFound) {
		t.Fatalf("latest with no run: %v, want ErrNotFound", err)
	}
	if n := e.count(t, `SELECT count(*) FROM forecast_runs`); n != 0 {
		t.Fatalf("runs %d, want 0", n)
	}
}

func TestRunIgnoresDeletedAccountsAndFutureRows(t *testing.T) {
	e := newEnv(t)
	owner := uuid.New()
	biz := e.business(t, owner)
	live := e.account(t, biz, 0)
	gone := e.account(t, biz, 777)
	e.exec(t, `UPDATE financial_accounts SET deleted_at = now() WHERE id = $1`, gone)
	e.fill(t, biz, live, 60, 1_000)
	e.exec(t, `
		INSERT INTO transactions (business_id, account_id, source, external_id, posted_on, amount_kobo, narration, category, category_rule, categorizer_version)
		VALUES ($1, $2, 'csv', 'future', DATE '2026-03-02', 9999999, 'seed', 'uncategorized', 'none', 1),
		       ($1, $3, 'csv', 'ghost', DATE '2026-02-27', 8888888, 'seed', 'uncategorized', 'none', 1)`, biz, live, gone)

	run, err := e.svc.Run(e.ctx, caller(owner), biz, 7)
	if err != nil {
		t.Fatal(err)
	}
	if run.OpeningBalanceKobo != 60*1_000 {
		t.Fatalf("balance %d: a deleted account or a future row leaked in", run.OpeningBalanceKobo)
	}
}

func TestAccessIsCheckedOnTheServer(t *testing.T) {
	e := newEnv(t)
	owner, viewer, stranger := uuid.New(), uuid.New(), uuid.New()
	biz := e.business(t, owner)
	e.member(t, biz, viewer, "viewer")
	e.fill(t, biz, e.account(t, biz, 0), 60, 5_000)
	other := e.business(t, uuid.New())

	if _, err := e.svc.Run(e.ctx, caller(viewer), biz, 30); !errors.Is(err, forecastrun.ErrForbidden) {
		t.Fatalf("viewer run: %v, want ErrForbidden", err)
	}
	if _, err := e.svc.Run(e.ctx, caller(stranger), biz, 30); !errors.Is(err, authz.ErrNoMembership) {
		t.Fatalf("stranger run: %v, want ErrNoMembership", err)
	}
	if _, err := e.svc.Run(e.ctx, caller(owner), other, 30); !errors.Is(err, authz.ErrNoMembership) {
		t.Fatalf("another business: %v, want ErrNoMembership", err)
	}
	if _, err := e.svc.Run(e.ctx, caller(owner), uuid.New(), 30); !errors.Is(err, forecastrun.ErrNotFound) {
		t.Fatalf("unknown business: %v, want ErrNotFound", err)
	}
	if _, err := e.svc.Run(e.ctx, caller(owner), biz, 30); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.Latest(e.ctx, caller(viewer), biz, 30); err != nil {
		t.Fatalf("a viewer may read the forecast: %v", err)
	}
	if _, err := e.svc.Latest(e.ctx, caller(stranger), biz, 30); !errors.Is(err, authz.ErrNoMembership) {
		t.Fatalf("stranger latest: %v, want ErrNoMembership", err)
	}
	if _, err := e.svc.Run(e.ctx, caller(owner), biz, 0); !errors.Is(err, forecastrun.ErrBadHorizon) {
		t.Fatalf("horizon 0: %v, want ErrBadHorizon", err)
	}
}

// Only a fixed list of horizons may be stored, so runs per business grow by at most that many a day.
func TestOnlyAllowedHorizonsAreAccepted(t *testing.T) {
	e := newEnv(t)
	owner := uuid.New()
	biz := e.business(t, owner)
	acct := e.account(t, biz, 0)
	e.fill(t, biz, acct, 70, 100_000)

	for _, horizon := range []int{1, 8, 29, 45, 91} {
		if _, err := e.svc.Run(e.ctx, caller(owner), biz, horizon); !errors.Is(err, forecastrun.ErrBadHorizon) {
			t.Errorf("horizon %d: %v, want ErrBadHorizon", horizon, err)
		}
	}
	for _, horizon := range forecastrun.AllowedHorizons {
		if _, err := e.svc.Run(e.ctx, caller(owner), biz, horizon); err != nil {
			t.Errorf("horizon %d: %v, want accepted", horizon, err)
		}
	}
	if n := e.count(t, `SELECT count(*) FROM forecast_runs WHERE business_id = $1`, biz); n != len(forecastrun.AllowedHorizons) {
		t.Fatalf("%d runs stored, want %d", n, len(forecastrun.AllowedHorizons))
	}
}
