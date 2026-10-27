// internal/charts/export_test.go
package charts

import "github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/forecast"

// ScoreAccuracy exposes the scoring step so tests can supply their own forecaster list.
func ScoreAccuracy(history []forecast.DailyFlow, models []forecast.Forecaster) (Accuracy, error) {
	return scoreAccuracy(history, models)
}
