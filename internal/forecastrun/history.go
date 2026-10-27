// internal/forecastrun/history.go
package forecastrun

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/db"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/forecast"
)

// History returns the history a run made now would feed the forecaster, the balance on asOf and asOf itself
// (yesterday UTC, the same definition Run uses). It is read only and does no role check: the caller's route
// middleware has already authorized the business, as the ledger reads do.
func (s *Service) History(ctx context.Context, businessID uuid.UUID) (history []forecast.DailyFlow, balanceKobo int64, asOf time.Time, err error) {
	asOf = s.now().UTC().Truncate(24*time.Hour).AddDate(0, 0, -1)
	err = db.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		var loadErr error
		history, balanceKobo, loadErr = loadHistory(ctx, tx, businessID, asOf)
		return loadErr
	})
	if err != nil {
		return nil, 0, time.Time{}, err
	}
	return history, balanceKobo, asOf, nil
}
