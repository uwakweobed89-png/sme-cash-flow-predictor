// internal/business/fail_log_internal_test.go
package business

import (
	"bytes"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestServerErrorLogsTheCauseButNeverSendsIt(t *testing.T) {
	var logs bytes.Buffer
	h := &handlers{logger: slog.New(slog.NewTextHandler(&logs, nil))}
	rec := httptest.NewRecorder()
	h.fail(rec, httptest.NewRequest("GET", "/x", nil), expose(errors.New("deadlock detected")), nil)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status %d", rec.Code)
	}
	if !strings.Contains(logs.String(), "deadlock detected") {
		t.Fatalf("the root cause must reach the server log: %s", logs.String())
	}
	if strings.Contains(rec.Body.String(), "deadlock") {
		t.Fatalf("the cause must never reach the client: %s", rec.Body.String())
	}
}
