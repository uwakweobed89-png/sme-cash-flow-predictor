// internal/jobs/queue_test.go
package jobs_test

import (
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/jobs"
)

const lease = 30 * time.Second

func TestEnqueueIsIdempotentOnKey(t *testing.T) {
	e := newEnv(t)
	first, created := e.enqueue(t, "k1", 3)
	second, createdAgain := e.enqueue(t, "k1", 3)
	if !created || createdAgain || first != second {
		t.Fatalf("first=%s created=%v second=%s created=%v", first, created, second, createdAgain)
	}
	var n int
	if err := e.pool.QueryRow(e.ctx, `SELECT count(*) FROM jobs`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("rows=%d err=%v", n, err)
	}
}

func TestClaimIsExclusive(t *testing.T) {
	e := newEnv(t)
	const total = 20
	for i := 0; i < total; i++ {
		e.enqueue(t, fmt.Sprintf("k%d", i), 3)
	}
	var mu sync.Mutex
	claimed := map[uuid.UUID]int{}
	var wg sync.WaitGroup
	for w := 0; w < 8; w++ {
		wg.Add(1)
		go func(worker int) {
			defer wg.Done()
			for {
				job, err := e.q.Claim(e.ctx, fmt.Sprintf("w%d", worker), lease)
				if err != nil {
					t.Error(err)
					return
				}
				if job == nil {
					return
				}
				mu.Lock()
				claimed[job.ID]++
				mu.Unlock()
			}
		}(w)
	}
	wg.Wait()
	if len(claimed) != total {
		t.Fatalf("claimed %d distinct jobs, want %d", len(claimed), total)
	}
	for id, n := range claimed {
		if n != 1 {
			t.Fatalf("job %s claimed %d times", id, n)
		}
	}
}

func TestFailRetriesWithBackoffThenDies(t *testing.T) {
	e := newEnv(t)
	id, _ := e.enqueue(t, "k1", 2)
	job, err := e.q.Claim(e.ctx, "w1", lease)
	if err != nil || job == nil || job.Attempts != 1 {
		t.Fatalf("claim: %+v %v", job, err)
	}
	if err := e.q.Fail(e.ctx, job.ID, "w1", errors.New("provider timeout"), true, time.Minute); err != nil {
		t.Fatal(err)
	}
	status, attempts, lastError, runAt := e.row(t, id)
	if status != "queued" || attempts != 1 || lastError == nil || *lastError != "provider timeout" || !runAt.After(e.now) {
		t.Fatalf("after first failure: %s %d %v %v", status, attempts, lastError, runAt)
	}
	if again, _ := e.q.Claim(e.ctx, "w1", lease); again != nil {
		t.Fatal("a job in backoff must not be claimable yet")
	}
	e.now = e.now.Add(2 * time.Minute)
	job, err = e.q.Claim(e.ctx, "w1", lease)
	if err != nil || job == nil || job.Attempts != 2 {
		t.Fatalf("second claim: %+v %v", job, err)
	}
	if err := e.q.Fail(e.ctx, job.ID, "w1", errors.New("still down"), true, time.Minute); err != nil {
		t.Fatal(err)
	}
	if status, _, _, _ := e.row(t, id); status != "dead" {
		t.Fatalf("attempts exhausted: status %s, want dead", status)
	}
}

func TestNonRetryableFailGoesStraightToDead(t *testing.T) {
	e := newEnv(t)
	id, _ := e.enqueue(t, "k1", 5)
	job, _ := e.q.Claim(e.ctx, "w1", lease)
	if err := e.q.Fail(e.ctx, job.ID, "w1", errors.New("cap reached"), false, 0); err != nil {
		t.Fatal(err)
	}
	if status, _, lastError, _ := e.row(t, id); status != "dead" || lastError == nil {
		t.Fatalf("status %s lastError %v", status, lastError)
	}
}

func TestLastErrorIsTruncatedOnARuneBoundary(t *testing.T) {
	e := newEnv(t)
	id, _ := e.enqueue(t, "k1", 1)
	job, _ := e.q.Claim(e.ctx, "w1", lease)
	long := make([]rune, 400)
	for i := range long {
		long[i] = '₦' // three bytes each, so a byte cut would split a rune
	}
	if err := e.q.Fail(e.ctx, job.ID, "w1", errors.New(string(long)), false, 0); err != nil {
		t.Fatalf("a long multi-byte error must still be recorded: %v", err)
	}
	_, _, lastError, _ := e.row(t, id)
	if lastError == nil || len(*lastError) > 500 {
		t.Fatalf("last_error not truncated: %v", lastError)
	}
}

func TestReapRequeuesExpiredLeaseAndKillsExhausted(t *testing.T) {
	e := newEnv(t)
	retry, _ := e.enqueue(t, "retry", 3)
	exhausted, _ := e.enqueue(t, "exhausted", 1)
	healthy, _ := e.enqueue(t, "healthy", 3)
	for i := 0; i < 3; i++ {
		if job, err := e.q.Claim(e.ctx, "w1", lease); err != nil || job == nil {
			t.Fatalf("claim %d: %v %v", i, job, err)
		}
	}
	if _, err := e.pool.Exec(e.ctx, `UPDATE jobs SET lease_expires_at = $1 WHERE id = $2`, e.now.Add(time.Hour), healthy); err != nil {
		t.Fatal(err)
	}
	e.now = e.now.Add(time.Minute)
	requeued, dead, err := e.q.Reap(e.ctx)
	if err != nil || requeued != 1 || dead != 1 {
		t.Fatalf("requeued=%d dead=%d err=%v", requeued, dead, err)
	}
	if s, _, _, _ := e.row(t, retry); s != "queued" {
		t.Fatalf("retry job: %s", s)
	}
	if s, _, le, _ := e.row(t, exhausted); s != "dead" || le == nil || *le != "lease expired" {
		t.Fatalf("exhausted job: %s %v", s, le)
	}
	if s, _, _, _ := e.row(t, healthy); s != "running" {
		t.Fatalf("healthy job: %s", s)
	}
}

func TestHeartbeatAndCompleteAfterLosingTheLeaseAreRejected(t *testing.T) {
	e := newEnv(t)
	id, _ := e.enqueue(t, "k1", 3)
	a, _ := e.q.Claim(e.ctx, "A", lease)
	e.now = e.now.Add(time.Minute)
	if _, _, err := e.q.Reap(e.ctx); err != nil {
		t.Fatal(err)
	}
	b, err := e.q.Claim(e.ctx, "B", lease)
	if err != nil || b == nil || b.ID != a.ID {
		t.Fatalf("B should reclaim the job: %+v %v", b, err)
	}
	if err := e.q.Heartbeat(e.ctx, a.ID, "A", lease); !errors.Is(err, jobs.ErrLeaseLost) {
		t.Fatalf("stale heartbeat: %v", err)
	}
	if err := e.q.Complete(e.ctx, a.ID, "A"); !errors.Is(err, jobs.ErrLeaseLost) {
		t.Fatalf("stale complete: %v", err)
	}
	if err := e.q.Fail(e.ctx, a.ID, "A", errors.New("late"), true, 0); !errors.Is(err, jobs.ErrLeaseLost) {
		t.Fatalf("stale fail: %v", err)
	}
	if s, attempts, _, _ := e.row(t, id); s != "running" || attempts != 2 {
		t.Fatalf("job must stay with B: %s attempts %d", s, attempts)
	}
	if err := e.q.Complete(e.ctx, b.ID, "B"); err != nil {
		t.Fatal(err)
	}
	if s, _, _, _ := e.row(t, id); s != "done" {
		t.Fatalf("status %s", s)
	}
}

func TestEnqueueRevivesAFinishedOrDeadJobOnlyAfterAMinute(t *testing.T) {
	e := newEnv(t)
	id, _ := e.enqueue(t, "k1", 3)
	job, _ := e.q.Claim(e.ctx, "w1", lease)
	if err := e.q.Complete(e.ctx, job.ID, "w1"); err != nil {
		t.Fatal(err)
	}
	if same, runs := e.enqueue(t, "k1", 3); same != id || runs {
		t.Fatalf("within a minute a finished job is left alone: %s %v", same, runs)
	}
	e.now = e.now.Add(2 * time.Minute)
	again, runs := e.enqueue(t, "k1", 3)
	if again != id || !runs {
		t.Fatalf("after a minute the same key must run again: %s %v", again, runs)
	}
	if status, attempts, lastError, _ := e.row(t, id); status != "queued" || attempts != 0 || lastError != nil {
		t.Fatalf("revived job: %s attempts %d lastError %v", status, attempts, lastError)
	}

	// A dead job waits out a longer cooldown, so a permanently failing connection is not retried on every click.
	job, _ = e.q.Claim(e.ctx, "w1", lease)
	if err := e.q.Fail(e.ctx, job.ID, "w1", errors.New("cap reached"), false, 0); err != nil {
		t.Fatal(err)
	}
	e.now = e.now.Add(2 * time.Minute)
	if _, runs := e.enqueue(t, "k1", 3); runs {
		t.Fatal("a job that died moments ago must not be revived")
	}
	e.now = e.now.Add(15 * time.Minute)
	if _, runs := e.enqueue(t, "k1", 3); !runs {
		t.Fatal("a dead job must be revivable after the cooldown")
	}

	// A queued or running job is never touched.
	if _, runs := e.enqueue(t, "k1", 3); runs {
		t.Fatal("a queued job must not be re-enqueued")
	}
	job, _ = e.q.Claim(e.ctx, "w1", lease)
	e.now = e.now.Add(2 * time.Minute)
	if _, runs := e.enqueue(t, "k1", 3); runs {
		t.Fatal("a running job must not be re-enqueued")
	}
	if status, attempts, _, _ := e.row(t, id); status != "running" || attempts != job.Attempts {
		t.Fatalf("running job changed: %s %d", status, attempts)
	}
}
