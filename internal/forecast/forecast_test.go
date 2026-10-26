// internal/forecast/forecast_test.go
package forecast_test

import (
	"errors"
	"testing"
	"time"

	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/forecast"
)

var start = time.Date(2026, 1, 5, 0, 0, 0, 0, time.UTC) // a Monday

func series(days int, f func(i int, d time.Time) int64) []forecast.DailyFlow {
	out := make([]forecast.DailyFlow, days)
	for i := range out {
		d := start.AddDate(0, 0, i)
		out[i] = forecast.DailyFlow{Date: d, NetKobo: f(i, d)}
	}
	return out
}

func weekdayPattern(_ int, d time.Time) int64 { return int64(d.Weekday()+1) * 1_000_000 }

func TestNaiveRepeatsTheLastObservedWeek(t *testing.T) {
	history := series(70, weekdayPattern)
	res, err := forecast.Naive{}.Forecast(history, 10)
	if err != nil || len(res.Points) != 10 || res.HasBand {
		t.Fatalf("naive: %v %+v", err, res)
	}
	var cum int64
	for i, p := range res.Points {
		want := int64(p.Date.Weekday()+1) * 1_000_000
		cum += want
		if p.NetKobo != want || p.CumMedian != cum || p.CumLower != cum || p.CumUpper != cum {
			t.Fatalf("day %d (%s): net %d cum %d, want %d and %d", i+1, p.Date.Weekday(), p.NetKobo, p.CumMedian, want, cum)
		}
	}
	if !res.Points[0].Date.Equal(history[69].Date.AddDate(0, 0, 1)) {
		t.Fatalf("first forecast day %s", res.Points[0].Date)
	}
}

func TestBaselineRefusesUnderEightWeeks(t *testing.T) {
	if _, err := (forecast.Baseline{}).Forecast(series(55, weekdayPattern), 30); !errors.Is(err, forecast.ErrInsufficientHistory) {
		t.Fatalf("55 days: %v, want ErrInsufficientHistory", err)
	}
	if _, err := (forecast.Baseline{}).Forecast(series(56, weekdayPattern), 30); err != nil {
		t.Fatalf("56 days must be accepted: %v", err)
	}
	if _, err := (forecast.Baseline{}).Forecast(nil, 30); !errors.Is(err, forecast.ErrInsufficientHistory) {
		t.Fatalf("empty history: %v", err)
	}
}

// If this fails, the baseline's output changed: bump Baseline.Name() (v3) and update the numbers below.
func TestBaselineOutputIsPinned(t *testing.T) {
	res, err := forecast.Baseline{}.Forecast(forecast.VolatileTrader.Generate()[:200], 7)
	if err != nil {
		t.Fatal(err)
	}
	if res.Model != "baseline-weekday-median-v2" {
		t.Fatalf("model name %q", res.Model)
	}
	want := [][4]int64{
		{2996356, -67846009, 2996356, 20545956},
		{5972057, -51861262, 8968413, 34283569},
		{5743909, -46443118, 14712322, 45452296},
		{-7337765, -69815224, 7374557, 64081929},
		{-964280, -68844344, 6410277, 70123039},
		{5089353, -68637185, 11499630, 82631364},
		{-7092334, -80408129, 4407296, 80722647},
	}
	for i, p := range res.Points {
		if got := [4]int64{p.NetKobo, p.CumLower, p.CumMedian, p.CumUpper}; got != want[i] {
			t.Fatalf("day %d: %v, want %v (bump the model name)", i+1, got, want[i])
		}
	}
}

// 56 calendar days are not enough on their own: the window needs real activity, and recent activity.
func TestBaselineRefusesSparseOrStaleHistory(t *testing.T) {
	activeOn := func(active map[int]bool) []forecast.DailyFlow {
		return series(120, func(i int, _ time.Time) int64 {
			if active[i] {
				return 1_000_000
			}
			return 0
		})
	}
	days := func(from, to int) map[int]bool {
		m := map[int]bool{}
		for i := from; i < to; i++ {
			m[i] = true
		}
		return m
	}
	twoRows := activeOn(map[int]bool{0: true, 59: true, 119: true})
	// 19 active days in the last 56, then 20.
	nineteen, twenty := activeOn(days(101, 120)), activeOn(days(100, 120))
	// plenty of activity that stopped 30 days before the last day, then 14 days before it.
	stale, recent := activeOn(days(60, 90)), activeOn(days(60, 106))

	for name, history := range map[string][]forecast.DailyFlow{"two rows": twoRows, "19 active days": nineteen, "stale": stale} {
		if _, err := (forecast.Baseline{}).Forecast(history, 30); !errors.Is(err, forecast.ErrInsufficientHistory) {
			t.Errorf("%s: %v, want ErrInsufficientHistory", name, err)
		}
	}
	for name, history := range map[string][]forecast.DailyFlow{"20 active days": twenty, "activity 14 days ago": recent} {
		if _, err := (forecast.Baseline{}).Forecast(history, 30); err != nil {
			t.Errorf("%s: %v, want accepted", name, err)
		}
	}
}

func TestBaselineOnAPerfectWeekdayPatternHasNoBand(t *testing.T) {
	res, err := forecast.Baseline{}.Forecast(series(84, weekdayPattern), 14)
	if err != nil || !res.HasBand {
		t.Fatalf("baseline: %v %+v", err, res)
	}
	var cum int64
	for _, p := range res.Points {
		want := int64(p.Date.Weekday()+1) * 1_000_000
		cum += want
		if p.NetKobo != want || p.CumLower != cum || p.CumMedian != cum || p.CumUpper != cum {
			t.Fatalf("%s: net %d band %d..%d..%d, want exactly %d", p.Date.Weekday(), p.NetKobo, p.CumLower, p.CumMedian, p.CumUpper, cum)
		}
	}
}

func TestBaselineBandWidensWithHorizonAndIsDeterministic(t *testing.T) {
	noisy := forecast.VolatileTrader.Generate()[:200]
	a, err := forecast.Baseline{}.Forecast(noisy, 30)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := forecast.Baseline{}.Forecast(noisy, 30)
	for i := range a.Points {
		if a.Points[i] != b.Points[i] {
			t.Fatalf("not deterministic at day %d", i+1)
		}
	}
	first := a.Points[0].CumUpper - a.Points[0].CumLower
	last := a.Points[29].CumUpper - a.Points[29].CumLower
	if first <= 0 || last <= first {
		t.Fatalf("band width day 1 %d, day 30 %d: want positive and growing", first, last)
	}
	for _, p := range a.Points {
		if p.CumLower > p.CumMedian || p.CumMedian > p.CumUpper {
			t.Fatalf("%s: band out of order %d %d %d", p.Date, p.CumLower, p.CumMedian, p.CumUpper)
		}
	}
}

// A stored point must agree with its own band: the daily net is the step of the median balance path, so
// the sum of daily nets is the median cumulative change. Outlier days (payroll, rent) must not pull the
// two apart.
func TestBaselineNetAndBandAgree(t *testing.T) {
	for _, profile := range []forecast.Profile{forecast.SteadyRetail, forecast.VolatileTrader} {
		res, err := forecast.Baseline{}.Forecast(profile.Generate()[:90], 30)
		if err != nil {
			t.Fatal(err)
		}
		var sum, previous int64
		for i, p := range res.Points {
			sum += p.NetKobo
			if step := p.CumMedian - previous; p.NetKobo != step {
				t.Fatalf("%s day %d: net %d but median path stepped %d", profile.Name, i+1, p.NetKobo, step)
			}
			previous = p.CumMedian
			if sum != p.CumMedian {
				t.Fatalf("%s day %d: net sums to %d, median %d", profile.Name, i+1, sum, p.CumMedian)
			}
		}
	}
}

func TestForecastersRejectGapsWrongZoneAndBadHorizon(t *testing.T) {
	gap := series(70, weekdayPattern)
	gap[30].Date = gap[30].Date.AddDate(0, 0, 1)
	local := series(70, weekdayPattern)
	local[0].Date = local[0].Date.In(time.FixedZone("WAT", 3600))
	for name, history := range map[string][]forecast.DailyFlow{"gap": gap, "non-UTC": local} {
		if _, err := (forecast.Baseline{}).Forecast(history, 30); !errors.Is(err, forecast.ErrBadHistory) {
			t.Errorf("%s: %v, want ErrBadHistory", name, err)
		}
	}
	for _, h := range []int{0, -1, forecast.MaxHorizonDays + 1} {
		if _, err := (forecast.Naive{}).Forecast(series(70, weekdayPattern), h); !errors.Is(err, forecast.ErrBadHorizon) {
			t.Errorf("horizon %d: %v", h, err)
		}
	}
}

func TestHashChangesWithAnyInputChange(t *testing.T) {
	a := series(60, weekdayPattern)
	b := series(60, weekdayPattern)
	if forecast.Hash(a) != forecast.Hash(b) {
		t.Fatal("equal inputs must hash equal")
	}
	b[59].NetKobo++
	if forecast.Hash(a) == forecast.Hash(b) {
		t.Fatal("a changed amount must change the hash")
	}
}

func TestBenchmarksPredictZeroAndTheTrailingMean(t *testing.T) {
	history := series(60, func(i int, _ time.Time) int64 {
		if i < 32 {
			return 9_000_000 // older than the four-week window, must be ignored
		}
		return 2_000_000
	})
	zero, err := forecast.Zero{}.Forecast(history, 5)
	if err != nil || len(zero.Points) != 5 || zero.HasBand {
		t.Fatalf("zero: %v %+v", err, zero)
	}
	mean, err := forecast.TrailingMean{}.Forecast(history, 5)
	if err != nil || len(mean.Points) != 5 || mean.HasBand {
		t.Fatalf("trailing mean: %v %+v", err, mean)
	}
	for i, p := range mean.Points {
		if zero.Points[i].NetKobo != 0 || zero.Points[i].CumMedian != 0 {
			t.Fatalf("zero day %d: %+v", i+1, zero.Points[i])
		}
		if p.NetKobo != 2_000_000 || p.CumMedian != int64(i+1)*2_000_000 {
			t.Fatalf("mean day %d: %+v", i+1, p)
		}
	}
	if !mean.Points[0].Date.Equal(history[59].Date.AddDate(0, 0, 1)) {
		t.Fatalf("first forecast day %s", mean.Points[0].Date)
	}
	if _, err := (forecast.TrailingMean{}).Forecast(history[:27], 5); !errors.Is(err, forecast.ErrInsufficientHistory) {
		t.Fatalf("27 days: %v", err)
	}
	if _, err := (forecast.Zero{}).Forecast(history, 0); !errors.Is(err, forecast.ErrBadHorizon) {
		t.Fatalf("horizon 0: %v", err)
	}
}

func TestBacktestUsesOnlyDataBeforeEachOrigin(t *testing.T) {
	// A series whose future is wildly different from its past: a forecaster that peeked would score well.
	flat := series(150, func(i int, _ time.Time) int64 {
		if i < 100 {
			return 1_000_000
		}
		return 9_000_000
	})
	res, err := forecast.Backtest("regime change", flat, []forecast.Forecaster{forecast.Naive{}})
	if err != nil {
		t.Fatal(err)
	}
	if res.Origins == 0 || res.Models[0].OverallMAE == 0 {
		t.Fatalf("a regime change must produce error: %+v", res.Models[0])
	}
}

func TestBacktestReportsBothModelsOverTheSameOrigins(t *testing.T) {
	res, err := forecast.Backtest("steady", forecast.SteadyRetail.Generate(), []forecast.Forecaster{forecast.Naive{}, forecast.Baseline{}})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Models) != 2 || res.Origins < 40 {
		t.Fatalf("models %d origins %d", len(res.Models), res.Origins)
	}
	for _, m := range res.Models {
		if len(m.Horizons) != 30 || m.OverallMAE <= 0 {
			t.Fatalf("%s: %d horizons, MAE %v", m.Model, len(m.Horizons), m.OverallMAE)
		}
	}
	if res.Models[0].HasBand || !res.Models[1].HasBand {
		t.Fatal("only the baseline has a band")
	}
	if c := res.Models[1].Horizons[29].Coverage; c <= 0 || c > 1 {
		t.Fatalf("coverage %v", c)
	}
}
