// internal/ingest/csv/date.go
package csvingest

import (
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	codeInvalidDate = "invalid_date"
	codeMonthFirst  = "date_month_first"
)

var (
	isoDate     = regexp.MustCompile(`^(\d{4})-(\d{2})-(\d{2})$`)
	numericDate = regexp.MustCompile(`^(\d{1,2})([/.\-])(\d{1,2})([/.\-])(\d{4})$`)
	namedDate   = regexp.MustCompile(`^(\d{1,2})[ \-/]([A-Za-z]{3,9})[ \-/,]+(\d{4})$`)
	timeSuffix  = regexp.MustCompile(`(?i)[ T](\d{1,2}):(\d{2})(?::(\d{2}))?(?:\.\d+)?(?:\s?([ap])m)?$`)

	monthByName = func() map[string]time.Month {
		m := map[string]time.Month{"sept": time.September}
		for month := time.January; month <= time.December; month++ {
			full := strings.ToLower(month.String())
			m[full] = month
			m[full[:3]] = month
		}
		return m
	}()
)

// parsedDate is a calendar day plus how much the format proves about day-first order.
type parsedDate struct {
	day           time.Time // UTC midnight
	numeric       bool      // d/m/y style, where day-first is an assumption
	dayFirstProof bool      // the first number is above 12, so it cannot be a month
}

// parseDate reads DD/MM/YYYY (also - and . separators), YYYY-MM-DD, and DD Mon YYYY, each with an
// optional trailing clock time that is validated and then ignored. Two-digit years, time zones and
// month-first dates are errors.
func parseDate(raw string) (parsedDate, string) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return parsedDate{}, codeInvalidDate
	}
	if m := timeSuffix.FindStringSubmatch(s); m != nil {
		if !validClock(m) {
			return parsedDate{}, codeInvalidDate
		}
		s = strings.TrimSpace(s[:len(s)-len(m[0])])
	}
	if m := isoDate.FindStringSubmatch(s); m != nil {
		return buildDate(atoi(m[1]), atoi(m[2]), atoi(m[3]), false, false)
	}
	if m := numericDate.FindStringSubmatch(s); m != nil {
		if m[2] != m[4] {
			return parsedDate{}, codeInvalidDate
		}
		first, second, year := atoi(m[1]), atoi(m[3]), atoi(m[5])
		d, code := buildDate(year, second, first, true, first > 12)
		if code != "" && second > 12 && first <= 12 {
			return parsedDate{}, codeMonthFirst
		}
		return d, code
	}
	if m := namedDate.FindStringSubmatch(s); m != nil {
		month, ok := monthByName[strings.ToLower(m[2])]
		if !ok {
			return parsedDate{}, codeInvalidDate
		}
		return buildDate(atoi(m[3]), int(month), atoi(m[1]), false, false)
	}
	return parsedDate{}, codeInvalidDate
}

// validClock checks the captured hour, minute, optional second and optional am/pm marker.
func validClock(m []string) bool {
	hour, minute := atoi(m[1]), atoi(m[2])
	if minute > 59 {
		return false
	}
	if m[3] != "" && atoi(m[3]) > 59 {
		return false
	}
	if m[4] != "" {
		return hour >= 1 && hour <= 12
	}
	return hour <= 23
}

func buildDate(year, month, dayOfMonth int, numeric, proof bool) (parsedDate, string) {
	t := time.Date(year, time.Month(month), dayOfMonth, 0, 0, 0, 0, time.UTC)
	if t.Year() != year || int(t.Month()) != month || t.Day() != dayOfMonth {
		return parsedDate{}, codeInvalidDate
	}
	return parsedDate{day: t, numeric: numeric, dayFirstProof: proof}, ""
}

func atoi(s string) int {
	n, _ := strconv.Atoi(s) // the regular expressions above only pass short digit strings
	return n
}
