// internal/jobs/worker_test.go
package jobs_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/db"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/jobs"
)

var quiet = slog.New(slog.NewTextHandler(io.Discard, nil))

// realEnv uses the wall clock, since workers poll and heartbeat in real time.
func realEnv(t *testing.T) *env {
	e := newEnv(t)
	e.q = jobs.NewQueue(e.pool)
	return e
}

func (e *env) enqueueType(t *testing.T, typ, key string, maxAttempts int) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	err := db.WithTx(e.ctx, e.pool, func(tx pgx.Tx) error {
		var err error
		id, _, err = e.q.Enqueue(e.ctx, tx, typ, []byte(`{}`), key, maxAttempts)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func fastSpec(h jobs.Handler) jobs.Spec {
	return jobs.Spec{Handler: h, Timeout: 5 * time.Second, MaxAttempts: 3, BackoffBase: time.Millisecond, BackoffMax: 5 * time.Millisecond}
}

func newWorker(e *env, id string, specs map[string]jobs.Spec) *jobs.Worker {
	return jobs.NewWorker(e.q, specs, quiet).
		WithID(id).
		WithTiming(10*time.Millisecond, 300*time.Millisecond, 50*time.Millisecond, 50*time.Millisecond)
}

// start runs the worker until the returned cancel is called, and returns a channel closed when Run returns.
func start(t *testing.T, w *jobs.Worker) (cancel context.CancelFunc, stopped <-chan struct{}) {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		if err := w.Run(ctx); err != nil {
			t.Error(err)
		}
	}()
	t.Cleanup(func() { cancel(); <-done })
	return cancel, done
}

func waitStatus(t *testing.T, e *env, id uuid.UUID, want string) (attempts int, lastError *string) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		status, attempts, lastError, _ := e.row(t, id)
		if status == want {
			return attempts, lastError
		}
		time.Sleep(20 * time.Millisecond)
	}
	status, _, _, _ := e.row(t, id)
	t.Fatalf("job %s: status %s, want %s", id, status, want)
	return 0, nil
}

func TestWorkerRunsHandlerAndCompletes(t *testing.T) {
	e := realEnv(t)
	id := e.enqueueType(t, "sync_provider", "k1", 3)
	var ran atomic.Int32
	start(t, newWorker(e, "w1", map[string]jobs.Spec{"sync_provider": fastSpec(func(context.Context, jobs.Job) error {
		ran.Add(1)
		return nil
	})}))
	waitStatus(t, e, id, "done")
	if ran.Load() != 1 {
		t.Fatalf("handler ran %d times", ran.Load())
	}
}

func TestKillTheWorkerMidJob(t *testing.T) {
	e := realEnv(t)
	id := e.enqueueType(t, "sync_provider", "k1", 3)
	var started, finished atomic.Int32
	block := make(chan struct{})
	handler := func(context.Context, jobs.Job) error {
		if started.Add(1) == 1 {
			<-block // the first run never finishes: its worker is killed
			return nil
		}
		finished.Add(1)
		return nil
	}
	specs := map[string]jobs.Spec{"sync_provider": fastSpec(handler)}

	killA, stoppedA := start(t, newWorker(e, "A", specs))
	for started.Load() == 0 {
		time.Sleep(10 * time.Millisecond)
	}
	killA()
	<-stoppedA
	if status, attempts, _, _ := e.row(t, id); status != "running" || attempts != 1 {
		t.Fatalf("killed worker must leave the job running for the reaper: %s attempts %d", status, attempts)
	}

	start(t, newWorker(e, "B", specs))
	attempts, _ := waitStatus(t, e, id, "done")
	if attempts != 2 || finished.Load() != 1 {
		t.Fatalf("attempts=%d finished=%d, want 2 and 1", attempts, finished.Load())
	}
	close(block) // A's abandoned handler returns late; nothing may change
	time.Sleep(100 * time.Millisecond)
	if status, attempts, _, _ := e.row(t, id); status != "done" || attempts != 2 {
		t.Fatalf("after the stale handler returned: %s attempts %d", status, attempts)
	}
}

func TestStaleWorkerCannotCompleteAfterLosingTheLease(t *testing.T) {
	e := realEnv(t)
	id := e.enqueueType(t, "sync_provider", "k1", 3)
	running := make(chan struct{})
	cancelled := make(chan struct{})
	handler := func(ctx context.Context, _ jobs.Job) error {
		close(running)
		<-ctx.Done() // returns only when the worker notices the lost lease
		close(cancelled)
		return nil // a handler that reports success after losing the lease must not complete the job
	}
	start(t, newWorker(e, "A", map[string]jobs.Spec{"sync_provider": fastSpec(handler)}))
	<-running
	if _, err := e.pool.Exec(e.ctx, `UPDATE jobs SET lease_expires_at = now() - interval '1 minute' WHERE id = $1`, id); err != nil {
		t.Fatal(err)
	}
	if _, _, err := e.q.Reap(e.ctx); err != nil {
		t.Fatal(err)
	}
	b, err := e.q.Claim(e.ctx, "B", time.Minute)
	if err != nil || b == nil || b.ID != id {
		t.Fatalf("B should take the job: %+v %v", b, err)
	}
	select {
	case <-cancelled:
	case <-time.After(5 * time.Second):
		t.Fatal("worker A never noticed it lost the lease")
	}
	time.Sleep(100 * time.Millisecond)
	var lockedBy string
	var status string
	if err := e.pool.QueryRow(e.ctx, `SELECT status, locked_by FROM jobs WHERE id = $1`, id).Scan(&status, &lockedBy); err != nil {
		t.Fatal(err)
	}
	if status != "running" || lockedBy != "B" {
		t.Fatalf("job must still belong to B: %s %s", status, lockedBy)
	}
}

func TestPanicIsRetriedThenDead(t *testing.T) {
	e := realEnv(t)
	id := e.enqueueType(t, "sync_provider", "k1", 2)
	start(t, newWorker(e, "w1", map[string]jobs.Spec{"sync_provider": fastSpec(func(context.Context, jobs.Job) error {
		panic("boom with customer text")
	})}))
	attempts, lastError := waitStatus(t, e, id, "dead")
	if attempts != 2 || lastError == nil || *lastError != "handler panicked" {
		t.Fatalf("attempts=%d lastError=%v: a panic message can carry row data and must not be stored", attempts, lastError)
	}
}

func TestPermanentErrorIsDeadImmediately(t *testing.T) {
	e := realEnv(t)
	id := e.enqueueType(t, "sync_provider", "k1", 5)
	start(t, newWorker(e, "w1", map[string]jobs.Spec{"sync_provider": fastSpec(func(context.Context, jobs.Job) error {
		return jobs.Permanent(errors.New("connection disabled"))
	})}))
	attempts, lastError := waitStatus(t, e, id, "dead")
	if attempts != 1 || lastError == nil || *lastError != "connection disabled" {
		t.Fatalf("attempts=%d lastError=%v", attempts, lastError)
	}
}

func TestHandlerTimeoutFailsRetryably(t *testing.T) {
	e := realEnv(t)
	id := e.enqueueType(t, "sync_provider", "k1", 2)
	spec := fastSpec(func(ctx context.Context, _ jobs.Job) error {
		<-ctx.Done()
		return ctx.Err()
	})
	spec.Timeout = 50 * time.Millisecond
	start(t, newWorker(e, "w1", map[string]jobs.Spec{"sync_provider": spec}))
	attempts, lastError := waitStatus(t, e, id, "dead")
	if attempts != 2 || lastError == nil {
		t.Fatalf("a timeout must be retried once before dying: attempts=%d lastError=%v", attempts, lastError)
	}
}

func TestUnknownJobTypeDies(t *testing.T) {
	e := realEnv(t)
	id := e.enqueueType(t, "mystery", "k1", 5)
	start(t, newWorker(e, "w1", map[string]jobs.Spec{}))
	attempts, lastError := waitStatus(t, e, id, "dead")
	if attempts != 1 || lastError == nil || *lastError != "unknown job type" {
		t.Fatalf("attempts=%d lastError=%v", attempts, lastError)
	}
}

func TestOpaqueErrorStoresOnlyThePublicText(t *testing.T) {
	e := realEnv(t)
	id := e.enqueueType(t, "sync_provider", "k1", 1)
	start(t, newWorker(e, "w1", map[string]jobs.Spec{"sync_provider": fastSpec(func(context.Context, jobs.Job) error {
		return jobs.Opaque(errors.New("duplicate key value (external_id)=(SECRET ROW TEXT)"), "database error")
	})}))
	_, lastError := waitStatus(t, e, id, "dead")
	if lastError == nil || *lastError != "database error" {
		t.Fatalf("lastError=%v", lastError)
	}
}
