// Package fake is a MOCK provider for tests and demos. It implements no real provider's webhook
// scheme or API; the signature format and payload below are invented for this repository.
package fake

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/provider"
)

const (
	// SignatureHeader carries the hex HMAC-SHA256 of the raw request body.
	SignatureHeader = "X-Fake-Signature"
	maxBody         = 64 * 1024
	timestampWindow = 5 * time.Minute
)

type Fake struct {
	secret   []byte
	fixtures map[string][]provider.Page
}

// New returns the fake provider. fixtures maps a provider account reference to its pages in order;
// the NextCursor of each page is set by Fetch, not by the fixture.
func New(secret []byte, fixtures map[string][]provider.Page) *Fake {
	return &Fake{secret: secret, fixtures: fixtures}
}

// DemoFixtures returns two pages of invented transactions for the account reference "demo-account", for
// local demos. Every row is made up.
func DemoFixtures() map[string][]provider.Page {
	day := func(d int) time.Time { return time.Date(2026, 1, d, 0, 0, 0, 0, time.UTC) }
	return map[string][]provider.Page{"demo-account": {
		{Transactions: []provider.Transaction{
			{ExternalID: "demo-1", PostedOn: day(5), AmountKobo: 125000050, Narration: "POS SETTLEMENT 0501"},
			{ExternalID: "demo-2", PostedOn: day(6), AmountKobo: -45000000, Narration: "NIP TRANSFER TO STAFF SALARY JAN"},
		}},
		{Transactions: []provider.Transaction{
			{ExternalID: "demo-3", PostedOn: day(13), AmountKobo: -50000, Narration: "MTN AIRTIME 08031234567"},
		}},
	}}
}

func (*Fake) Name() string { return "fake" }

// Sign returns the signature the fake provider expects for body.
func Sign(secret, body []byte) string {
	mac := hmac.New(sha256.New, secret)
	mac.Write(body)
	return hex.EncodeToString(mac.Sum(nil))
}

type payload struct {
	ConnectionID string    `json:"connection_id"`
	WindowStart  time.Time `json:"window_start"`
	WindowEnd    time.Time `json:"window_end"`
	Timestamp    time.Time `json:"timestamp"`
}

func (f *Fake) VerifyWebhook(h http.Header, body []byte, now time.Time) (provider.Event, error) {
	if len(f.secret) == 0 || len(body) > maxBody {
		return provider.Event{}, provider.ErrBadSignature
	}
	given, err := hex.DecodeString(h.Get(SignatureHeader))
	if err != nil || len(given) == 0 {
		return provider.Event{}, provider.ErrBadSignature
	}
	want, _ := hex.DecodeString(Sign(f.secret, body))
	if !hmac.Equal(given, want) {
		return provider.Event{}, provider.ErrBadSignature
	}
	var p payload
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&p); err != nil || dec.More() {
		return provider.Event{}, provider.ErrBadSignature
	}
	id, err := uuid.Parse(p.ConnectionID)
	if err != nil {
		return provider.Event{}, provider.ErrBadSignature
	}
	if skew := now.Sub(p.Timestamp); skew > timestampWindow || skew < -timestampWindow {
		return provider.Event{}, provider.ErrBadSignature
	}
	if !p.WindowEnd.After(p.WindowStart) {
		return provider.Event{}, provider.ErrBadSignature
	}
	return provider.Event{ConnectionID: id, WindowStart: p.WindowStart.UTC(), WindowEnd: p.WindowEnd.UTC(), Timestamp: p.Timestamp.UTC()}, nil
}

func (f *Fake) Fetch(_ context.Context, externalRef, cursor string) (provider.Page, error) {
	pages, ok := f.fixtures[externalRef]
	if !ok {
		return provider.Page{}, fmt.Errorf("unknown account")
	}
	index := 0
	if cursor != "" {
		n, err := strconv.Atoi(strings.TrimPrefix(cursor, "p"))
		if err != nil || !strings.HasPrefix(cursor, "p") || n < 1 || n >= len(pages) {
			return provider.Page{}, fmt.Errorf("bad cursor")
		}
		index = n
	}
	page := pages[index]
	page.NextCursor = ""
	if index+1 < len(pages) {
		page.NextCursor = "p" + strconv.Itoa(index+1)
	}
	return page, nil
}
