// internal/alerts/rule_test.go
package alerts_test

import (
	"testing"
	"time"

	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/alerts"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/forecastrun"
)

var firstDay = time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)

// points builds one point per pair, on consecutive days from firstDay.
func points(pairs ...[2]int64) []forecastrun.Point {
	out := make([]forecastrun.Point, len(pairs))
	for i, pair := range pairs {
		out[i] = forecastrun.Point{Day: firstDay.AddDate(0, 0, i), BalanceLowerKobo: pair[0], BalanceMedianKobo: pair[1], BalanceUpperKobo: pair[1] + 1}
	}
	return out
}

func TestFindBreachNoneWhenLowerStaysAtOrAboveReserve(t *testing.T) {
	// The lower bound touches the reserve exactly: equal is not a breach.
	if got, ok := alerts.FindBreach(points([2]int64{500, 900}, [2]int64{400, 800}, [2]int64{450, 850}), 400); ok {
		t.Fatalf("breach %+v, want none", got)
	}
	if _, ok := alerts.FindBreach(nil, 0); ok {
		t.Fatal("no points must not breach")
	}
}

func TestFindBreachFirstDayAndWarningSeverity(t *testing.T) {
	got, ok := alerts.FindBreach(points([2]int64{900, 1200}, [2]int64{700, 1100}, [2]int64{300, 1000}, [2]int64{100, 900}), 500)
	if !ok {
		t.Fatal("want a breach")
	}
	if !got.Day.Equal(firstDay.AddDate(0, 0, 2)) || got.LowerKobo != 300 || got.MedianKobo != 1000 || got.Severity != alerts.SeverityWarning {
		t.Fatalf("breach %+v", got)
	}
}

func TestFindBreachCriticalWhenMedianBelowReserve(t *testing.T) {
	// The band dips under the reserve on day 2; only on day 4 does the median follow. Severity is critical,
	// the reported amounts stay those of the first breach day.
	got, ok := alerts.FindBreach(points([2]int64{900, 1200}, [2]int64{300, 1000}, [2]int64{200, 800}, [2]int64{100, 400}), 500)
	if !ok {
		t.Fatal("want a breach")
	}
	if !got.Day.Equal(firstDay.AddDate(0, 0, 1)) || got.LowerKobo != 300 || got.MedianKobo != 1000 || got.Severity != alerts.SeverityCritical {
		t.Fatalf("breach %+v", got)
	}
}

func TestFindBreachAlreadyBelowOnDayOne(t *testing.T) {
	got, ok := alerts.FindBreach(points([2]int64{-50, 20}, [2]int64{-80, 10}), 100)
	if !ok || !got.Day.Equal(firstDay) || got.LowerKobo != -50 || got.MedianKobo != 20 || got.Severity != alerts.SeverityCritical {
		t.Fatalf("breach %+v ok %v", got, ok)
	}
}
