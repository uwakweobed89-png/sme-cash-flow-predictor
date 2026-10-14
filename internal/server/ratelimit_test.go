package server

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/business"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/ledger"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/testutil"
)

type nopAuditor struct{}

func (nopAuditor) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	return pgconn.CommandTag{}, nil
}

func limitedServer(t *testing.T) (http.Handler, *testutil.Issuer) {
	t.Helper()
	issuer := testutil.NewIssuer(t)
	h := New(Deps{
		Logger:     slog.New(slog.NewTextHandler(io.Discard, nil)),
		DB:         fakePinger{},
		Verifier:   issuer.Verifier(),
		Businesses: business.NewService(nil), // only /me and the limiters are exercised
		Ledger:     ledger.NewService(nil),
		Auditor:    nopAuditor{},
	})
	return h, issuer
}

func hit(h http.Handler, method, path, token, remote, xff string) int {
	req := httptest.NewRequest(method, path, nil)
	req.RemoteAddr = remote
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if xff != "" {
		req.Header.Set("X-Forwarded-For", xff)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec.Code
}

func TestBadTokenFloodIsLimitedPerIPNotPerSpoofedHeader(t *testing.T) {
	h, _ := limitedServer(t)
	limited := false
	for i := 0; i < 80; i++ {
		// A rotating X-Forwarded-For must not buy a fresh bucket when the proxy is untrusted.
		if hit(h, "GET", "/api/v1/me", "garbage", "198.51.100.1:1000", "9.9.9."+strconv.Itoa(i)) == http.StatusTooManyRequests {
			limited = true
		}
	}
	if !limited {
		t.Fatal("80 bad-token requests from one IP should reach 429")
	}
}

func TestFloodDoesNotLockOutValidUserBehindSameIP(t *testing.T) {
	h, issuer := limitedServer(t)
	victim := issuer.Token(uuid.New())
	for i := 0; i < 200; i++ {
		hit(h, "GET", "/api/v1/me", "garbage", "198.51.100.1:1000", "")
	}
	if got := hit(h, "GET", "/api/v1/me", victim, "198.51.100.1:1000", ""); got != http.StatusOK {
		t.Fatalf("valid user behind the same IP must still pass, got %d", got)
	}
}

func TestPerUserWriteLimitAppliesToNonGetOnly(t *testing.T) {
	h, issuer := limitedServer(t)
	token := issuer.Token(uuid.New())
	for i := 0; i < writeBurst+2; i++ { // +2 covers tokens refilled while the loop runs
		hit(h, "POST", "/api/v1/businesses", token, "198.51.100.2:1", "")
	}
	if got := hit(h, "POST", "/api/v1/businesses", token, "198.51.100.2:1", ""); got != http.StatusTooManyRequests {
		t.Fatalf("write past the burst should be limited, got %d", got)
	}
	if got := hit(h, "GET", "/api/v1/me", token, "198.51.100.2:1", ""); got != http.StatusOK {
		t.Fatalf("reads are not charged to the writes bucket, got %d", got)
	}
}

func TestUserLimitKeysOnVerifiedUserNotIP(t *testing.T) {
	h, issuer := limitedServer(t)
	a, b := issuer.Token(uuid.New()), issuer.Token(uuid.New())
	for i := 0; i < userBurst+5; i++ { // +5 covers tokens refilled while the loop runs
		hit(h, "GET", "/api/v1/me", a, "198.51.100."+strconv.Itoa(i%200)+":1", "")
	}
	if got := hit(h, "GET", "/api/v1/me", a, "203.0.113.5:1", ""); got != http.StatusTooManyRequests {
		t.Fatalf("user a is limited wherever they connect from, got %d", got)
	}
	if got := hit(h, "GET", "/api/v1/me", b, "203.0.113.5:1", ""); got != http.StatusOK {
		t.Fatalf("user b has an independent bucket, got %d", got)
	}
}

func TestHealthzIsNeverLimited(t *testing.T) {
	h, _ := limitedServer(t)
	for i := 0; i < 500; i++ {
		if got := hit(h, "GET", "/healthz", "", "198.51.100.3:1", ""); got != http.StatusOK {
			t.Fatalf("healthz request %d got %d", i, got)
		}
	}
}

type countingPinger struct {
	mu    sync.Mutex
	calls int
	err   error
}

func (c *countingPinger) Ping(context.Context) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.calls++
	return c.err
}

func TestReadyzIsNotRateLimitedAndCachesThePing(t *testing.T) {
	pinger := &countingPinger{}
	h := New(Deps{Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), DB: pinger})
	var wg sync.WaitGroup
	var limited, notOK atomic.Int32
	for i := 0; i < 300; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			switch hit(h, "GET", "/readyz", "", "198.51.100.4:1", "") {
			case http.StatusTooManyRequests:
				limited.Add(1)
			case http.StatusOK:
			default:
				notOK.Add(1)
			}
		}()
	}
	wg.Wait()
	if limited.Load() != 0 || notOK.Load() != 0 {
		t.Fatalf("readyz must never 429 or fail while the database is up: limited=%d other=%d", limited.Load(), notOK.Load())
	}
	if pinger.calls != 1 {
		t.Fatalf("pings = %d, want exactly 1 inside one cache window", pinger.calls)
	}
}

func TestReadinessCacheExpiresAndCachesFailures(t *testing.T) {
	pinger := &countingPinger{err: errors.New("down")}
	now := time.Unix(1_000, 0)
	r := &readiness{ping: pinger.Ping, ttl: readyCacheTTL, now: func() time.Time { return now }}
	for i := 0; i < 5; i++ {
		if r.check(context.Background()) == nil {
			t.Fatal("expected the failure")
		}
	}
	if pinger.calls != 1 {
		t.Fatalf("a failed ping should be cached too, calls = %d", pinger.calls)
	}
	now = now.Add(readyCacheTTL + time.Millisecond)
	pinger.err = nil
	if err := r.check(context.Background()); err != nil || pinger.calls != 2 {
		t.Fatalf("after the window the database is pinged again: err=%v calls=%d", err, pinger.calls)
	}
}

func TestNewPanicsWhenAPIMountedWithoutAuditor(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("expected a wiring-time panic")
		}
	}()
	issuer := testutil.NewIssuer(t)
	New(Deps{Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), DB: fakePinger{}, Verifier: issuer.Verifier(), Businesses: business.NewService(nil)})
}

func TestLedgerWritesShareThePerUserWritesBucket(t *testing.T) {
	h, issuer := limitedServer(t)
	token := issuer.Token(uuid.New())
	path := "/api/v1/businesses/" + uuid.NewString() + "/accounts/" + uuid.NewString() + "/imports"
	// The service has no database here, so early requests end in a recovered 500; only the limiter matters.
	for i := 0; i < writeBurst+2; i++ { // +2 covers tokens refilled while the loop runs
		hit(h, "POST", path, token, "198.51.100.3:1", "")
	}
	if got := hit(h, "POST", path, token, "198.51.100.3:1", ""); got != http.StatusTooManyRequests {
		t.Fatalf("imports must be charged to the writes bucket, got %d", got)
	}
	accounts := "/api/v1/businesses/" + uuid.NewString() + "/accounts"
	if got := hit(h, "POST", accounts, token, "198.51.100.3:1", ""); got != http.StatusTooManyRequests {
		t.Fatalf("account creation shares the same bucket, got %d", got)
	}
}
