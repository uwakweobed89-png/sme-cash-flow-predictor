// internal/webhook/handler_test.go
package webhook_test

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/time/rate"

	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/db"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/jobs"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/ledger"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/provider"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/provider/fake"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/providersync"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/ratelimit"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/testdb"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/webhook"
)

var secret = []byte("test-secret-not-real")

type env struct {
	pool    *pgxpool.Pool
	queue   *jobs.Queue
	reg     *provider.Registry
	router  http.Handler
	conn    uuid.UUID
	biz     uuid.UUID
	failed  *ratelimit.Limiter
	ctx     context.Context
	handler http.Handler
}

func newEnv(t *testing.T, burst int) *env { return newEnvWith(t, burst, 0) }

// newEnvWith sets the failed-verification burst and the per-provider deliveries per minute (0 = default).
func newEnvWith(t *testing.T, burst, perProvider int) *env {
	t.Helper()
	dsn := testdb.Start(t)
	ctx := context.Background()
	if err := db.Migrate(ctx, dsn); err != nil {
		t.Fatal(err)
	}
	pool, err := db.Connect(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	e := &env{pool: pool, queue: jobs.NewQueue(pool), ctx: ctx}
	jan5 := time.Date(2026, 1, 5, 0, 0, 0, 0, time.UTC)
	e.reg = provider.NewRegistry(fake.New(secret, map[string][]provider.Page{"acc-1": {
		{Transactions: []provider.Transaction{
			{ExternalID: "a", PostedOn: jan5, AmountKobo: 500000, Narration: "POS SETTLEMENT a"},
			{ExternalID: "b", PostedOn: jan5, AmountKobo: -4500000, Narration: "NIP TRANSFER b"},
		}},
	}}))
	e.failed = ratelimit.New(rate.Every(time.Hour), burst)
	h := webhook.New(webhook.Deps{Registry: e.reg, Queue: e.queue, Pool: pool, Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), DeliveriesPerMinute: perProvider},
		e.failed, func(*http.Request) string { return "ip:test" })
	r := chi.NewRouter()
	r.Post("/webhooks/{provider}", h.ServeHTTP)
	e.router = r

	owner := uuid.New()
	var acct uuid.UUID
	must(t, pool.QueryRow(ctx, `INSERT INTO businesses (name, created_by) VALUES ('Shop', $1) RETURNING id`, owner).Scan(&e.biz))
	must(t, pool.QueryRow(ctx, `INSERT INTO financial_accounts (business_id, name, kind, created_by) VALUES ($1, 'Main', 'bank', $2) RETURNING id`, e.biz, owner).Scan(&acct))
	must(t, pool.QueryRow(ctx, `
		INSERT INTO provider_connections (business_id, account_id, provider, external_ref, created_by)
		VALUES ($1, $2, 'fake', 'acc-1', $3) RETURNING id`, e.biz, acct, owner).Scan(&e.conn))
	return e
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func (e *env) count(t *testing.T, query string, args ...any) int {
	t.Helper()
	var n int
	must(t, e.pool.QueryRow(e.ctx, query, args...).Scan(&n))
	return n
}

func body(connection string, ts time.Time) []byte {
	return []byte(`{"connection_id":"` + connection + `","window_start":"2026-10-22T00:00:00Z","window_end":"2026-10-23T00:00:00Z","timestamp":"` + ts.UTC().Format(time.RFC3339) + `"}`)
}

func (e *env) post(name string, b []byte, signature string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/webhooks/"+name, strings.NewReader(string(b)))
	if signature != "" {
		req.Header.Set(fake.SignatureHeader, signature)
	}
	rec := httptest.NewRecorder()
	e.router.ServeHTTP(rec, req)
	return rec
}

func (e *env) signed(b []byte) *httptest.ResponseRecorder { return e.post("fake", b, fake.Sign(secret, b)) }

func noRequestID(s string) string {
	if i := strings.Index(s, `"request_id"`); i >= 0 {
		return s[:i]
	}
	return s
}

func TestBadSignatureStaleAndMalformedAreIdenticalResponses(t *testing.T) {
	e := newEnv(t, 100)
	good := body(e.conn.String(), time.Now())
	stale := body(e.conn.String(), time.Now().Add(-10*time.Minute))
	responses := map[string]*httptest.ResponseRecorder{
		"wrong signature": e.post("fake", good, fake.Sign([]byte("other"), good)),
		"no signature":    e.post("fake", good, ""),
		"stale":           e.signed(stale),
		"malformed json":  e.signed([]byte(`{not json`)),
		"over the limit":  e.signed([]byte(`{"pad":"` + strings.Repeat("a", 70*1024) + `"}`)),
	}
	var want string
	for name, rec := range responses {
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("%s = %d, want 401", name, rec.Code)
		}
		if want == "" {
			want = noRequestID(rec.Body.String())
		}
		if got := noRequestID(rec.Body.String()); got != want {
			t.Errorf("%s body %q differs from %q", name, got, want)
		}
	}
	if n := e.count(t, `SELECT count(*) FROM jobs`); n != 0 {
		t.Fatalf("rejected webhooks enqueued %d jobs", n)
	}
}

func TestUnknownConnectionLooksLikeAKnownOne(t *testing.T) {
	e := newEnv(t, 100)
	known := e.signed(body(e.conn.String(), time.Now()))
	unknown := e.signed(body(uuid.NewString(), time.Now()))
	if known.Code != http.StatusAccepted || unknown.Code != http.StatusAccepted ||
		noRequestID(known.Body.String()) != noRequestID(unknown.Body.String()) {
		t.Fatalf("known %d %s, unknown %d %s", known.Code, known.Body, unknown.Code, unknown.Body)
	}
	if n := e.count(t, `SELECT count(*) FROM jobs`); n != 1 {
		t.Fatalf("jobs = %d, want 1 (only the known connection)", n)
	}
}

func TestUnknownProviderIs404AndEnqueuesNothing(t *testing.T) {
	e := newEnv(t, 100)
	b := body(e.conn.String(), time.Now())
	if rec := e.post("mono", b, fake.Sign(secret, b)); rec.Code != http.StatusNotFound {
		t.Fatalf("unknown provider = %d", rec.Code)
	}
	if n := e.count(t, `SELECT count(*) FROM jobs`); n != 0 {
		t.Fatalf("jobs = %d", n)
	}
}

func TestDuplicateWebhookEnqueuesOneJobAndOneSetOfTransactions(t *testing.T) {
	e := newEnv(t, 100)
	now := time.Now()
	for i, ts := range []time.Time{now, now, now.Add(30 * time.Second)} { // the last is a re-signed replay of the same window
		if rec := e.signed(body(e.conn.String(), ts)); rec.Code != http.StatusAccepted {
			t.Fatalf("delivery %d = %d %s", i, rec.Code, rec.Body)
		}
	}
	if n := e.count(t, `SELECT count(*) FROM jobs`); n != 1 {
		t.Fatalf("jobs = %d, want 1", n)
	}

	spec := providersync.Spec
	spec.Handler = providersync.NewHandler(e.pool, e.reg, ledger.NewService(e.pool))
	worker := jobs.NewWorker(e.queue, map[string]jobs.Spec{providersync.JobType: spec}, slog.New(slog.NewTextHandler(io.Discard, nil))).
		WithTiming(10*time.Millisecond, time.Second, time.Second, 100*time.Millisecond)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { defer close(done); _ = worker.Run(ctx) }()
	t.Cleanup(func() { cancel(); <-done })

	deadline := time.Now().Add(15 * time.Second)
	for e.count(t, `SELECT count(*) FROM jobs WHERE status = 'done'`) == 0 {
		if time.Now().After(deadline) {
			t.Fatal("job never finished")
		}
		time.Sleep(20 * time.Millisecond)
	}
	if n := e.count(t, `SELECT count(*) FROM transactions WHERE business_id = $1`, e.biz); n != 2 {
		t.Fatalf("transactions = %d, want 2", n)
	}
	var balance int64
	must(t, e.pool.QueryRow(e.ctx, `SELECT sum(amount_kobo) FROM transactions`).Scan(&balance))

	// A replay after the job finished enqueues nothing new and leaves the balance alone.
	if rec := e.signed(body(e.conn.String(), now)); rec.Code != http.StatusAccepted {
		t.Fatalf("late replay = %d", rec.Code)
	}
	time.Sleep(200 * time.Millisecond)
	var after int64
	must(t, e.pool.QueryRow(e.ctx, `SELECT sum(amount_kobo) FROM transactions`).Scan(&after))
	if n := e.count(t, `SELECT count(*) FROM jobs`); n != 1 || after != balance || balance != -4000000 {
		t.Fatalf("jobs=%d balance %d -> %d", n, balance, after)
	}
}

func TestFailedVerificationsAreRateLimitedButValidOnesAreNot(t *testing.T) {
	e := newEnv(t, 3)
	b := body(e.conn.String(), time.Now())
	for i := 0; i < 3; i++ {
		if rec := e.post("fake", b, "00"); rec.Code != http.StatusUnauthorized {
			t.Fatalf("bad delivery %d = %d", i, rec.Code)
		}
	}
	if rec := e.post("fake", b, "00"); rec.Code != http.StatusTooManyRequests {
		t.Fatalf("after the burst = %d, want 429", rec.Code)
	}
	// Garbage from the same address must not block a correctly signed delivery.
	if rec := e.signed(b); rec.Code != http.StatusAccepted {
		t.Fatalf("a valid delivery was blocked: %d", rec.Code)
	}
}

func TestValidDeliveriesAreCappedPerProvider(t *testing.T) {
	e := newEnvWith(t, 100, 3)
	for i := 0; i < 3; i++ {
		if rec := e.signed(body(e.conn.String(), time.Now())); rec.Code != http.StatusAccepted {
			t.Fatalf("delivery %d = %d", i, rec.Code)
		}
	}
	rec := e.signed(body(e.conn.String(), time.Now()))
	if rec.Code != http.StatusTooManyRequests || rec.Header().Get("Retry-After") == "" {
		t.Fatalf("a fourth delivery in the window = %d, want 429 with Retry-After", rec.Code)
	}
	// Failed verifications do not use the provider's delivery allowance.
	other := newEnvWith(t, 100, 3)
	for i := 0; i < 3; i++ {
		other.post("fake", body(other.conn.String(), time.Now()), "00")
	}
	if rec := other.signed(body(other.conn.String(), time.Now())); rec.Code != http.StatusAccepted {
		t.Fatalf("garbage consumed the delivery allowance: %d", rec.Code)
	}
}
