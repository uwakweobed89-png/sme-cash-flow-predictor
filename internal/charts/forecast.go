// internal/charts/forecast.go
package charts

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/alerts"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/forecastrun"
)

const (
	DefaultForecastHorizon = 30
	// actualDays is how much realized balance history the forecast chart draws before the forecast.
	actualDays = 30
)

// ForecastPoint is one forecast day with its band. A point is never returned without all three values.
type ForecastPoint struct {
	Day        time.Time `json:"day"`
	LowerKobo  int64     `json:"lower_kobo"`
	MedianKobo int64     `json:"median_kobo"`
	UpperKobo  int64     `json:"upper_kobo"`
}

// ForecastChart pairs the realized balance with the latest stored forecast run. Experimental is always true
// until a model beats the benchmarks on real data. FirstBreachDay comes from alerts.FindBreach so the chart
// and the alert rule can never disagree.
type ForecastChart struct {
	State          State           `json:"state"`
	Currency       string          `json:"currency"`
	Experimental   bool            `json:"experimental"`
	AsOf           time.Time       `json:"as_of"`
	HorizonDays    int             `json:"horizon_days"`
	StaleDays      int             `json:"stale_days"`
	ReserveKobo    int64           `json:"reserve_kobo"`
	FirstBreachDay *time.Time      `json:"first_breach_day"`
	Actual         []BalancePoint  `json:"actual"`
	Forecast       []ForecastPoint `json:"forecast"`
}

// Forecast returns the latest stored run for the horizon plus the last 30 days of realized balance ending on
// the run's as_of. With no run it returns the no_forecast state and empty arrays (never an error): the route
// middleware has already verified membership, so a missing run is the only reason Latest reports not found.
func (s *Service) Forecast(ctx context.Context, caller forecastrun.Caller, businessID uuid.UUID, horizon int) (ForecastChart, error) {
	if !slices.Contains(forecastrun.AllowedHorizons, horizon) {
		return ForecastChart{}, ErrInvalid
	}
	out := ForecastChart{
		State: StateNoForecast, Currency: currency, Experimental: true, HorizonDays: horizon,
		Actual: []BalancePoint{}, Forecast: []ForecastPoint{},
	}
	if err := s.pool.QueryRow(ctx, `SELECT operating_reserve_kobo FROM businesses WHERE id = $1 AND deleted_at IS NULL`, businessID).
		Scan(&out.ReserveKobo); err != nil {
		return ForecastChart{}, fmt.Errorf("reserve query: %w", err)
	}

	run, err := s.forecasts.Latest(ctx, caller, businessID, horizon)
	if errors.Is(err, forecastrun.ErrNotFound) {
		return out, nil
	}
	if err != nil {
		return ForecastChart{}, fmt.Errorf("latest forecast: %w", err)
	}

	asOf := run.AsOf.UTC()
	actual, err := s.balanceSeries(ctx, businessID, asOf, actualDays)
	if err != nil {
		return ForecastChart{}, err
	}
	out.State, out.AsOf, out.StaleDays, out.Actual = StateOK, asOf, run.StaleDays, actual
	for _, p := range run.Points {
		out.Forecast = append(out.Forecast, ForecastPoint{Day: p.Day, LowerKobo: p.BalanceLowerKobo, MedianKobo: p.BalanceMedianKobo, UpperKobo: p.BalanceUpperKobo})
	}
	if breach, found := alerts.FindBreach(run.Points, out.ReserveKobo); found {
		day := breach.Day
		out.FirstBreachDay = &day
	}
	return out, nil
}
