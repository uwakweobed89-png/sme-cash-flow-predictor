// Package ratelimit is a per-key token-bucket limiter with bounded memory.
package ratelimit

import (
	"container/list"
	"math"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/time/rate"

	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/httpx"
)

const (
	idleAfter         = 10 * time.Minute
	defaultMaxEntries = 100_000
	maxRetryAfter     = 60
	ipv6PrefixBits    = 64
)

type entry struct {
	key      string
	limiter  *rate.Limiter
	lastSeen time.Time
}

// Limiter keeps one token bucket per key. Memory is bounded two ways: buckets idle
// for idleAfter are dropped, and at maxEntries the least recently used bucket is
// evicted, so client-controlled keys cannot grow the map without limit.
type Limiter struct {
	mu         sync.Mutex
	rate       rate.Limit
	burst      int
	maxEntries int
	now        func() time.Time
	entries    map[string]*list.Element // value: *entry
	order      *list.List               // front = most recently used
}

func New(r rate.Limit, burst int) *Limiter {
	return &Limiter{
		rate:       r,
		burst:      burst,
		maxEntries: defaultMaxEntries,
		now:        time.Now,
		entries:    make(map[string]*list.Element),
		order:      list.New(),
	}
}

func (l *Limiter) size() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.entries)
}

func (l *Limiter) Allow(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()

	// The list is ordered by last use, so idle entries are always at the back.
	for back := l.order.Back(); back != nil; back = l.order.Back() {
		if now.Sub(back.Value.(*entry).lastSeen) <= idleAfter {
			break
		}
		l.remove(back)
	}

	elem, ok := l.entries[key]
	if ok {
		l.order.MoveToFront(elem)
	} else {
		for len(l.entries) >= l.maxEntries {
			l.remove(l.order.Back())
		}
		elem = l.order.PushFront(&entry{key: key, limiter: rate.NewLimiter(l.rate, l.burst)})
		l.entries[key] = elem
	}
	e := elem.Value.(*entry)
	e.lastSeen = now
	return e.limiter.AllowN(now, 1)
}

func (l *Limiter) remove(elem *list.Element) {
	delete(l.entries, elem.Value.(*entry).key)
	l.order.Remove(elem)
}

// retryAfterSeconds is the time for one token to refill, clamped to [1, 60].
func (l *Limiter) retryAfterSeconds() int {
	if l.rate <= 0 {
		return maxRetryAfter
	}
	secs := int(math.Ceil(1 / float64(l.rate)))
	return min(max(secs, 1), maxRetryAfter)
}

func (l *Limiter) reject(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Retry-After", strconv.Itoa(l.retryAfterSeconds()))
	httpx.WriteError(w, r, http.StatusTooManyRequests, "rate_limited", "Too many requests. Wait a moment and try again.")
}

// Middleware charges one token per request to the bucket named by keyFn.
func Middleware(l *Limiter, keyFn func(*http.Request) string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !l.Allow(keyFn(r)) {
				l.reject(w, r)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// ChargeOnDeny runs the inner middleware (authentication) and charges the keyFn
// bucket only when the inner middleware rejects the request instead of calling
// next. Requests that pass are never charged here, so a flood of bad credentials is
// limited per client while valid users sharing that client address are unaffected.
// A rejected request is answered with the inner response until the bucket is empty,
// then with 429.
func ChargeOnDeny(l *Limiter, keyFn func(*http.Request) string, inner func(http.Handler) http.Handler) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			passed := false
			// The inner middleware is handed a recorder, so next must use the real writer.
			gate := inner(http.HandlerFunc(func(_ http.ResponseWriter, req *http.Request) {
				passed = true
				next.ServeHTTP(w, req)
			}))
			rec := &recorder{header: make(http.Header), status: http.StatusOK}
			gate.ServeHTTP(rec, r)
			if passed {
				return
			}
			if !l.Allow(keyFn(r)) {
				l.reject(w, r)
				return
			}
			rec.replay(w)
		})
	}
}

type recorder struct {
	header http.Header
	status int
	body   []byte
}

func (c *recorder) Header() http.Header { return c.header }
func (c *recorder) WriteHeader(code int) {
	c.status = code
}
func (c *recorder) Write(b []byte) (int, error) {
	c.body = append(c.body, b...)
	return len(b), nil
}

func (c *recorder) replay(w http.ResponseWriter) {
	for k, v := range c.header {
		w.Header()[k] = v
	}
	w.WriteHeader(c.status)
	_, _ = w.Write(c.body)
}

// ClientIP returns the caller address used as a limiter key. By default only
// RemoteAddr is trusted, because X-Forwarded-For is client-controlled. Behind a
// trusted proxy it uses the last X-Forwarded-For entry (the one our own proxy
// appended); earlier entries are spoofable. An unparseable entry falls back to
// RemoteAddr. IPv6 addresses collapse to their /64 so one host cannot mint
// unlimited buckets from its address block.
func ClientIP(r *http.Request, trustProxy bool) string {
	if trustProxy {
		// A proxy may add its own X-Forwarded-For as a separate header line, so the
		// last element of the LAST line is the one our proxy wrote.
		if lines := r.Header.Values("X-Forwarded-For"); len(lines) > 0 {
			parts := strings.Split(lines[len(lines)-1], ",")
			if addr, err := netip.ParseAddr(strings.TrimSpace(parts[len(parts)-1])); err == nil {
				return normalize(addr)
			}
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	if addr, err := netip.ParseAddr(host); err == nil {
		return normalize(addr)
	}
	return host
}

func normalize(addr netip.Addr) string {
	addr = addr.WithZone("").Unmap()
	if addr.Is6() {
		return netip.PrefixFrom(addr, ipv6PrefixBits).Masked().Addr().String()
	}
	return addr.String()
}
