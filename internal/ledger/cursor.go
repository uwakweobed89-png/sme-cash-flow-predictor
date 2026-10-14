// internal/ledger/cursor.go
package ledger

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"time"

	"github.com/google/uuid"
)

const maxCursorLen = 200

type cursor struct {
	Day string    `json:"d"`
	ID  uuid.UUID `json:"i"`
}

func encodeCursor(day time.Time, id uuid.UUID) string {
	raw, _ := json.Marshal(cursor{Day: day.Format("2006-01-02"), ID: id}) // two plain fields cannot fail to marshal
	return base64.RawURLEncoding.EncodeToString(raw)
}

// decodeCursor is strict: any malformed, padded, extended or zero-id cursor is ErrInvalidCursor.
func decodeCursor(s string) (time.Time, uuid.UUID, error) {
	if s == "" || len(s) > maxCursorLen {
		return time.Time{}, uuid.Nil, ErrInvalidCursor
	}
	raw, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return time.Time{}, uuid.Nil, ErrInvalidCursor
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	var c cursor
	if err := dec.Decode(&c); err != nil {
		return time.Time{}, uuid.Nil, ErrInvalidCursor
	}
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return time.Time{}, uuid.Nil, ErrInvalidCursor
	}
	day, err := time.Parse("2006-01-02", c.Day)
	if err != nil || c.ID == uuid.Nil {
		return time.Time{}, uuid.Nil, ErrInvalidCursor
	}
	return day, c.ID, nil
}
