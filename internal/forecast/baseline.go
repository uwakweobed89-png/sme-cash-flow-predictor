// internal/forecast/baseline.go
package forecast

import (
	"encoding/binary"
	"encoding/hex"
	"math/rand/v2"
	"slices"
)

const (
	windowDays = 56 // the last eight weeks set the weekday pattern and the residuals
	simPaths   = 1000
	lowerPct   = 10 // an 80 percent band
	upperPct   = 90
)

// Baseline predicts each day as the median net flow of that weekday over the last eight weeks. The band
// comes from resampling the in-window residuals (actual minus weekday median) over simPaths simulated
// paths, so the band on the running total widens with the horizon. It is a plain statistical baseline,
// not a model of the business: known one-off items (payroll, rent) are not applied explicitly yet.
type Baseline struct{}

func (Baseline) Name() string { return "baseline-weekday-median-v1" }

func (Baseline) Forecast(history []DailyFlow, horizon int) (Result, error) {
	if err := validate(history, horizon); err != nil {
		return Result{}, err
	}
	if len(history) < MinHistoryDays {
		return Result{}, ErrInsufficientHistory
	}
	window := history[len(history)-windowDays:]
	last := window[len(window)-1].Date

	var byWeekday [7][]int64
	for _, d := range window {
		w := d.Date.Weekday()
		byWeekday[w] = append(byWeekday[w], d.NetKobo)
	}
	var typical [7]int64
	for w := range typical {
		typical[w] = median(byWeekday[w])
	}
	residuals := make([]int64, len(window))
	for i, d := range window {
		residuals[i] = d.NetKobo - typical[d.Date.Weekday()]
	}

	rng := rand.New(rand.NewPCG(seedFrom(history), 0))
	cums := make([][]int64, horizon)
	for h := range cums {
		cums[h] = make([]int64, simPaths)
	}
	for p := 0; p < simPaths; p++ {
		var cum int64
		for h := 0; h < horizon; h++ {
			cum += typical[day(last, h+1).Weekday()] + residuals[rng.IntN(len(residuals))]
			cums[h][p] = cum
		}
	}

	points := make([]Point, horizon)
	var expected int64
	for h := 0; h < horizon; h++ {
		date := day(last, h+1)
		net := typical[date.Weekday()]
		expected += net
		slices.Sort(cums[h])
		points[h] = Point{
			Date:      date,
			NetKobo:   net,
			CumLower:  percentile(cums[h], lowerPct),
			CumMedian: percentile(cums[h], 50),
			CumUpper:  percentile(cums[h], upperPct),
		}
	}
	return Result{Model: Baseline{}.Name(), HasBand: true, Points: points}, nil
}

// median of a non-empty slice; the mean of the two middle values (rounded toward zero) for even lengths.
func median(values []int64) int64 {
	s := slices.Clone(values)
	slices.Sort(s)
	if len(s)%2 == 1 {
		return s[len(s)/2]
	}
	return (s[len(s)/2-1] + s[len(s)/2]) / 2
}

// percentile of an already sorted slice using the nearest-rank index.
func percentile(sorted []int64, pct int) int64 {
	idx := (len(sorted)*pct + 99) / 100 // ceil(n*pct/100)
	idx = min(max(idx, 1), len(sorted))
	return sorted[idx-1]
}

// seedFrom makes the simulation deterministic for a given history: same input, same output.
func seedFrom(history []DailyFlow) uint64 {
	sum, _ := hex.DecodeString(Hash(history))
	return binary.BigEndian.Uint64(sum[:8])
}
