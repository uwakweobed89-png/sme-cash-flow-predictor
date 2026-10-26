// internal/forecast/forecast.go
// Package forecast turns a business's daily net cash flow into a 30-day forecast. It is pure: no
// database, no clock, no floating point in the forecasts themselves (amounts are integer kobo).
package forecast

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"time"
)

const (
	// MinHistoryDays is eight weeks. With less history the forecast refuses instead of drawing a confident line.
	MinHistoryDays = 56
	// MaxHorizonDays bounds a request.
	MaxHorizonDays = 90
)

var (
	// ErrInsufficientHistory means fewer than MinHistoryDays of history were supplied.
	ErrInsufficientHistory = errors.New("not enough history: at least 8 weeks of data with recent activity on at least 20 days are needed")
	// ErrBadHistory means the days are not one UTC midnight date after another.
	ErrBadHistory = errors.New("history must be consecutive UTC calendar days")
	// ErrBadHorizon means the horizon is outside 1..MaxHorizonDays.
	ErrBadHorizon = errors.New("horizon out of range")
)

// DailyFlow is the net cash movement of one UTC calendar day, in kobo (inflows minus outflows).
// Days with no transactions are present with NetKobo 0, not missing.
type DailyFlow struct {
	Date    time.Time
	NetKobo int64
}

// Point is one forecast day. NetKobo is the expected net flow of that day. Cum* describe the running
// sum of net flow from the first forecast day through this one; add the opening balance to get a
// balance. For a forecaster without a band, Lower, Median and Upper are all equal.
type Point struct {
	Date      time.Time
	NetKobo   int64
	CumLower  int64
	CumMedian int64
	CumUpper  int64
}

// Result is the output of one forecaster run.
type Result struct {
	Model string
	// Params names every tunable the result depends on (window, paths, percentiles), so a changed setting
	// is never mistaken for the same forecast. Empty for models with none.
	Params  string
	HasBand bool
	Points  []Point
}

// Forecaster predicts the next horizon days after the last day of history.
type Forecaster interface {
	Name() string
	Forecast(history []DailyFlow, horizon int) (Result, error)
}

// validate checks the shared input contract.
func validate(history []DailyFlow, horizon int) error {
	if horizon < 1 || horizon > MaxHorizonDays {
		return ErrBadHorizon
	}
	for i, d := range history {
		if d.Date.Location() != time.UTC || !d.Date.Equal(d.Date.Truncate(24*time.Hour)) {
			return ErrBadHistory
		}
		if i > 0 && !d.Date.Equal(history[i-1].Date.AddDate(0, 0, 1)) {
			return ErrBadHistory
		}
	}
	return nil
}

// Hash returns a hex SHA-256 of the history, so a forecast run can record exactly what it was computed from.
func Hash(history []DailyFlow) string {
	h := sha256.New()
	var buf [16]byte
	for _, d := range history {
		binary.BigEndian.PutUint64(buf[:8], uint64(d.Date.Unix()))
		binary.BigEndian.PutUint64(buf[8:], uint64(d.NetKobo))
		h.Write(buf[:])
	}
	return hex.EncodeToString(h.Sum(nil))
}

func day(last time.Time, offset int) time.Time { return last.AddDate(0, 0, offset) }
