// internal/forecast/benchmarks.go
package forecast

// trailingMeanDays is how much recent history the trailing-mean benchmark averages.
const trailingMeanDays = 28

// Zero predicts no net flow on any day. A model that cannot beat it is adding nothing.
type Zero struct{}

func (Zero) Name() string { return "benchmark-zero-v1" }

func (Zero) Forecast(history []DailyFlow, horizon int) (Result, error) {
	if err := validate(history, horizon); err != nil {
		return Result{}, err
	}
	if len(history) == 0 {
		return Result{}, ErrInsufficientHistory
	}
	return flatResult(Zero{}.Name(), history, horizon, 0), nil
}

// TrailingMean predicts every day as the mean daily net flow of the last four weeks.
type TrailingMean struct{}

func (TrailingMean) Name() string { return "benchmark-trailing-mean-v1" }

func (TrailingMean) Forecast(history []DailyFlow, horizon int) (Result, error) {
	if err := validate(history, horizon); err != nil {
		return Result{}, err
	}
	if len(history) < trailingMeanDays {
		return Result{}, ErrInsufficientHistory
	}
	var sum int64
	for _, d := range history[len(history)-trailingMeanDays:] {
		sum += d.NetKobo
	}
	return flatResult(TrailingMean{}.Name(), history, horizon, sum/trailingMeanDays), nil
}

func flatResult(model string, history []DailyFlow, horizon int, perDay int64) Result {
	last := history[len(history)-1].Date
	points := make([]Point, horizon)
	var cum int64
	for h := 1; h <= horizon; h++ {
		cum += perDay
		points[h-1] = Point{Date: day(last, h), NetKobo: perDay, CumLower: cum, CumMedian: cum, CumUpper: cum}
	}
	return Result{Model: model, HasBand: false, Points: points}
}
