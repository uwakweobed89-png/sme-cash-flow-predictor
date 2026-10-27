// internal/forecastrun/job.go
package forecastrun

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log/slog"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/authz"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/jobs"
)

const (
	// JobType is the run_forecast job type.
	JobType = "run_forecast"

	jobRequestPrefix = "job:"
	jobDayLayout     = "2006-01-02"
)

// JobSpec is the worker configuration for run_forecast: 10 minute timeout, 3 attempts, backoff 30
// seconds to 10 minutes. The caller sets Handler.
var JobSpec = jobs.Spec{
	Timeout: 10 * time.Minute, MaxAttempts: 3,
	BackoffBase: 30 * time.Second, BackoffMax: 10 * time.Minute,
}

// JobPayload is the run_forecast job payload. RequestedBy is the user the run is attributed to; the
// service re-checks that user's role when the job runs, so a demoted or removed user cannot run forecasts.
type JobPayload struct {
	BusinessID  uuid.UUID `json:"business_id"`
	RequestedBy uuid.UUID `json:"requested_by"`
	HorizonDays int       `json:"horizon_days"`
}

// EnqueueRun adds a run_forecast job in tx. The key is stable for one business, UTC day and horizon, so
// repeated syncs on the same day queue one run.
func EnqueueRun(ctx context.Context, q *jobs.Queue, tx pgx.Tx, p JobPayload, day time.Time) error {
	payload, err := json.Marshal(p)
	if err != nil {
		return err
	}
	sum := sha256.Sum256([]byte(JobType + ":" + p.BusinessID.String() + ":" + day.UTC().Format(jobDayLayout) + ":" + strconv.Itoa(p.HorizonDays)))
	_, _, err = q.Enqueue(ctx, tx, JobType, payload, hex.EncodeToString(sum[:]), JobSpec.MaxAttempts)
	return err
}

// NewJobHandler returns the run_forecast handler. It runs the forecast as the requesting user through the
// normal service path, so the role check is the same as for an HTTP request and there is no bypass.
// Outcomes that retrying cannot change (too little history, run limits) complete the job.
func (s *Service) NewJobHandler() jobs.Handler {
	return func(ctx context.Context, job jobs.Job) error {
		var p JobPayload
		dec := json.NewDecoder(bytes.NewReader(job.Payload))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&p); err != nil {
			return jobs.Permanent(errors.New("malformed job payload"))
		}
		_, err := s.Run(ctx, Caller{UserID: p.RequestedBy, RequestID: jobRequestPrefix + job.ID.String()}, p.BusinessID, p.HorizonDays)
		switch {
		case err == nil:
			return nil
		case errors.Is(err, ErrInsufficientHistory):
			slog.Info("run_forecast skipped", "class", "insufficient_history", "business_id", p.BusinessID)
			return nil
		case errors.Is(err, ErrRunLimitToday):
			slog.Info("run_forecast skipped", "class", "run_limit_today", "business_id", p.BusinessID)
			return nil
		case errors.Is(err, ErrTooManyRuns):
			slog.Info("run_forecast skipped", "class", "too_many_runs", "business_id", p.BusinessID)
			return nil
		case errors.Is(err, ErrNotFound), errors.Is(err, ErrForbidden), errors.Is(err, authz.ErrNoMembership):
			return jobs.Permanent(errors.New("requesting user no longer allowed"))
		case errors.Is(err, ErrBadHorizon):
			return jobs.Permanent(errors.New("invalid forecast horizon"))
		default:
			return jobs.Opaque(err, "forecast run failed")
		}
	}
}
