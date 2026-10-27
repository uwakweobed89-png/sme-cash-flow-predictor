// internal/alerts/job_test.go
package alerts_test

import (
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/alerts"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/db"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/jobs"
)

func (e *env) evaluateJob(payload []byte) error {
	return alerts.NewJobHandler(e.svc)(e.ctx, jobs.Job{ID: uuid.New(), Type: alerts.JobType, Payload: payload})
}

func TestEvaluateJobUnknownRunIsPermanent(t *testing.T) {
	e := newEnv(t)
	err := e.evaluateJob([]byte(`{"run_id":"` + uuid.NewString() + `"}`))
	if err == nil || !jobs.IsPermanent(err) {
		t.Fatalf("err = %v, want a permanent error", err)
	}
}

func TestEvaluateJobMalformedPayloadIsPermanent(t *testing.T) {
	e := newEnv(t)
	for _, raw := range []string{`not json`, `{"run_id":"` + uuid.NewString() + `","extra":1}`, `{}`} {
		if err := e.evaluateJob([]byte(raw)); err == nil || !jobs.IsPermanent(err) {
			t.Fatalf("payload %q: err = %v, want a permanent error", raw, err)
		}
	}
}

func TestEvaluateJobOpensTheAlertForAStoredRun(t *testing.T) {
	e := newEnv(t)
	run := e.seedRun(t, "2026-10-31", 30, dipping(30))
	if err := e.evaluateJob([]byte(`{"run_id":"` + run.String() + `"}`)); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := e.pool.QueryRow(e.ctx, `SELECT count(*) FROM alerts WHERE business_id = $1 AND status = 'open'`, e.biz).Scan(&n); err != nil || n != 1 {
		t.Fatalf("open alerts = %d (%v), want 1", n, err)
	}
}

func TestOnRunCreatedQueuesEvaluationForThirtyDayRunsOnly(t *testing.T) {
	e := newEnv(t)
	q := jobs.NewQueue(e.pool)
	hook := alerts.OnRunCreated(q)
	call := func(horizon int) {
		t.Helper()
		err := db.WithTx(e.ctx, e.pool, func(tx pgx.Tx) error { return hook(e.ctx, tx, e.biz, uuid.New(), horizon) })
		if err != nil {
			t.Fatal(err)
		}
	}
	count := func() int {
		var n int
		if err := e.pool.QueryRow(e.ctx, `SELECT count(*) FROM jobs WHERE type = $1`, alerts.JobType).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	call(7)
	call(14)
	if n := count(); n != 0 {
		t.Fatalf("%d evaluate jobs for 7 and 14 day runs, want 0", n)
	}
	call(30)
	if n := count(); n != 1 {
		t.Fatalf("%d evaluate jobs for a 30 day run, want 1", n)
	}
}

func TestEvaluateJobForABusinessEvaluatesItsLatestRun(t *testing.T) {
	e := newEnv(t)
	e.seedRun(t, "2026-10-31", 30, dipping(30))
	if err := e.evaluateJob([]byte(`{"business_id":"` + e.biz.String() + `"}`)); err != nil {
		t.Fatal(err)
	}
	if got := e.only(t); got.status != "open" {
		t.Fatalf("alert %+v, want open", got)
	}
}

func TestEvaluateJobRejectsAmbiguousPayloads(t *testing.T) {
	e := newEnv(t)
	both := `{"run_id":"` + uuid.NewString() + `","business_id":"` + uuid.NewString() + `"}`
	for _, raw := range []string{both, `{"business_id":"` + uuid.Nil.String() + `"}`, `{"business_id":"x"}`, `{"business_id":"` + uuid.NewString() + `","extra":1}`} {
		if err := e.evaluateJob([]byte(raw)); err == nil || !jobs.IsPermanent(err) {
			t.Fatalf("payload %q: err = %v, want a permanent error", raw, err)
		}
	}
}

func TestOnReserveChangedQueuesADistinctJobPerChangeAndDedupesAReplay(t *testing.T) {
	e := newEnv(t)
	q := jobs.NewQueue(e.pool)
	hook := alerts.OnReserveChanged(q)
	change := func(reserveKobo int64, times int) {
		t.Helper()
		err := db.WithTx(e.ctx, e.pool, func(tx pgx.Tx) error {
			if _, err := tx.Exec(e.ctx, `UPDATE businesses SET operating_reserve_kobo = $2, updated_at = now() WHERE id = $1`, e.biz, reserveKobo); err != nil {
				return err
			}
			for i := 0; i < times; i++ {
				if err := hook(e.ctx, tx, e.biz, reserveKobo); err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	count := func() int {
		var n int
		if err := e.pool.QueryRow(e.ctx, `SELECT count(*) FROM jobs WHERE type = $1 AND payload->>'business_id' = $2`, alerts.JobType, e.biz.String()).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	change(5, 2)
	if n := count(); n != 1 {
		t.Fatalf("%d jobs after one change enqueued twice, want 1", n)
	}
	change(0, 1)
	change(5, 1)
	if n := count(); n != 3 {
		t.Fatalf("%d jobs after three changes, want 3", n)
	}
}
