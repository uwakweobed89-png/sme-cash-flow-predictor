// internal/forecast/naive.go
package forecast

// Naive predicts each day as the same weekday of the last observed week. It is the bar the baseline
// has to beat, and it has no uncertainty band.
type Naive struct{}

func (Naive) Name() string { return "naive-same-weekday-v1" }

func (Naive) Forecast(history []DailyFlow, horizon int) (Result, error) {
	if err := validate(history, horizon); err != nil {
		return Result{}, err
	}
	if len(history) < 7 {
		return Result{}, ErrInsufficientHistory
	}
	n := len(history)
	last := history[n-1].Date
	points := make([]Point, horizon)
	var cum int64
	for h := 1; h <= horizon; h++ {
		net := history[n-7+(h-1)%7].NetKobo
		cum += net
		points[h-1] = Point{Date: day(last, h), NetKobo: net, CumLower: cum, CumMedian: cum, CumUpper: cum}
	}
	return Result{Model: Naive{}.Name(), HasBand: false, Points: points}, nil
}
