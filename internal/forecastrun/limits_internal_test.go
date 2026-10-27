// internal/forecastrun/limits_internal_test.go
package forecastrun

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// Retention keeps about retentionDays of runs at the daily limit, plus the latest run of each horizon.
// If this fails, raising a limit or adding a horizon would let a business lock itself out for good.
func TestRetentionKeepsStoredRunsUnderTheCap(t *testing.T) {
	const retentionDays = 30
	if worst := dailyRunsPerBusiness*retentionDays + len(AllowedHorizons); worst >= maxRunsPerBusiness {
		t.Fatalf("worst case %d stored runs reaches the cap of %d", worst, maxRunsPerBusiness)
	}
}

func TestRunLimitResponseCarriesRetryAfter(t *testing.T) {
	h := &handlers{logger: slog.Default()}
	rec := httptest.NewRecorder()
	h.fail(rec, httptest.NewRequest(http.MethodPost, "/forecasts", nil), &RunLimitError{RetryAfter: 90 * time.Second}, true)
	if rec.Code != http.StatusTooManyRequests || rec.Header().Get("Retry-After") != "90" {
		t.Fatalf("got %d with Retry-After %q, want 429 with 90", rec.Code, rec.Header().Get("Retry-After"))
	}
}
