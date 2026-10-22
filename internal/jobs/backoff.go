// internal/jobs/backoff.go
package jobs

import "time"

// Backoff returns the wait before retry number attempt (1 for the first retry): base doubled per
// attempt, capped at max, then scaled into [50%, 100%) of that value by jitter, which returns [0, 1).
func Backoff(attempt int, base, max time.Duration, jitter func() float64) time.Duration {
	limit := base
	for i := 1; i < attempt && limit < max; i++ {
		limit *= 2
	}
	if limit > max {
		limit = max
	}
	return time.Duration(float64(limit) * (0.5 + jitter()/2))
}
