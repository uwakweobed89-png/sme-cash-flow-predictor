// internal/forecastrun/job_test.go
package forecastrun_test

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/alerts"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/db"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/forecastrun"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/jobs"
)

func (e *env) runJob(t *testing.T, svc *forecastrun.Service, p forecastrun.JobPayload) error {
	t.Helper()
	raw, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	return svc.NewJobHandler()(e.ctx, jobs.Job{ID: uuid.New(), Type: forecastrun.JobType, Payload: raw})
}

func TestRunForecastJobStoresARunAndEnqueuesEvaluation(t *testing.T) {
	e := newEnv(t)
	owner := uuid.New()
	biz := e.business(t, owner)
	acct := e.account(t, biz, 0)
	e.fill(t, biz, acct, 70, 100_000)
	svc := e.svc.WithOnCreate(alerts.OnRunCreated(jobs.NewQueue(e.pool)))

	if err := e.runJob(t, svc, forecastrun.JobPayload{BusinessID: biz, RequestedBy: owner, HorizonDays: 30}); err != nil {
		t.Fatal(err)
	}
	if n := e.count(t, `SELECT count(*) FROM forecast_runs WHERE business_id = $1 AND requested_by = $2`, biz, owner); n != 1 {
		t.Fatalf("%d runs stored for the requesting user, want 1", n)
	}
	if n := e.count(t, `SELECT count(*) FROM jobs WHERE type = $1`, alerts.JobType); n != 1 {
		t.Fatalf("%d evaluate jobs, want 1", n)
	}
	if n := e.count(t, `SELECT count(*) FROM audit_events WHERE business_id = $1 AND action = 'run_forecast' AND request_id LIKE 'job:%'`, biz); n != 1 {
		t.Fatalf("%d job-attributed audit rows, want 1", n)
	}
}

func TestRunForecastJobWithDemotedUserDiesPermanently(t *testing.T) {
	e := newEnv(t)
	owner := uuid.New()
	biz := e.business(t, owner)
	acct := e.account(t, biz, 0)
	e.fill(t, biz, acct, 70, 100_000)
	viewer, stranger := uuid.New(), uuid.New()
	e.member(t, biz, viewer, "viewer")

	for name, user := range map[string]uuid.UUID{"viewer": viewer, "stranger": stranger} {
		err := e.runJob(t, e.svc, forecastrun.JobPayload{BusinessID: biz, RequestedBy: user, HorizonDays: 30})
		if err == nil || !jobs.IsPermanent(err) {
			t.Fatalf("%s: err = %v, want a permanent error", name, err)
		}
	}
	if n := e.count(t, `SELECT count(*) FROM forecast_runs WHERE business_id = $1`, biz); n != 0 {
		t.Fatalf("%d runs stored, want 0", n)
	}
}

func TestRunForecastJobInsufficientHistoryCompletesWithoutRun(t *testing.T) {
	e := newEnv(t)
	owner := uuid.New()
	biz := e.business(t, owner)
	e.account(t, biz, 0)

	if err := e.runJob(t, e.svc, forecastrun.JobPayload{BusinessID: biz, RequestedBy: owner, HorizonDays: 30}); err != nil {
		t.Fatalf("insufficient history must complete the job, got %v", err)
	}
	if n := e.count(t, `SELECT count(*) FROM forecast_runs WHERE business_id = $1`, biz); n != 0 {
		t.Fatalf("%d runs stored, want 0", n)
	}
}

func TestRunForecastJobDailyLimitCompletesWithoutRetry(t *testing.T) {
	e := newEnv(t)
	owner := uuid.New()
	biz := e.business(t, owner)
	acct := e.account(t, biz, 0)
	e.fill(t, biz, acct, 70, 100_000)
	limited := e.svc.WithDailyRuns(1)
	if _, err := limited.Run(e.ctx, caller(owner), biz, 7); err != nil {
		t.Fatal(err)
	}

	if err := e.runJob(t, limited, forecastrun.JobPayload{BusinessID: biz, RequestedBy: owner, HorizonDays: 30}); err != nil {
		t.Fatalf("the daily limit must complete the job, got %v", err)
	}
	if n := e.count(t, `SELECT count(*) FROM forecast_runs WHERE business_id = $1`, biz); n != 1 {
		t.Fatalf("%d runs stored, want only the first", n)
	}
}

func TestRunForecastJobMalformedPayloadIsPermanent(t *testing.T) {
	e := newEnv(t)
	raw := []byte(`{"business_id":"` + uuid.NewString() + `","requested_by":"` + uuid.NewString() + `","horizon_days":30,"extra":1}`)
	err := e.svc.NewJobHandler()(e.ctx, jobs.Job{ID: uuid.New(), Type: forecastrun.JobType, Payload: raw})
	if err == nil || !jobs.IsPermanent(err) {
		t.Fatalf("err = %v, want a permanent error", err)
	}
}

func TestRunForecastEnqueueKeyIsStablePerDay(t *testing.T) {
	e := newEnv(t)
	q := jobs.NewQueue(e.pool)
	p := forecastrun.JobPayload{BusinessID: uuid.New(), RequestedBy: uuid.New(), HorizonDays: 30}
	day := time.Date(2026, 3, 1, 9, 0, 0, 0, time.UTC)

	enqueue := func(payload forecastrun.JobPayload, at time.Time) {
		t.Helper()
		err := db.WithTx(e.ctx, e.pool, func(tx pgx.Tx) error { return forecastrun.EnqueueRun(e.ctx, q, tx, payload, at) })
		if err != nil {
			t.Fatal(err)
		}
	}
	enqueue(p, day)
	enqueue(p, day.Add(10*time.Hour)) // same UTC day
	if n := e.count(t, `SELECT count(*) FROM jobs WHERE type = $1`, forecastrun.JobType); n != 1 {
		t.Fatalf("%d jobs after two enqueues on one day, want 1", n)
	}
	enqueue(p, day.Add(24*time.Hour))
	other := p
	other.HorizonDays = 7
	enqueue(other, day)
	if n := e.count(t, `SELECT count(*) FROM jobs WHERE type = $1`, forecastrun.JobType); n != 3 {
		t.Fatalf("%d jobs, want 3 (new day and new horizon each get their own)", n)
	}
}
