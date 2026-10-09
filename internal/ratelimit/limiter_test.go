package ratelimit

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"golang.org/x/time/rate"
)

type fakeClock struct{ t time.Time }

func (c *fakeClock) now() time.Time          { return c.t }
func (c *fakeClock) advance(d time.Duration) { c.t = c.t.Add(d) }

func newTest(r rate.Limit, burst int, clock *fakeClock) *Limiter {
	l := New(r, burst)
	l.now = clock.now
	return l
}

func TestLimiterAllowsBurstThenBlocksPerKey(t *testing.T) {
	l := New(0.0001, 3) // refills far slower than the test runs
	for i := 0; i < 3; i++ {
		if !l.Allow("a") {
			t.Fatalf("request %d should pass", i)
		}
	}
	if l.Allow("a") {
		t.Fatal("4th request should be blocked")
	}
	if !l.Allow("b") {
		t.Fatal("a different key has its own bucket")
	}
}

func TestLimiterRefillsOverTime(t *testing.T) {
	clock := &fakeClock{t: time.Unix(1_000, 0)}
	l := newTest(1, 1, clock) // 1 per second
	if !l.Allow("a") || l.Allow("a") {
		t.Fatal("burst of one expected")
	}
	clock.advance(1100 * time.Millisecond)
	if !l.Allow("a") {
		t.Fatal("token should have refilled")
	}
}

func TestLimiterEvictsIdleKeys(t *testing.T) {
	clock := &fakeClock{t: time.Unix(1_000, 0)}
	l := newTest(1, 1, clock)
	for _, k := range []string{"a", "b", "c"} {
		l.Allow(k)
	}
	clock.advance(idleAfter + time.Second)
	l.Allow("d")
	if got := l.size(); got != 1 {
		t.Fatalf("idle keys should be evicted, size = %d", got)
	}
}

func TestLimiterMemoryIsBoundedByMaxEntries(t *testing.T) {
	clock := &fakeClock{t: time.Unix(1_000, 0)}
	l := newTest(1, 1, clock)
	l.maxEntries = 100
	for i := 0; i < 10_000; i++ {
		l.Allow("k" + strconv.Itoa(i))
	}
	if got := l.size(); got > 100 {
		t.Fatalf("entries = %d, want <= 100", got)
	}
}

func TestLimiterEvictsLeastRecentlyUsedFirst(t *testing.T) {
	clock := &fakeClock{t: time.Unix(1_000, 0)}
	l := newTest(0.0001, 1, clock)
	l.maxEntries = 2
	l.Allow("a")
	l.Allow("b")
	l.Allow("a") // a is now most recent and exhausted
	l.Allow("c") // evicts b
	if l.Allow("a") {
		t.Fatal("a must keep its exhausted bucket; the LRU entry is b")
	}
	if !l.Allow("b") {
		t.Fatal("b was evicted so it starts with a fresh bucket")
	}
}

func TestMiddlewareReturns429Envelope(t *testing.T) {
	l := New(0.0001, 1)
	h := Middleware(l, func(*http.Request) string { return "k" })(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	first := httptest.NewRecorder()
	h.ServeHTTP(first, httptest.NewRequest("GET", "/", nil))
	second := httptest.NewRecorder()
	h.ServeHTTP(second, httptest.NewRequest("GET", "/", nil))
	if first.Code != http.StatusNoContent || second.Code != http.StatusTooManyRequests {
		t.Fatalf("codes = %d, %d", first.Code, second.Code)
	}
	if second.Header().Get("Retry-After") == "" {
		t.Error("429 should carry Retry-After")
	}
	if !strings.Contains(second.Body.String(), `"rate_limited"`) {
		t.Errorf("body should carry the rate_limited code: %s", second.Body.String())
	}
}

func TestRetryAfterReflectsRefillRate(t *testing.T) {
	l := New(1, 1) // one token per second
	h := Middleware(l, func(*http.Request) string { return "k" })(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/", nil))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/", nil))
	if got := rec.Header().Get("Retry-After"); got != "1" {
		t.Errorf("Retry-After = %q, want 1", got)
	}
}

func TestClientIP(t *testing.T) {
	req := httptest.NewRequest("GET", "/", nil)
	req.RemoteAddr = "10.0.0.9:5555"
	req.Header.Set("X-Forwarded-For", "6.6.6.6, 203.0.113.7")

	if got := ClientIP(req, false); got != "10.0.0.9" {
		t.Errorf("untrusted proxy must ignore the header, got %q", got)
	}
	if got := ClientIP(req, true); got != "203.0.113.7" {
		t.Errorf("trusted proxy uses the LAST hop (added by our proxy), got %q", got)
	}
}

func TestClientIPHardening(t *testing.T) {
	cases := []struct {
		name, remote, xff string
		trust             bool
		want              string
	}{
		{"garbage xff falls back to remote", "10.0.0.9:1", "not-an-ip", true, "10.0.0.9"},
		{"empty xff falls back to remote", "10.0.0.9:1", "", true, "10.0.0.9"},
		{"ipv6 remote collapses to its /64", "[2001:db8:1:2:aaaa:bbbb:cccc:dddd]:1", "", false, "2001:db8:1:2::"},
		{"ipv6 neighbours share a bucket", "[2001:db8:1:2:1111:2222:3333:4444]:1", "", false, "2001:db8:1:2::"},
		{"ipv6 xff collapses to its /64", "10.0.0.9:1", "1.1.1.1, 2001:db8:9:9:1::5", true, "2001:db8:9:9::"},
	}
	for _, c := range cases {
		req := httptest.NewRequest("GET", "/", nil)
		req.RemoteAddr = c.remote
		if c.xff != "" {
			req.Header.Set("X-Forwarded-For", c.xff)
		}
		if got := ClientIP(req, c.trust); got != c.want {
			t.Errorf("%s: got %q want %q", c.name, got, c.want)
		}
	}
}

func TestChargeOnDenyOnlyChargesRejectedRequests(t *testing.T) {
	l := New(0.0001, 2)
	deny := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("Authorization") != "good" {
				w.Header().Set("X-Inner", "1")
				http.Error(w, "nope", http.StatusUnauthorized)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
	ok := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) })
	h := ChargeOnDeny(l, func(*http.Request) string { return "ip" }, deny)(ok)

	do := func(auth string) *httptest.ResponseRecorder {
		req := httptest.NewRequest("GET", "/", nil)
		req.Header.Set("Authorization", auth)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}
	for i := 0; i < 2; i++ {
		if rec := do("bad"); rec.Code != http.StatusUnauthorized || rec.Header().Get("X-Inner") != "1" {
			t.Fatalf("denial %d should replay the inner response, got %d", i, rec.Code)
		}
	}
	if rec := do("bad"); rec.Code != http.StatusTooManyRequests {
		t.Fatalf("flood of bad tokens must hit 429, got %d", rec.Code)
	}
	for i := 0; i < 20; i++ {
		if rec := do("good"); rec.Code != http.StatusNoContent {
			t.Fatalf("valid requests must never be charged or blocked by the IP bucket, got %d", rec.Code)
		}
	}
}

func TestClientIPTrustedProxyHeaderShapes(t *testing.T) {
	cases := []struct {
		name  string
		lines []string
		want  string
	}{
		{"attacker line first, proxy line second: proxy wins", []string{"6.6.6.6", "203.0.113.7"}, "203.0.113.7"},
		{"separate lines with multi-entry first line", []string{"6.6.6.6, 7.7.7.7", "1.1.1.1, 203.0.113.7"}, "203.0.113.7"},
		{"single line with several entries", []string{"6.6.6.6, 7.7.7.7, 203.0.113.7"}, "203.0.113.7"},
		{"trailing space is trimmed", []string{"6.6.6.6,  203.0.113.7 "}, "203.0.113.7"},
		{"empty header falls back", []string{""}, "10.0.0.9"},
		{"empty last element falls back", []string{"6.6.6.6,"}, "10.0.0.9"},
		{"malformed last element falls back", []string{"6.6.6.6, nope"}, "10.0.0.9"},
		{"absent header falls back", nil, "10.0.0.9"},
	}
	for _, c := range cases {
		req := httptest.NewRequest("GET", "/", nil)
		req.RemoteAddr = "10.0.0.9:5555"
		for _, line := range c.lines {
			req.Header.Add("X-Forwarded-For", line)
		}
		if got := ClientIP(req, true); got != c.want {
			t.Errorf("%s: got %q want %q", c.name, got, c.want)
		}
	}
}
