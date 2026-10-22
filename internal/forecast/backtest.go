// internal/forecast/backtest.go
package forecast

import "math"

const (
	backtestHorizon = 30
	originStep      = 7 // a new forecast origin every week
)

// HorizonScore aggregates one forecaster's errors at one horizon (days ahead) over every origin.
type HorizonScore struct {
	Horizon  int
	MAEKobo  float64 // mean absolute error of that day's net flow
	WAPE     float64 // sum of absolute errors over sum of absolute actuals, for the day's net flow
	CumMAE   float64 // mean absolute error of the running total
	Coverage float64 // share of actual running totals inside the band; 0 when the model has no band
}

// ModelScore is one forecaster's backtest result.
type ModelScore struct {
	Model       string
	HasBand     bool
	Horizons    []HorizonScore // index 0 is horizon 1
	OverallMAE  float64
	OverallWAPE float64
}

// BacktestResult compares forecasters over the same origins.
type BacktestResult struct {
	Profile string
	Origins int
	Models  []ModelScore
}

// Backtest runs a rolling-origin evaluation: at each origin it forecasts 30 days from the data before the
// origin only, then scores against what happened. Origins start once MinHistoryDays exist and move one
// week at a time until 30 days of actuals remain.
func Backtest(profile string, series []DailyFlow, models []Forecaster) (BacktestResult, error) {
	type acc struct {
		absErr, absActual, cumAbsErr [backtestHorizon]float64
		inside, count                [backtestHorizon]int
		overallErr, overallActual    float64
		overallN                     int
	}
	accs := make([]acc, len(models))
	origins := 0
	for origin := MinHistoryDays; origin+backtestHorizon <= len(series); origin += originStep {
		origins++
		history := series[:origin]
		var actualCum int64
		actualCums := make([]int64, backtestHorizon)
		for h := 0; h < backtestHorizon; h++ {
			actualCum += series[origin+h].NetKobo
			actualCums[h] = actualCum
		}
		for m, model := range models {
			res, err := model.Forecast(history, backtestHorizon)
			if err != nil {
				return BacktestResult{}, err
			}
			a := &accs[m]
			for h, pt := range res.Points {
				actual := series[origin+h].NetKobo
				e := math.Abs(float64(pt.NetKobo - actual))
				a.absErr[h] += e
				a.absActual[h] += math.Abs(float64(actual))
				a.cumAbsErr[h] += math.Abs(float64(pt.CumMedian - actualCums[h]))
				a.count[h]++
				if res.HasBand && actualCums[h] >= pt.CumLower && actualCums[h] <= pt.CumUpper {
					a.inside[h]++
				}
				a.overallErr += e
				a.overallActual += math.Abs(float64(actual))
				a.overallN++
			}
		}
	}

	out := BacktestResult{Profile: profile, Origins: origins}
	for m, model := range models {
		a := accs[m]
		hasBand := false
		if origins > 0 {
			res, _ := model.Forecast(series[:MinHistoryDays], 1)
			hasBand = res.HasBand
		}
		score := ModelScore{Model: model.Name(), HasBand: hasBand}
		for h := 0; h < backtestHorizon; h++ {
			hs := HorizonScore{Horizon: h + 1}
			if a.count[h] > 0 {
				n := float64(a.count[h])
				hs.MAEKobo = a.absErr[h] / n
				hs.CumMAE = a.cumAbsErr[h] / n
				if a.absActual[h] > 0 {
					hs.WAPE = a.absErr[h] / a.absActual[h]
				}
				if hasBand {
					hs.Coverage = float64(a.inside[h]) / n
				}
			}
			score.Horizons = append(score.Horizons, hs)
		}
		if a.overallN > 0 {
			score.OverallMAE = a.overallErr / float64(a.overallN)
		}
		if a.overallActual > 0 {
			score.OverallWAPE = a.overallErr / a.overallActual
		}
		out.Models = append(out.Models, score)
	}
	return out, nil
}
