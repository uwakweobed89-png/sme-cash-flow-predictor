// internal/charts/accuracy.go
package charts

import (
	"context"
	"fmt"
	"math"

	"github.com/google/uuid"

	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/forecast"
)

const (
	// accuracyExtraDays is how much history beyond the forecaster minimum a backtest needs: the backtest
	// scores 30 days ahead, so fewer days leave no origin to score.
	accuracyExtraDays = 30
	// basisPoints is 100 percent as integer basis points.
	basisPoints = 10000

	// AccuracyNote is shown with the scores. It says where they come from and that they promise nothing.
	AccuracyNote = "These scores come from this business's own past data. They are experimental and are not a promise about what will happen next."
)

// HorizonAccuracy is one model's error at one horizon. CoverageBPS is the share of actual running totals that
// fell inside the band, in basis points (0 to 10000); it is 0 for a model without a band.
type HorizonAccuracy struct {
	Horizon     int   `json:"horizon"`
	CumMAEKobo  int64 `json:"cum_mae_kobo"`
	CoverageBPS int   `json:"coverage_bps"`
}

// ModelAccuracy is one model's backtest result with every figure rounded to whole kobo.
type ModelAccuracy struct {
	Model             string            `json:"model"`
	HasBand           bool              `json:"has_band"`
	OverallCumMAEKobo int64             `json:"overall_cum_mae_kobo"`
	Horizons          []HorizonAccuracy `json:"horizons"`
}

// Accuracy shows how the baseline and the trivial benchmarks would have done on this business's own past
// data. Experimental is always true. BaselineBeatsZero is decided here so the app never compares scores.
type Accuracy struct {
	State             State           `json:"state"`
	Currency          string          `json:"currency"`
	Experimental      bool            `json:"experimental"`
	Origins           int             `json:"origins"`
	Models            []ModelAccuracy `json:"models"`
	BaselineBeatsZero bool            `json:"baseline_beats_zero"`
	Note              string          `json:"note"`
}

// accuracyModels is the comparison set, baseline first.
func accuracyModels() []forecast.Forecaster {
	return []forecast.Forecaster{forecast.Baseline{}, forecast.Naive{}, forecast.Zero{}, forecast.TrailingMean{}}
}

// Accuracy backtests the forecasters on the business's own history. Too little history is a 200 with the
// insufficient_history state, not an error.
func (s *Service) Accuracy(ctx context.Context, businessID uuid.UUID) (Accuracy, error) {
	history, _, _, err := s.forecasts.History(ctx, businessID)
	if err != nil {
		return Accuracy{}, fmt.Errorf("accuracy history: %w", err)
	}
	return scoreAccuracy(history, accuracyModels())
}

func scoreAccuracy(history []forecast.DailyFlow, models []forecast.Forecaster) (Accuracy, error) {
	out := Accuracy{Currency: currency, Experimental: true, Models: []ModelAccuracy{}, Note: AccuracyNote}
	switch {
	case len(history) == 0:
		out.State = StateEmpty
		return out, nil
	case len(history) < forecast.MinHistoryDays+accuracyExtraDays:
		out.State = StateInsufficientHistory
		return out, nil
	}
	result, err := forecast.Backtest("business", history, models)
	if err != nil {
		return Accuracy{}, fmt.Errorf("backtest: %w", err)
	}
	out.State, out.Origins = StateOK, result.Origins
	for _, score := range result.Models {
		model := ModelAccuracy{
			Model: score.Model, HasBand: score.HasBand, OverallCumMAEKobo: roundKobo(score.OverallCumMAE),
			Horizons: make([]HorizonAccuracy, 0, len(score.Horizons)),
		}
		for _, h := range score.Horizons {
			model.Horizons = append(model.Horizons, HorizonAccuracy{
				Horizon: h.Horizon, CumMAEKobo: roundKobo(h.CumMAE), CoverageBPS: int(math.Round(h.Coverage * basisPoints)),
			})
		}
		out.Models = append(out.Models, model)
	}
	out.BaselineBeatsZero = baselineBeatsZero(result.Models)
	return out, nil
}

// baselineBeatsZero is true only when both models are present and the baseline's overall running-total error
// is strictly lower than the zero benchmark's.
func baselineBeatsZero(models []forecast.ModelScore) bool {
	var baseline, zero *forecast.ModelScore
	for i := range models {
		switch models[i].Model {
		case forecast.Baseline{}.Name():
			baseline = &models[i]
		case forecast.Zero{}.Name():
			zero = &models[i]
		}
	}
	return baseline != nil && zero != nil && baseline.OverallCumMAE < zero.OverallCumMAE
}

// roundKobo converts a float error to whole kobo, rounding half away from zero. A value beyond the int64 range
// (or NaN) is clamped so the conversion never overflows; real errors are far below it.
func roundKobo(value float64) int64 {
	switch {
	case math.IsNaN(value):
		return 0
	case value >= math.MaxInt64:
		return math.MaxInt64
	case value <= math.MinInt64:
		return math.MinInt64
	}
	return int64(math.Round(value))
}
