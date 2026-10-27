// internal/forecastrun/hook.go
package forecastrun

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// OnCreate runs inside the transaction that stores a new run, after its points are inserted and before the
// audit row is written. An error aborts the transaction, so the run is not stored. It is a plain func so
// packages that react to runs (alerts, jobs) can be wired in without forecastrun importing them.
type OnCreate func(ctx context.Context, tx pgx.Tx, businessID, runID uuid.UUID, horizonDays int) error

// WithOnCreate sets the hook called once for every newly stored run. Re-running unchanged data returns the
// existing run and does not call it.
func (s *Service) WithOnCreate(fn func(ctx context.Context, tx pgx.Tx, businessID, runID uuid.UUID, horizonDays int) error) *Service {
	copied := *s
	copied.onCreate = fn
	return &copied
}
