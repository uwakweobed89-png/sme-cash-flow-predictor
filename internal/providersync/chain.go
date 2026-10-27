// internal/providersync/chain.go
package providersync

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/connections"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/db"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/forecastrun"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/jobs"
)

// chainHorizonDays is the horizon queued after a sync: the 30 day run is the one owners see and alert on.
const chainHorizonDays = 30

// EnqueueForecastAfter wraps the sync handler. When next succeeds it queues a 30 day run_forecast for the
// connection's business, attributed to the user who created the connection (the forecast service re-checks
// that user's role when the job runs). A failure to enqueue is returned, so the sync job retries; the
// sync is idempotent, so the retry costs little and the forecast is never silently skipped.
func EnqueueForecastAfter(next jobs.Handler, pool *pgxpool.Pool, q *jobs.Queue) jobs.Handler {
	return enqueueForecastAfter(next, pool, q, func() time.Time { return time.Now().UTC() })
}

func enqueueForecastAfter(next jobs.Handler, pool *pgxpool.Pool, q *jobs.Queue, now func() time.Time) jobs.Handler {
	return func(ctx context.Context, job jobs.Job) error {
		var payload connections.SyncPayload
		dec := json.NewDecoder(bytes.NewReader(job.Payload))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&payload); err != nil {
			return jobs.Permanent(errors.New("malformed job payload"))
		}
		if err := next(ctx, job); err != nil {
			return err
		}
		var p forecastrun.JobPayload
		err := pool.QueryRow(ctx, `
			SELECT business_id, created_by FROM provider_connections
			WHERE id = $1 AND deleted_at IS NULL`, payload.ConnectionID).Scan(&p.BusinessID, &p.RequestedBy)
		if errors.Is(err, pgx.ErrNoRows) {
			// Removed while the sync ran: nothing to forecast for.
			return nil
		}
		if err != nil {
			return jobs.Opaque(err, "database error")
		}
		p.HorizonDays = chainHorizonDays
		err = db.WithTx(ctx, pool, func(tx pgx.Tx) error {
			return forecastrun.EnqueueRun(ctx, q, tx, p, now())
		})
		if err != nil {
			return jobs.Opaque(err, "could not queue forecast")
		}
		return nil
	}
}
