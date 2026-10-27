// internal/forecastrun/hook_test.go
package forecastrun_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func TestOnCreateHookRunsInTheRunTransactionAndRollsBackWithIt(t *testing.T) {
	e := newEnv(t)
	owner := uuid.New()
	biz := e.business(t, owner)
	acct := e.account(t, biz, 0)
	e.fill(t, biz, acct, 70, 100_000)

	boom := errors.New("hook failed")
	var seenBiz, seenRun uuid.UUID
	var seenHorizon, seenPoints int
	failing := e.svc.WithOnCreate(func(ctx context.Context, tx pgx.Tx, businessID, runID uuid.UUID, horizonDays int) error {
		seenBiz, seenRun, seenHorizon = businessID, runID, horizonDays
		// The run and its points are visible inside the transaction, so the hook sees the whole run.
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM forecast_points WHERE run_id = $1`, runID).Scan(&seenPoints); err != nil {
			return err
		}
		return boom
	})
	if _, err := failing.Run(e.ctx, caller(owner), biz, 30); err == nil {
		t.Fatal("a hook error must fail the run")
	}
	if seenBiz != biz || seenRun == uuid.Nil || seenHorizon != 30 || seenPoints != 30 {
		t.Fatalf("hook saw biz %v run %v horizon %d points %d", seenBiz, seenRun, seenHorizon, seenPoints)
	}
	if n := e.count(t, `SELECT count(*) FROM forecast_runs WHERE business_id = $1`, biz); n != 0 {
		t.Fatalf("%d runs stored, want 0 after the hook failed", n)
	}
	if n := e.count(t, `SELECT count(*) FROM audit_events WHERE business_id = $1 AND action = 'run_forecast'`, biz); n != 0 {
		t.Fatalf("%d audit rows, want 0 after the hook failed", n)
	}

	var calls int
	counting := e.svc.WithOnCreate(func(context.Context, pgx.Tx, uuid.UUID, uuid.UUID, int) error {
		calls++
		return nil
	})
	if _, err := counting.Run(e.ctx, caller(owner), biz, 30); err != nil || calls != 1 {
		t.Fatalf("run %v, hook calls %d", err, calls)
	}
}

func TestRerunOfUnchangedDataDoesNotCallHook(t *testing.T) {
	e := newEnv(t)
	owner := uuid.New()
	biz := e.business(t, owner)
	acct := e.account(t, biz, 0)
	e.fill(t, biz, acct, 70, 100_000)

	var calls int
	svc := e.svc.WithOnCreate(func(context.Context, pgx.Tx, uuid.UUID, uuid.UUID, int) error {
		calls++
		return nil
	})
	first, err := svc.Run(e.ctx, caller(owner), biz, 30)
	if err != nil || !first.Created {
		t.Fatalf("first run: %v created %v", err, first.Created)
	}
	again, err := svc.Run(e.ctx, caller(owner), biz, 30)
	if err != nil || again.Created || again.ID != first.ID {
		t.Fatalf("second run: %v %+v", err, again)
	}
	if calls != 1 {
		t.Fatalf("hook called %d times, want 1", calls)
	}
	if _, err := e.svc.Run(e.ctx, caller(owner), biz, 7); err != nil {
		t.Fatalf("a service without a hook must still run: %v", err)
	}
}
