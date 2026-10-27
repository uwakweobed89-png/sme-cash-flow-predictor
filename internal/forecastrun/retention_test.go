// internal/forecastrun/retention_test.go
package forecastrun_test

import (
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/db"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/forecastrun"
)

// age moves every stored run back in time. Rows are immutable, so the guard trigger is switched off for
// this one update; that is test setup only.
func (e *env) age(t *testing.T, days int) {
	t.Helper()
	e.exec(t, `ALTER TABLE forecast_runs DISABLE TRIGGER forecast_runs_no_change`)
	e.exec(t, `UPDATE forecast_runs SET created_at = created_at - make_interval(days => $1)`, days)
	e.exec(t, `ALTER TABLE forecast_runs ENABLE TRIGGER forecast_runs_no_change`)
}

// ageBy moves every stored run back by an interval such as '20 hours'; same setup-only trigger bypass as age.
func (e *env) ageBy(t *testing.T, interval string) {
	t.Helper()
	e.exec(t, `ALTER TABLE forecast_runs DISABLE TRIGGER forecast_runs_no_change`)
	e.exec(t, `UPDATE forecast_runs SET created_at = created_at - $1::interval`, interval)
	e.exec(t, `ALTER TABLE forecast_runs ENABLE TRIGGER forecast_runs_no_change`)
}

// twoGenerations stores an older and a newer 30 day run plus a lone 7 day run, then ages them all.
func (e *env) twoGenerations(t *testing.T, owner, biz uuid.UUID, ageDays int) (older, newer, seven forecastrun.Run) {
	t.Helper()
	acct := e.account(t, biz, 0)
	e.fill(t, biz, acct, 70, 100_000)
	var err error
	if older, err = e.svc.Run(e.ctx, caller(owner), biz, 30); err != nil {
		t.Fatal(err)
	}
	later := forecastrun.NewService(e.pool).WithClock(func() time.Time { return today.AddDate(0, 0, 1) })
	if newer, err = later.Run(e.ctx, caller(owner), biz, 30); err != nil || newer.ID == older.ID {
		t.Fatalf("a later as_of must store a second run: %v", err)
	}
	if seven, err = e.svc.Run(e.ctx, caller(owner), biz, 7); err != nil {
		t.Fatal(err)
	}
	e.age(t, ageDays)
	return older, newer, seven
}

func (e *env) runExists(t *testing.T, id uuid.UUID) bool {
	t.Helper()
	return e.count(t, `SELECT count(*) FROM forecast_runs WHERE id = $1`, id) == 1
}

func TestPruneRemovesOnlyOldRunsThatAreNotTheLatestForTheirHorizon(t *testing.T) {
	e := newEnv(t)
	owner := uuid.New()
	biz := e.business(t, owner)
	older, newer, seven := e.twoGenerations(t, owner, biz, 40)

	var removed int
	if err := e.pool.QueryRow(e.ctx, `SELECT prune_forecasts($1)`, biz).Scan(&removed); err != nil || removed != 1 {
		t.Fatalf("prune removed %d, err %v, want exactly the older 30 day run", removed, err)
	}
	if e.runExists(t, older.ID) {
		t.Fatal("the old, superseded run must be pruned")
	}
	if n := e.count(t, `SELECT count(*) FROM forecast_points WHERE run_id = $1`, older.ID); n != 0 {
		t.Fatalf("%d points left behind for the pruned run", n)
	}
	for name, run := range map[string]forecastrun.Run{"newer 30": newer, "lone 7": seven} {
		if !e.runExists(t, run.ID) {
			t.Fatalf("the latest run for its horizon (%s) must survive an old age", name)
		}
		if n := e.count(t, `SELECT count(*) FROM forecast_points WHERE run_id = $1`, run.ID); n != run.HorizonDays {
			t.Fatalf("%s lost points: %d", name, n)
		}
	}
	if got, err := e.svc.Latest(e.ctx, caller(owner), biz, 30); err != nil || got.ID != newer.ID {
		t.Fatalf("latest after prune: %v %+v", err, got)
	}
}

func TestPruneLeavesRecentRunsAlone(t *testing.T) {
	e := newEnv(t)
	owner := uuid.New()
	biz := e.business(t, owner)
	older, _, _ := e.twoGenerations(t, owner, biz, 10)

	var removed int
	if err := e.pool.QueryRow(e.ctx, `SELECT prune_forecasts($1)`, biz).Scan(&removed); err != nil || removed != 0 {
		t.Fatalf("prune removed %d, err %v, want 0 for runs younger than the retention window", removed, err)
	}
	if !e.runExists(t, older.ID) {
		t.Fatal("a recent superseded run is still immutable")
	}
}

// The rule lives in the database, so a caller that forges the prune setting still cannot delete a run
// the rule protects.
func TestForgedPruneSettingCannotDeleteProtectedRuns(t *testing.T) {
	e := newEnv(t)
	owner := uuid.New()
	biz := e.business(t, owner)
	older, newer, _ := e.twoGenerations(t, owner, biz, 40)

	forge := func(statement string, id uuid.UUID) error {
		return db.WithTx(e.ctx, e.pool, func(tx pgx.Tx) error {
			if _, err := tx.Exec(e.ctx, `SELECT set_config('app.forecast_prune', $1, true)`, biz.String()); err != nil {
				return err
			}
			_, err := tx.Exec(e.ctx, statement, id)
			return err
		})
	}
	if err := forge(`DELETE FROM forecast_points WHERE run_id = $1`, newer.ID); err == nil {
		t.Fatal("the latest run's points must not be deletable")
	}
	if err := forge(`DELETE FROM forecast_runs WHERE id = $1`, newer.ID); err == nil {
		t.Fatal("the latest run must not be deletable")
	}
	if _, err := e.pool.Exec(e.ctx, `DELETE FROM forecast_runs WHERE id = $1`, older.ID); err == nil {
		t.Fatal("without the prune setting even an old run must stay")
	}

	e.age(t, -35) // the same runs are now only 5 days old
	if err := forge(`DELETE FROM forecast_points WHERE run_id = $1`, older.ID); err == nil {
		t.Fatal("a recent run's points must not be deletable")
	}
	if !e.runExists(t, older.ID) || !e.runExists(t, newer.ID) {
		t.Fatal("a forged setting removed a protected run")
	}
}

func TestPruneReclaimsTheCapSoAnOldBusinessIsNotLockedOut(t *testing.T) {
	e := newEnv(t)
	owner := uuid.New()
	biz := e.business(t, owner)
	older, newer, _ := e.twoGenerations(t, owner, biz, 10)
	full := e.svc.WithMaxRuns(3) // the business already holds 3 runs

	if _, err := full.Run(e.ctx, caller(owner), biz, 14); !errors.Is(err, forecastrun.ErrTooManyRuns) {
		t.Fatalf("while every run is recent the cap must hold: %v", err)
	}
	e.age(t, 30) // now 40 days old
	fresh, err := full.Run(e.ctx, caller(owner), biz, 14)
	if err != nil {
		t.Fatalf("an old superseded run must be pruned to make room: %v", err)
	}
	if e.runExists(t, older.ID) || !e.runExists(t, newer.ID) || !e.runExists(t, fresh.ID) {
		t.Fatal("expected the superseded run gone and the newest 30 day run and the new run kept")
	}
}

func TestDailyRunLimitStopsAFloodButNotRerunsOrOldRuns(t *testing.T) {
	e := newEnv(t)
	owner := uuid.New()
	biz := e.business(t, owner)
	acct := e.account(t, biz, 0)
	e.fill(t, biz, acct, 70, 100_000)
	limited := e.svc.WithDailyRuns(2)

	for _, horizon := range []int{7, 14} {
		if _, err := limited.Run(e.ctx, caller(owner), biz, horizon); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := limited.Run(e.ctx, caller(owner), biz, 14); err != nil {
		t.Fatalf("re-running unchanged data stores nothing and must not hit the daily limit: %v", err)
	}
	if _, err := limited.Run(e.ctx, caller(owner), biz, 30); !errors.Is(err, forecastrun.ErrRunLimitToday) {
		t.Fatalf("third new run today: %v, want ErrRunLimitToday", err)
	}
	if n := e.count(t, `SELECT count(*) FROM forecast_runs WHERE business_id = $1`, biz); n != 2 {
		t.Fatalf("%d runs stored, want 2 (the refused run must leave nothing behind)", n)
	}
	e.age(t, 2)
	if _, err := limited.Run(e.ctx, caller(owner), biz, 30); err != nil {
		t.Fatalf("runs older than a day no longer count: %v", err)
	}
}

func TestDailyRunLimitReportsWhenTheOldestCountedRunAgesOut(t *testing.T) {
	e := newEnv(t)
	owner := uuid.New()
	biz := e.business(t, owner)
	acct := e.account(t, biz, 0)
	e.fill(t, biz, acct, 70, 100_000)
	limited := e.svc.WithDailyRuns(2)

	if _, err := limited.Run(e.ctx, caller(owner), biz, 7); err != nil {
		t.Fatal(err)
	}
	e.ageBy(t, "20 hours") // the 7 day run is now the oldest counted run
	if _, err := limited.Run(e.ctx, caller(owner), biz, 14); err != nil {
		t.Fatal(err)
	}
	_, err := limited.Run(e.ctx, caller(owner), biz, 30)
	var limit *forecastrun.RunLimitError
	if !errors.As(err, &limit) || !errors.Is(err, forecastrun.ErrRunLimitToday) {
		t.Fatalf("third new run: %v, want a RunLimitError", err)
	}
	// One slot opens when the 20 hour old run leaves the window, about 4 hours from now; the newest run
	// would say about 24 hours.
	if limit.RetryAfter < 3*time.Hour+55*time.Minute || limit.RetryAfter > 4*time.Hour+time.Minute {
		t.Fatalf("RetryAfter = %v, want about 4h", limit.RetryAfter)
	}
}

// A newer run at another horizon does not supersede this horizon's latest run.
func TestPruneKeepsTheLatestRunOfAHorizonWhenOnlyAnotherHorizonIsNewer(t *testing.T) {
	e := newEnv(t)
	owner := uuid.New()
	biz := e.business(t, owner)
	acct := e.account(t, biz, 0)
	e.fill(t, biz, acct, 70, 100_000)
	thirty, err := e.svc.Run(e.ctx, caller(owner), biz, 30)
	if err != nil {
		t.Fatal(err)
	}
	later := forecastrun.NewService(e.pool).WithClock(func() time.Time { return today.AddDate(0, 0, 1) })
	seven, err := later.Run(e.ctx, caller(owner), biz, 7)
	if err != nil {
		t.Fatal(err)
	}
	e.age(t, 40)

	var removed int
	if err := e.pool.QueryRow(e.ctx, `SELECT prune_forecasts($1)`, biz).Scan(&removed); err != nil || removed != 0 {
		t.Fatalf("prune removed %d, err %v, want 0: each run is the latest for its own horizon", removed, err)
	}
	if !e.runExists(t, thirty.ID) || !e.runExists(t, seven.ID) {
		t.Fatal("a run was pruned although no newer run exists at its horizon")
	}
}

// The prune setting names one business; it cannot be pointed at another business's runs.
func TestForgedPruneSettingForAnotherBusinessCannotDelete(t *testing.T) {
	e := newEnv(t)
	owner := uuid.New()
	biz := e.business(t, owner)
	other := e.business(t, owner)
	older, _, _ := e.twoGenerations(t, owner, biz, 40)

	err := db.WithTx(e.ctx, e.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(e.ctx, `SELECT set_config('app.forecast_prune', $1, true)`, other.String()); err != nil {
			return err
		}
		_, err := tx.Exec(e.ctx, `DELETE FROM forecast_runs WHERE id = $1`, older.ID)
		return err
	})
	if err == nil || !e.runExists(t, older.ID) {
		t.Fatalf("a prune setting for another business deleted a prunable run (err %v)", err)
	}
}

// Writers of one business are serialized, so the daily limit holds when runs arrive together.
func TestDailyRunLimitHoldsUnderConcurrentRuns(t *testing.T) {
	e := newEnv(t)
	owner := uuid.New()
	biz := e.business(t, owner)
	acct := e.account(t, biz, 0)
	e.fill(t, biz, acct, 70, 100_000)
	limited := e.svc.WithDailyRuns(2)

	var wg sync.WaitGroup
	errs := make([]error, len(forecastrun.AllowedHorizons))
	for i, horizon := range forecastrun.AllowedHorizons {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, errs[i] = limited.Run(e.ctx, caller(owner), biz, horizon)
		}()
	}
	wg.Wait()
	var stored, refused int
	for _, err := range errs {
		switch {
		case err == nil:
			stored++
		case errors.Is(err, forecastrun.ErrRunLimitToday):
			refused++
		default:
			t.Fatalf("unexpected error: %v", err)
		}
	}
	if stored != 2 || refused != len(errs)-2 {
		t.Fatalf("%d stored, %d refused, want 2 stored", stored, refused)
	}
	if n := e.count(t, `SELECT count(*) FROM forecast_runs WHERE business_id = $1`, biz); n != 2 {
		t.Fatalf("%d runs stored, want 2", n)
	}
}
