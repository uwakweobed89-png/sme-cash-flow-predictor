// internal/jobs/queue.go
package jobs

import (
	"context"
	"errors"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// maxLastError bounds the stored failure text. Callers must pass messages that carry no secrets.
const maxLastError = 500

var ErrLeaseLost = errors.New("job lease lost")

type Job struct {
	ID          uuid.UUID
	Type        string
	Payload     []byte
	Attempts    int
	MaxAttempts int
}

// Queue is the Postgres job queue. Time comes from its clock so tests can move it.
type Queue struct {
	pool *pgxpool.Pool
	now  func() time.Time
}

func NewQueue(pool *pgxpool.Pool) *Queue {
	return &Queue{pool: pool, now: func() time.Time { return time.Now().UTC() }}
}

func (q *Queue) WithClock(now func() time.Time) *Queue {
	q.now = now
	return q
}

// A finished job may run again for the same key after reviveDoneAfter. A dead one waits longer, so a
// permanently failing connection is not retried (with a fresh attempt budget) on every manual sync.
const (
	reviveDoneAfter = time.Minute
	reviveDeadAfter = 15 * time.Minute
)

// Enqueue adds a job on the caller's transaction. runs reports whether a job will run because of this call:
// true for a new job, or for an existing job with the same key that is done (idle for a minute) or dead (idle for
// 15 minutes) (it is requeued with a fresh attempt budget, so a manual sync or a new webhook for the same window
// is not silently ignored). A queued or running job, or one finished moments ago, is left alone and
// returned with runs == false, so replay storms add no work.
func (q *Queue) Enqueue(ctx context.Context, tx pgx.Tx, typ string, payload []byte, key string, maxAttempts int) (id uuid.UUID, runs bool, err error) {
	err = tx.QueryRow(ctx, `
		INSERT INTO jobs (type, payload, max_attempts, idempotency_key, run_at, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $5, $5)
		ON CONFLICT (idempotency_key) DO NOTHING
		RETURNING id`, typ, payload, maxAttempts, key, q.now()).Scan(&id)
	if err == nil {
		return id, true, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, false, err
	}
	now := q.now()
	err = tx.QueryRow(ctx, `
		UPDATE jobs SET status = 'queued', attempts = 0, run_at = $2, last_error = NULL, completed_at = NULL, updated_at = $2
		WHERE idempotency_key = $1
		  AND ((status = 'done' AND updated_at <= $3) OR (status = 'dead' AND updated_at <= $4))
		RETURNING id`, key, now, now.Add(-reviveDoneAfter), now.Add(-reviveDeadAfter)).Scan(&id)
	if err == nil {
		return id, true, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, false, err
	}
	if err := tx.QueryRow(ctx, `SELECT id FROM jobs WHERE idempotency_key = $1`, key).Scan(&id); err != nil {
		return uuid.Nil, false, err
	}
	return id, false, nil
}

// Claim takes the oldest runnable job for workerID, or returns nil, nil when none is due. The attempt
// is counted here, so a worker that crashes is already counted when the reaper finds its job.
func (q *Queue) Claim(ctx context.Context, workerID string, lease time.Duration) (*Job, error) {
	now := q.now()
	var job Job
	err := q.pool.QueryRow(ctx, `
		UPDATE jobs SET status = 'running', locked_by = $1, locked_at = $2, lease_expires_at = $3,
		       attempts = attempts + 1, updated_at = $2
		WHERE id = (
			SELECT id FROM jobs WHERE status = 'queued' AND run_at <= $2
			ORDER BY run_at, created_at LIMIT 1 FOR UPDATE SKIP LOCKED)
		RETURNING id, type, payload, attempts, max_attempts`,
		workerID, now, now.Add(lease)).Scan(&job.ID, &job.Type, &job.Payload, &job.Attempts, &job.MaxAttempts)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &job, nil
}

func (q *Queue) Heartbeat(ctx context.Context, id uuid.UUID, workerID string, lease time.Duration) error {
	now := q.now()
	tag, err := q.pool.Exec(ctx, `
		UPDATE jobs SET lease_expires_at = $3, updated_at = $4
		WHERE id = $1 AND locked_by = $2 AND status = 'running'`, id, workerID, now.Add(lease), now)
	return leaseResult(tag.RowsAffected(), err)
}

func (q *Queue) Complete(ctx context.Context, id uuid.UUID, workerID string) error {
	now := q.now()
	tag, err := q.pool.Exec(ctx, `
		UPDATE jobs SET status = 'done', completed_at = $3, updated_at = $3,
		       locked_by = NULL, locked_at = NULL, lease_expires_at = NULL
		WHERE id = $1 AND locked_by = $2 AND status = 'running'`, id, workerID, now)
	return leaseResult(tag.RowsAffected(), err)
}

// Fail records cause and either requeues the job to run after retryAfter (retryable, attempts left)
// or marks it dead. A worker that no longer holds the lease gets ErrLeaseLost and changes nothing.
func (q *Queue) Fail(ctx context.Context, id uuid.UUID, workerID string, cause error, retryable bool, retryAfter time.Duration) error {
	now := q.now()
	tag, err := q.pool.Exec(ctx, `
		UPDATE jobs SET
		    status = CASE WHEN $3 AND attempts < max_attempts THEN 'queued' ELSE 'dead' END,
		    run_at = CASE WHEN $3 AND attempts < max_attempts THEN $4::timestamptz ELSE run_at END,
		    completed_at = CASE WHEN $3 AND attempts < max_attempts THEN NULL ELSE $5::timestamptz END,
		    last_error = $6, updated_at = $5,
		    locked_by = NULL, locked_at = NULL, lease_expires_at = NULL
		WHERE id = $1 AND locked_by = $2 AND status = 'running'`,
		id, workerID, retryable, now.Add(retryAfter), now, truncate(cause.Error(), maxLastError))
	return leaseResult(tag.RowsAffected(), err)
}

// Reap returns running jobs whose lease has expired to the queue, or to dead once attempts run out.
func (q *Queue) Reap(ctx context.Context) (requeued, dead int, err error) {
	now := q.now()
	rows, err := q.pool.Query(ctx, `
		WITH expired AS (
			SELECT id FROM jobs WHERE status = 'running' AND lease_expires_at < $1 FOR UPDATE SKIP LOCKED)
		UPDATE jobs j SET
		    status = CASE WHEN j.attempts < j.max_attempts THEN 'queued' ELSE 'dead' END,
		    run_at = CASE WHEN j.attempts < j.max_attempts THEN $1::timestamptz ELSE j.run_at END,
		    completed_at = CASE WHEN j.attempts < j.max_attempts THEN NULL ELSE $1::timestamptz END,
		    last_error = 'lease expired', updated_at = $1,
		    locked_by = NULL, locked_at = NULL, lease_expires_at = NULL
		FROM expired WHERE j.id = expired.id
		RETURNING j.status`, now)
	if err != nil {
		return 0, 0, err
	}
	defer rows.Close()
	for rows.Next() {
		var status string
		if err := rows.Scan(&status); err != nil {
			return 0, 0, err
		}
		if status == "dead" {
			dead++
		} else {
			requeued++
		}
	}
	return requeued, dead, rows.Err()
}

func leaseResult(affected int64, err error) error {
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrLeaseLost
	}
	return nil
}

// truncate cuts s to at most limit bytes without splitting a rune.
func truncate(s string, limit int) string {
	if len(s) <= limit {
		return s
	}
	cut := limit
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut]
}
