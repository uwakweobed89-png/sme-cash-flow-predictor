// internal/provider/fake/fake_test.go
package fake_test

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/provider"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/provider/fake"
)

var (
	secret = []byte("test-secret-not-real")
	now    = time.Date(2026, 10, 22, 12, 0, 0, 0, time.UTC)
	conn   = uuid.MustParse("11111111-1111-1111-1111-111111111111")
)

func body(connectionID string, ts time.Time) []byte {
	return []byte(`{"connection_id":"` + connectionID + `","window_start":"2026-10-22T00:00:00Z","window_end":"2026-10-23T00:00:00Z","timestamp":"` + ts.Format(time.RFC3339) + `"}`)
}

func header(sig string) http.Header {
	h := http.Header{}
	if sig != "" {
		h.Set(fake.SignatureHeader, sig)
	}
	return h
}

func TestVerifyWebhookAcceptsAValidSignedEvent(t *testing.T) {
	p := fake.New(secret, nil)
	b := body(conn.String(), now)
	ev, err := p.VerifyWebhook(header(fake.Sign(secret, b)), b, now)
	if err != nil {
		t.Fatal(err)
	}
	if ev.ConnectionID != conn || !ev.Timestamp.Equal(now) ||
		!ev.WindowStart.Equal(time.Date(2026, 10, 22, 0, 0, 0, 0, time.UTC)) ||
		!ev.WindowEnd.Equal(time.Date(2026, 10, 23, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("unexpected event %+v", ev)
	}
}

func TestVerifyWebhookRejectsEverythingElseWithOneError(t *testing.T) {
	good := body(conn.String(), now)
	cases := map[string]struct {
		secret []byte
		h      http.Header
		body   []byte
	}{
		"wrong secret":      {secret, header(fake.Sign([]byte("other"), good)), good},
		"empty secret":      {nil, header(fake.Sign(nil, good)), good},
		"tampered body":     {secret, header(fake.Sign(secret, good)), body(uuid.NewString(), now)},
		"missing header":    {secret, header(""), good},
		"non-hex header":    {secret, header("zz-not-hex"), good},
		"stale timestamp":   {secret, nil, body(conn.String(), now.Add(-6*time.Minute))},
		"future timestamp":  {secret, nil, body(conn.String(), now.Add(6*time.Minute))},
		"unknown field":     {secret, nil, []byte(`{"connection_id":"` + conn.String() + `","window_start":"2026-10-22T00:00:00Z","window_end":"2026-10-23T00:00:00Z","timestamp":"2026-10-22T12:00:00Z","extra":1}`)},
		"not a uuid":        {secret, nil, body("not-a-uuid", now)},
		"oversized body":    {secret, nil, []byte(`{"connection_id":"` + conn.String() + `","pad":"` + strings.Repeat("a", 64*1024) + `"}`)},
		"window end before": {secret, nil, []byte(`{"connection_id":"` + conn.String() + `","window_start":"2026-10-23T00:00:00Z","window_end":"2026-10-22T00:00:00Z","timestamp":"2026-10-22T12:00:00Z"}`)},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			h := c.h
			if h == nil {
				h = header(fake.Sign(c.secret, c.body)) // correctly signed, so only the content is wrong
			}
			_, err := fake.New(c.secret, nil).VerifyWebhook(h, c.body, now)
			if !errors.Is(err, provider.ErrBadSignature) {
				t.Fatalf("want ErrBadSignature, got %v", err)
			}
			if err != nil && err.Error() != provider.ErrBadSignature.Error() {
				t.Fatalf("the error must not say which check failed: %q", err.Error())
			}
		})
	}
}

func TestFetchReturnsPagesInOrderAndRejectsUnknownInput(t *testing.T) {
	pages := map[string][]provider.Page{"acc-1": {
		{Transactions: []provider.Transaction{{ExternalID: "a", AmountKobo: 100}}},
		{Transactions: []provider.Transaction{{ExternalID: "b", AmountKobo: -50}}},
	}}
	p := fake.New(secret, pages)
	first, err := p.Fetch(context.Background(), "acc-1", "")
	if err != nil || len(first.Transactions) != 1 || first.Transactions[0].ExternalID != "a" || first.NextCursor == "" {
		t.Fatalf("first page %+v %v", first, err)
	}
	second, err := p.Fetch(context.Background(), "acc-1", first.NextCursor)
	if err != nil || second.Transactions[0].ExternalID != "b" || second.NextCursor != "" {
		t.Fatalf("second page %+v %v", second, err)
	}
	if _, err := p.Fetch(context.Background(), "nope", ""); err == nil {
		t.Fatal("an unknown account must error")
	}
	if _, err := p.Fetch(context.Background(), "acc-1", "garbage"); err == nil {
		t.Fatal("a bad cursor must error")
	}
}

func TestRegistry(t *testing.T) {
	reg := provider.NewRegistry(fake.New(secret, nil))
	if p, ok := reg.Get("fake"); !ok || p.Name() != "fake" {
		t.Fatal("fake should be registered")
	}
	if _, ok := reg.Get("mono"); ok {
		t.Fatal("mono is not registered")
	}
}
