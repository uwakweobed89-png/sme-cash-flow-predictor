// internal/jobs/worker.go
package jobs

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"time"

	"github.com/google/uuid"
)

const (
	defaultPoll      = 2 * time.Second
	defaultLease     = 30 * time.Second
	defaultReapEvery = 15 * time.Second
	defaultGrace     = 10 * time.Second
	recordTimeout    = 5 * time.Second
)

// Handler runs one claimed job. Returning nil completes it; an error retries it with backoff unless
// it was wrapped with Permanent.
type Handler func(ctx context.Context, job Job) error

type permanentError struct{ err error }

func (e *permanentError) Error() string { return e.err.Error() }
func (e *permanentError) Unwrap() error { return e.err }

// Permanent marks err as not worth retrying: the job goes straight to dead.
func Permanent(err error) error { return &permanentError{err: err} }

type opaqueError struct {
	public string
	err    error
}

func (e *opaqueError) Error() string { return e.public }
func (e *opaqueError) Unwrap() error { return e.err }

// Opaque returns an error whose text is public. The worker stores only that text in last_error and logs
// the wrapped cause, so driver errors and panics that echo row data never reach the jobs table.
func Opaque(err error, public string) error { return &opaqueError{public: public, err: err} }

// IsPermanent reports whether err, or an error it wraps, was marked with Permanent.
func IsPermanent(err error) bool {
	var perm *permanentError
	return errors.As(err, &perm)
}

// Spec describes one job type. MaxAttempts is read by whoever enqueues the type.
type Spec struct {
	Handler     Handler
	Timeout     time.Duration
	MaxAttempts int
	BackoffBase time.Duration
	BackoffMax  time.Duration
}

type Worker struct {
	q      *Queue
	specs  map[string]Spec
	logger *slog.Logger
	id     string

	poll, lease, reapEvery, grace time.Duration
}

func NewWorker(q *Queue, specs map[string]Spec, logger *slog.Logger) *Worker {
	return &Worker{
		q: q, specs: specs, logger: logger, id: "worker-" + uuid.NewString(),
		poll: defaultPoll, lease: defaultLease, reapEvery: defaultReapEvery, grace: defaultGrace,
	}
}

func (w *Worker) WithID(id string) *Worker { w.id = id; return w }

// WithTiming overrides the poll interval, lease, reap interval and the shutdown grace period.
func (w *Worker) WithTiming(poll, lease, reapEvery, grace time.Duration) *Worker {
	w.poll, w.lease, w.reapEvery, w.grace = poll, lease, reapEvery, grace
	return w
}

// Run claims and runs jobs until ctx is done. On shutdown an in-flight job gets the grace period to
// finish; after that it is abandoned and its lease expiry lets the reaper requeue it.
func (w *Worker) Run(ctx context.Context) error {
	var lastReap time.Time
	for ctx.Err() == nil {
		if time.Since(lastReap) >= w.reapEvery {
			lastReap = time.Now()
			if requeued, dead, err := w.q.Reap(ctx); err != nil {
				w.logger.Error("reap failed", "error", err)
			} else if requeued+dead > 0 {
				w.logger.Warn("reaped expired leases", "requeued", requeued, "dead", dead)
			}
		}
		job, err := w.q.Claim(ctx, w.id, w.lease)
		if err != nil {
			if ctx.Err() == nil {
				w.logger.Error("claim failed", "error", err)
			}
			job = nil
		}
		if job == nil {
			select {
			case <-ctx.Done():
			case <-time.After(w.poll):
			}
			continue
		}
		w.process(ctx, *job)
	}
	return nil
}

func (w *Worker) process(ctx context.Context, job Job) {
	spec, ok := w.specs[job.Type]
	if !ok {
		w.record(ctx, job, errors.New("unknown job type"), false, 0)
		return
	}

	// The handler runs on a context detached from shutdown so it can finish within the grace period.
	hctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), spec.Timeout)
	defer cancel()

	lost := make(chan struct{})
	stopBeat := make(chan struct{})
	go w.heartbeat(job.ID, lost, stopBeat, cancel)
	defer close(stopBeat)

	done := make(chan error, 1)
	go func() {
		defer func() {
			if r := recover(); r != nil {
				done <- Opaque(fmt.Errorf("panic: %v", r), "handler panicked")
			}
		}()
		done <- spec.Handler(hctx, job)
	}()

	var err error
	select {
	case err = <-done:
	case <-hctx.Done():
		err = hctx.Err()
	case <-ctx.Done():
		select {
		case err = <-done:
		case <-hctx.Done():
			err = hctx.Err()
		case <-time.After(w.grace):
			w.logger.Warn("abandoning job at shutdown", "job_id", job.ID)
			return
		}
	}

	select {
	case <-lost:
		w.logger.Warn("lease lost, not recording a result", "job_id", job.ID)
		return
	default:
	}
	if err == nil {
		rctx, rcancel := recordCtx(ctx)
		defer rcancel()
		if cerr := w.q.Complete(rctx, job.ID, w.id); cerr != nil {
			w.logger.Warn("complete failed", "job_id", job.ID, "error", cerr)
		}
		return
	}
	retryable := !IsPermanent(err)
	w.record(ctx, job, err, retryable, Backoff(job.Attempts, spec.BackoffBase, spec.BackoffMax, rand.Float64))
}

// heartbeat extends the lease until stop closes. If the lease is gone it closes lost and cancels the handler.
func (w *Worker) heartbeat(id uuid.UUID, lost chan<- struct{}, stop <-chan struct{}, cancelHandler context.CancelFunc) {
	ticker := time.NewTicker(w.lease / 3)
	defer ticker.Stop()
	for {
		select {
		case <-stop:
			return
		case <-ticker.C:
			ctx, cancel := context.WithTimeout(context.Background(), recordTimeout)
			err := w.q.Heartbeat(ctx, id, w.id, w.lease)
			cancel()
			if errors.Is(err, ErrLeaseLost) {
				close(lost)
				cancelHandler()
				return
			}
			if err != nil {
				w.logger.Warn("heartbeat failed", "job_id", id, "error", err)
			}
		}
	}
}

func (w *Worker) record(ctx context.Context, job Job, cause error, retryable bool, retryAfter time.Duration) {
	rctx, rcancel := recordCtx(ctx)
	defer rcancel()
	if err := w.q.Fail(rctx, job.ID, w.id, cause, retryable, retryAfter); err != nil {
		w.logger.Warn("fail not recorded", "job_id", job.ID, "error", err)
		return
	}
	attrs := []any{"job_id", job.ID, "type", job.Type, "attempt", job.Attempts, "retryable", retryable}
	var opaque *opaqueError
	if errors.As(cause, &opaque) {
		attrs = append(attrs, "detail", opaque.err.Error())
	}
	w.logger.Warn("job failed", attrs...)
}

// recordCtx lets the result be written even while the worker is shutting down.
func recordCtx(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(ctx), recordTimeout)
}
