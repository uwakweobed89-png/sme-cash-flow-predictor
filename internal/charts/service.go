// internal/charts/service.go
package charts

import (
	"errors"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/forecastrun"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/money"
)

// State says why a series is or is not drawn. Every chart response carries one, so the app can show a
// purposeful empty screen instead of guessing from an empty array.
type State string

const (
	StateOK                  State = "ok"
	StateEmpty               State = "empty"
	StateNoForecast          State = "no_forecast"
	StateInsufficientHistory State = "insufficient_history"
)

// ErrInvalid means a parameter is outside its allowed range. The handlers also check, so this is the
// service's own guard for callers other than HTTP.
var ErrInvalid = errors.New("invalid chart parameter")

// Service reads pre-shaped chart series. It is read only: it writes nothing and audits nothing, and the
// route middleware has already authorized the caller. Every query is scoped by business_id and uses only
// live (not soft-deleted) accounts.
type Service struct {
	pool      *pgxpool.Pool
	forecasts *forecastrun.Service
	now       func() time.Time
}

func NewService(pool *pgxpool.Pool, forecasts *forecastrun.Service) *Service {
	return &Service{pool: pool, forecasts: forecasts, now: func() time.Time { return time.Now().UTC() }}
}

// WithClock returns a copy of the service that reads time from now, for tests.
func (s *Service) WithClock(now func() time.Time) *Service {
	copied := *s
	copied.now = now
	return &copied
}

// asOf is the last day every series covers: yesterday UTC, the day a forecast run made now would use.
func (s *Service) asOf() time.Time {
	return s.now().UTC().Truncate(24*time.Hour).AddDate(0, 0, -1)
}

// currency is the only currency in the ledger today.
const currency = money.CurrencyNGN
