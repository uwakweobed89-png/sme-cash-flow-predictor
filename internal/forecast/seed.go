// internal/forecast/seed.go
package forecast

import (
	"math/rand/v2"
	"time"
)

// Profile describes an invented Nigerian SME for the backtest. Every number is made up; results on this
// data say how the forecasters behave on a known pattern, not how they will do on a real business.
type Profile struct {
	Name string
	Seed uint64
	Days int
	// WeekdayNet is the typical net flow for Sunday..Saturday, in kobo.
	WeekdayNet [7]int64
	// Noise is the standard deviation of daily noise as a fraction of that day's gross activity.
	Noise float64
	// Gross is the average daily gross activity in kobo, which the noise scales with.
	Gross int64
	// PayrollKobo leaves the account on day 28 of each month; RentKobo on day 1.
	PayrollKobo int64
	RentKobo    int64
}

var seedStart = time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)

// SteadyRetail is a shop with a clear weekly rhythm and modest noise.
var SteadyRetail = Profile{
	Name: "steady retail", Seed: 11, Days: 365, Noise: 0.15, Gross: 30_000_000,
	WeekdayNet:  [7]int64{-2_000_000, 1_000_000, 2_000_000, 2_500_000, 3_000_000, 4_500_000, 6_000_000},
	PayrollKobo: 60_000_000, RentKobo: 40_000_000,
}

// VolatileTrader has the same rhythm buried in much heavier noise.
var VolatileTrader = Profile{
	Name: "volatile trader", Seed: 23, Days: 365, Noise: 0.60, Gross: 30_000_000,
	WeekdayNet:  [7]int64{-2_000_000, 1_000_000, 2_000_000, 2_500_000, 3_000_000, 4_500_000, 6_000_000},
	PayrollKobo: 60_000_000, RentKobo: 40_000_000,
}

// Generate returns the profile's dense daily net flow, starting 2025-01-01.
func (p Profile) Generate() []DailyFlow {
	rng := rand.New(rand.NewPCG(p.Seed, 1))
	out := make([]DailyFlow, p.Days)
	for i := range out {
		date := seedStart.AddDate(0, 0, i)
		net := p.WeekdayNet[date.Weekday()] + int64(rng.NormFloat64()*p.Noise*float64(p.Gross))
		switch date.Day() {
		case 28:
			net -= p.PayrollKobo
		case 1:
			net -= p.RentKobo
		}
		out[i] = DailyFlow{Date: date, NetKobo: net}
	}
	return out
}
