package server

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	"github.com/google/uuid"

	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/business"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/testutil"
)

func limitedServer(t *testing.T) (http.Handler, *testutil.Issuer) {
	t.Helper()
	issuer := testutil.NewIssuer(t)
	h := New(Deps{
		Logger:     slog.New(slog.NewTextHandler(io.Discard, nil)),
		DB:         fakePinger{},
		Verifier:   issuer.Verifier(),
		Businesses: business.NewService(nil), // only /me and the limiters are exercised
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

func TestReadyzIsLimitedPerIP(t *testing.T) {
	h, _ := limitedServer(t)
	limited := false
	for i := 0; i < 100; i++ {
		if hit(h, "GET", "/readyz", "", "198.51.100.4:1", "") == http.StatusTooManyRequests {
			limited = true
		}
	}
	if !limited {
		t.Fatal("unauthenticated readyz (DB ping) must be rate limited")
	}
}
