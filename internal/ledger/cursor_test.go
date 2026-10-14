// internal/ledger/cursor_test.go
package ledger

import (
	"encoding/base64"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestCursorRoundTrip(t *testing.T) {
	day := time.Date(2026, 1, 5, 0, 0, 0, 0, time.UTC)
	id := uuid.New()
	gotDay, gotID, err := decodeCursor(encodeCursor(day, id))
	if err != nil || !gotDay.Equal(day) || gotID != id {
		t.Fatalf("round trip = %v %v %v", gotDay, gotID, err)
	}
}

func TestCursorRejectsTampering(t *testing.T) {
	enc := func(s string) string { return base64.RawURLEncoding.EncodeToString([]byte(s)) }
	id := uuid.NewString()
	bad := []string{
		"", "!!!", "not base64 at all", enc("not json"), enc(`{}`),
		enc(`{"d":"2026-01-05"}`), enc(`{"i":"` + id + `"}`),
		enc(`{"d":"2026-13-05","i":"` + id + `"}`), enc(`{"d":"2026-01-05","i":"nope"}`),
		enc(`{"d":"2026-01-05","i":"` + id + `","x":1}`), enc(`{"d":"2026-01-05","i":"` + id + `"}{}`),
		enc(`{"d":"2026-01-05","i":"00000000-0000-0000-0000-000000000000"}`),
		string(make([]byte, 300)),
	}
	for _, c := range bad {
		if _, _, err := decodeCursor(c); err == nil {
			t.Errorf("decodeCursor(%q) should fail", c)
		}
	}
}
