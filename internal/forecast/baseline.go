// internal/forecast/baseline.go
package forecast

import (
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"math/rand/v2"
	"slices"
)

const (
	windowDays = 56 // the last eight weeks set the weekday pattern and the residuals
	simPaths   = 1000
	lowerPct   = 10 // an 80 percent band
	upperPct   = 90

	minActiveDays = 20 // days with a non-zero net flow needed in the window (owner has not set this; my default)
	maxIdleDays   = 14 // the newest active day may be at most this many days before the window ends
)

// baselineParams lists the settings that change a Baseline forecast. Add any new tunable here.
var baselineParams = fmt.Sprintf("window=%d;paths=%d;band=%d-%d;min_active=%d;max_idle=%d",
	windowDays, simPaths, lowerPct, upperPct, minActiveDays, maxIdleDays)

// Baseline centres on the median net flow of each weekday over the last eight weeks. The band comes from
// resampling that weekday's own residuals (actual minus weekday median) over simPaths simulated paths, so
// the band on the running total widens with the horizon. The reported daily net is the step of the median
// simulated path, which keeps net and band consistent. It is a plain statistical baseline,
// not a model of the business: known one-off items (payroll, rent) are not applied explicitly yet.
type Baseline struct{}

// Name carries a version. Bump it on ANY change to the output (algorithm, not just settings): stored runs
// are keyed on it, so an unchanged name would keep serving old snapshots. TestBaselineOutputIsPinned guards this.
func (Baseline) Name() string { return "baseline-weekday-median-v2" }

func (Baseline) Forecast(history []DailyFlow, horizon int) (Result, error) {
	if err := validate(history, horizon); err != nil {
		return Result{}, err
	}
	if len(history) < MinHistoryDays {
		return Result{}, ErrInsufficientHistory
	}
	window := history[len(history)-windowDays:]
	last := window[len(window)-1].Date
	if !hasEnoughActivity(window) {
		return Result{}, ErrInsufficientHistory
	}

	var byWeekday [7][]int64
	for _, d := range window {
		w := d.Date.Weekday()
		byWeekday[w] = append(byWeekday[w], d.NetKobo)
	}
	var typical [7]int64
	for w := range typical {
		typical[w] = median(byWeekday[w])
	}
	// Residuals are kept per weekday so a quiet Sunday is not blurred with a payroll Friday.
	var residuals [7][]int64
	for w := range residuals {
		residuals[w] = make([]int64, len(byWeekday[w]))
		for i, net := range byWeekday[w] {
			residuals[w][i] = net - typical[w]
		}
	}

	rng := rand.New(rand.NewPCG(seedFrom(history), 0))
	cums := make([][]int64, horizon)
	for h := range cums {
		cums[h] = make([]int64, simPaths)
	}
	for p := 0; p < simPaths; p++ {
		var cum int64
		for h := 0; h < horizon; h++ {
			w := day(last, h+1).Weekday()
			cum += typical[w] + residuals[w][rng.IntN(len(residuals[w]))]
			cums[h][p] = cum
		}
	}

	// The stored daily net is the step of the median path, so a point always agrees with its own band.
	points := make([]Point, horizon)
	var previous int64
	for h := 0; h < horizon; h++ {
		slices.Sort(cums[h])
		median := percentile(cums[h], 50)
		points[h] = Point{
			Date:      day(last, h+1),
			NetKobo:   median - previous,
			CumLower:  percentile(cums[h], lowerPct),
			CumMedian: median,
			CumUpper:  percentile(cums[h], upperPct),
		}
		previous = median
	}
	return Result{Model: Baseline{}.Name(), Params: baselineParams, HasBand: true, Points: points}, nil
}

// hasEnoughActivity guards against a window that spans eight weeks but holds almost no data: it needs
// minActiveDays days with a non-zero net flow and the latest of them within maxIdleDays of the window's end.
func hasEnoughActivity(window []DailyFlow) bool {
	active, idle := 0, len(window)
	for i, d := range window {
		if d.NetKobo != 0 {
			active++
			idle = len(window) - 1 - i
		}
	}
	return active >= minActiveDays && idle <= maxIdleDays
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
