// internal/alerts/job.go
package alerts

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/jobs"
)

const (
	// JobType is the evaluate_danger_zone job type.
	JobType = "evaluate_danger_zone"

	jobRequestPrefix = "job:"
)

// JobSpec is the worker configuration for evaluate_danger_zone: 30 second timeout, 3 attempts, backoff
// 10 seconds to 5 minutes. The caller sets Handler.
var JobSpec = jobs.Spec{
	Timeout: 30 * time.Second, MaxAttempts: 3,
	BackoffBase: 10 * time.Second, BackoffMax: 5 * time.Minute,
}

// JobPayload is the evaluate_danger_zone job payload.
type JobPayload struct {
	RunID uuid.UUID `json:"run_id"`
}

// EnqueueEvaluate adds an evaluate_danger_zone job for runID in tx. The key is the run id, so a run is
// queued for evaluation once.
func EnqueueEvaluate(ctx context.Context, q *jobs.Queue, tx pgx.Tx, runID uuid.UUID) error {
	payload, err := json.Marshal(JobPayload{RunID: runID})
	if err != nil {
		return err
	}
	sum := sha256.Sum256([]byte(runID.String()))
	_, _, err = q.Enqueue(ctx, tx, JobType, payload, hex.EncodeToString(sum[:]), JobSpec.MaxAttempts)
	return err
}

// NewJobHandler returns the evaluate_danger_zone handler. A run that does not exist can never be
// evaluated, so it is permanent; any other failure retries.
func NewJobHandler(svc *Service) jobs.Handler {
	return func(ctx context.Context, job jobs.Job) error {
		var p JobPayload
		dec := json.NewDecoder(bytes.NewReader(job.Payload))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&p); err != nil || p.RunID == uuid.Nil {
			return jobs.Permanent(errors.New("malformed job payload"))
		}
		var one int
		err := svc.pool.QueryRow(ctx, `SELECT 1 FROM forecast_runs WHERE id = $1`, p.RunID).Scan(&one)
		if errors.Is(err, pgx.ErrNoRows) {
			return jobs.Permanent(errors.New("forecast run not found"))
		}
		if err != nil {
			return jobs.Opaque(err, "alert evaluation failed")
		}
		if err := svc.EvaluateRun(ctx, p.RunID, jobRequestPrefix+job.ID.String()); err != nil {
			return jobs.Opaque(err, "alert evaluation failed")
		}
		return nil
	}
}

// OnRunCreated returns the forecastrun hook that queues an evaluation inside the run's transaction, so a
// stored 30 day run and its evaluation job commit together or not at all. Other horizons raise no alerts
// and queue nothing.
func OnRunCreated(q *jobs.Queue) func(ctx context.Context, tx pgx.Tx, businessID, runID uuid.UUID, horizonDays int) error {
	return func(ctx context.Context, tx pgx.Tx, _ uuid.UUID, runID uuid.UUID, horizonDays int) error {
		if horizonDays != evaluatedHorizon {
			return nil
		}
		return EnqueueEvaluate(ctx, q, tx, runID)
	}
}
