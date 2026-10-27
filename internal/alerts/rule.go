// internal/alerts/rule.go
// Package alerts turns a forecast run into at most one live low-balance alert per business.
package alerts

import (
	"time"

	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/forecastrun"
)

const (
	SeverityWarning  = "warning"
	SeverityCritical = "critical"
)

// Breach is the first forecast day on which the lower bound of the balance band falls below the reserve.
type Breach struct {
	Day        time.Time
	Severity   string
	LowerKobo  int64
	MedianKobo int64
}

// FindBreach applies the danger-zone rule. The breach day is the first point whose lower bound is below
// the reserve (equal is not a breach). Severity is critical when the median is below the reserve on any
// day, else warning. The amounts reported are those of the breach day.
func FindBreach(points []forecastrun.Point, reserveKobo int64) (Breach, bool) {
	var found Breach
	var hit, critical bool
	for _, p := range points {
		if !hit && p.BalanceLowerKobo < reserveKobo {
			found = Breach{Day: p.Day, LowerKobo: p.BalanceLowerKobo, MedianKobo: p.BalanceMedianKobo}
			hit = true
		}
		if p.BalanceMedianKobo < reserveKobo {
			critical = true
		}
	}
	if !hit {
		return Breach{}, false
	}
	found.Severity = SeverityWarning
	if critical {
		found.Severity = SeverityCritical
	}
	return found, true
}
