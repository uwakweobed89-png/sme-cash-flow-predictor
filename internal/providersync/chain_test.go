// internal/providersync/chain_test.go
package providersync_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/connections"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/forecastrun"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/jobs"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/providersync"
)

func (e *env) chained(next jobs.Handler) jobs.Handler {
	return providersync.EnqueueForecastAfter(next, e.pool, jobs.NewQueue(e.pool))
}

func (e *env) syncJob(t *testing.T, h jobs.Handler) error {
	t.Helper()
	payload, _ := connections.NewSyncJob(e.conn, jan5, jan5.Add(24*time.Hour))
	return h(e.ctx, jobs.Job{ID: uuid.New(), Type: providersync.JobType, Payload: payload})
}

func TestChainEnqueuesRunForecastOnlyAfterSyncSucceeds(t *testing.T) {
	e := newEnv(t, twoPages())

	failing := e.chained(func(context.Context, jobs.Job) error { return errors.New("sync broke") })
	if err := e.syncJob(t, failing); err == nil {
		t.Fatal("a failed sync must fail the job")
	}
	if n := e.count(t, `SELECT count(*) FROM jobs WHERE type = $1`, forecastrun.JobType); n != 0 {
		t.Fatalf("%d forecast jobs after a failed sync, want 0", n)
	}

	if err := e.syncJob(t, e.chained(e.handler)); err != nil {
		t.Fatal(err)
	}
	if n := e.count(t, `SELECT count(*) FROM jobs WHERE type = $1`, forecastrun.JobType); n != 1 {
		t.Fatalf("%d forecast jobs after a good sync, want 1", n)
	}
	if err := e.syncJob(t, e.chained(e.handler)); err != nil {
		t.Fatal(err)
	}
	if n := e.count(t, `SELECT count(*) FROM jobs WHERE type = $1`, forecastrun.JobType); n != 1 {
		t.Fatalf("%d forecast jobs after a second sync the same day, want still 1", n)
	}
}

func TestChainUsesConnectionCreatorAsRequestedBy(t *testing.T) {
	e := newEnv(t, twoPages())
	var creator uuid.UUID
	must(t, e.pool.QueryRow(e.ctx, `SELECT created_by FROM provider_connections WHERE id = $1`, e.conn).Scan(&creator))

	if err := e.syncJob(t, e.chained(e.handler)); err != nil {
		t.Fatal(err)
	}
	var raw []byte
	must(t, e.pool.QueryRow(e.ctx, `SELECT payload FROM jobs WHERE type = $1`, forecastrun.JobType).Scan(&raw))
	var got forecastrun.JobPayload
	must(t, json.Unmarshal(raw, &got))
	if got.BusinessID != e.biz || got.RequestedBy != creator || got.HorizonDays != 30 {
		t.Fatalf("payload %+v, want business %v requested by %v horizon 30", got, e.biz, creator)
	}
}

func TestChainRejectsMalformedPayloadWithoutRunningSync(t *testing.T) {
	e := newEnv(t, twoPages())
	called := false
	h := e.chained(func(context.Context, jobs.Job) error { called = true; return nil })
	err := h(e.ctx, jobs.Job{ID: uuid.New(), Type: providersync.JobType, Payload: []byte(`{"connection_id":"x","extra":1}`)})
	if err == nil || !jobs.IsPermanent(err) || called {
		t.Fatalf("err = %v, sync called = %v, want a permanent error and no sync", err, called)
	}
}
