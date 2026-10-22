// internal/jobs/backoff_test.go
package jobs_test

import (
	"testing"
	"time"

	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/jobs"
)

func TestBackoffBounds(t *testing.T) {
	base, max := time.Minute, 6*time.Hour
	for attempt := 1; attempt <= 40; attempt++ {
		limit := base
		for i := 1; i < attempt && limit < max; i++ {
			limit *= 2
		}
		if limit > max {
			limit = max
		}
		for _, jitter := range []float64{0, 0.5, 0.999} {
			got := jobs.Backoff(attempt, base, max, func() float64 { return jitter })
			if got < limit/2 || got > limit || got > max {
				t.Fatalf("attempt %d jitter %v: %v outside [%v, %v]", attempt, jitter, got, limit/2, limit)
			}
		}
	}
}
