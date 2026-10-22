// internal/providersync/handler_test.go
package providersync_test

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/connections"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/db"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/jobs"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/ledger"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/provider"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/provider/fake"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/providersync"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/testdb"
)

var jan5 = time.Date(2026, 1, 5, 0, 0, 0, 0, time.UTC)

func tx(id string, kobo int64) provider.Transaction {
	return provider.Transaction{ExternalID: id, PostedOn: jan5, AmountKobo: kobo, Narration: "POS SETTLEMENT " + id}
}

// flaky wraps the fake provider and can fail Fetch for one cursor.
type flaky struct {
	*fake.Fake
	failCursor atomic.Pointer[string]
}

func (f *flaky) Fetch(ctx context.Context, ref, cursor string) (provider.Page, error) {
	if fc := f.failCursor.Load(); fc != nil && *fc == cursor {
		return provider.Page{}, errors.New("provider says: secret-token-abc rejected")
	}
	return f.Fake.Fetch(ctx, ref, cursor)
}

func (f *flaky) VerifyWebhook(http.Header, []byte, time.Time) (provider.Event, error) {
	return provider.Event{}, provider.ErrBadSignature
}

// endless never stops paginating.
type endless struct{ *fake.Fake }

func (endless) Fetch(context.Context, string, string) (provider.Page, error) {
	return provider.Page{Transactions: []provider.Transaction{tx("x", 1)}, NextCursor: "more"}, nil
}

type env struct {
	pool    *pgxpool.Pool
	led     *ledger.Service
	ctx     context.Context
	biz     uuid.UUID
	acct    uuid.UUID
	conn    uuid.UUID
	flaky   *flaky
	handler jobs.Handler
}

func newEnv(t *testing.T, pages []provider.Page) *env {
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
	e := &env{pool: pool, led: ledger.NewService(pool), ctx: ctx}
	e.flaky = &flaky{Fake: fake.New([]byte("test-secret-not-real"), map[string][]provider.Page{"acc-1": pages})}
	e.handler = providersync.NewHandler(pool, provider.NewRegistry(e.flaky), e.led)
	owner := uuid.New()
	must(t, pool.QueryRow(ctx, `INSERT INTO businesses (name, created_by) VALUES ('Shop', $1) RETURNING id`, owner).Scan(&e.biz))
	must(t, pool.QueryRow(ctx, `
		INSERT INTO financial_accounts (business_id, name, kind, created_by) VALUES ($1, 'Main', 'bank', $2) RETURNING id`,
		e.biz, owner).Scan(&e.acct))
	must(t, pool.QueryRow(ctx, `
		INSERT INTO provider_connections (business_id, account_id, provider, external_ref, created_by)
		VALUES ($1, $2, 'fake', 'acc-1', $3) RETURNING id`, e.biz, e.acct, owner).Scan(&e.conn))
	return e
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func (e *env) run(connID uuid.UUID) error {
	payload, _ := connections.NewSyncJob(connID, jan5, jan5.Add(24*time.Hour))
	return e.handler(e.ctx, jobs.Job{ID: uuid.New(), Type: providersync.JobType, Payload: payload})
}

func (e *env) count(t *testing.T, query string, args ...any) int {
	t.Helper()
	var n int
	must(t, e.pool.QueryRow(e.ctx, query, args...).Scan(&n))
	return n
}

func (e *env) cursor(t *testing.T) string {
	t.Helper()
	var c string
	must(t, e.pool.QueryRow(e.ctx, `SELECT cursor FROM provider_connections WHERE id = $1`, e.conn).Scan(&c))
	return c
}

func twoPages() []provider.Page {
	return []provider.Page{
		{Transactions: []provider.Transaction{tx("a", 500000), tx("b", -4500000)}},
		{Transactions: []provider.Transaction{tx("c", 120000)}},
	}
}

func TestFirstRunInsertsEverythingAndStoresTheCursor(t *testing.T) {
	e := newEnv(t, twoPages())
	must(t, e.run(e.conn))
	if n := e.count(t, `SELECT count(*) FROM transactions WHERE business_id = $1 AND source = 'provider'`, e.biz); n != 3 {
		t.Fatalf("rows = %d, want 3", n)
	}
	if c := e.cursor(t); c != "p1" {
		t.Fatalf("cursor %q, want p1 (the last page read)", c)
	}
}

func TestRunningTheSamePayloadAgainInsertsNothing(t *testing.T) {
	e := newEnv(t, twoPages())
	must(t, e.run(e.conn))
	var before int64
	must(t, e.pool.QueryRow(e.ctx, `SELECT sum(amount_kobo) FROM transactions`).Scan(&before))
	must(t, e.run(e.conn))
	var after int64
	must(t, e.pool.QueryRow(e.ctx, `SELECT sum(amount_kobo) FROM transactions`).Scan(&after))
	if n := e.count(t, `SELECT count(*) FROM transactions`); n != 3 || before != after {
		t.Fatalf("rows=%d balance %d -> %d", n, before, after)
	}
}

func TestProviderErrorOnALaterPageStoresNothingThenRecovers(t *testing.T) {
	e := newEnv(t, twoPages())
	second := "p1"
	e.flaky.failCursor.Store(&second)
	err := e.run(e.conn)
	if err == nil || jobs.IsPermanent(err) {
		t.Fatalf("a provider error must be retryable, got %v", err)
	}
	if strings.Contains(err.Error(), "secret-token-abc") {
		t.Fatalf("provider text leaked into the error: %v", err)
	}
	if n := e.count(t, `SELECT count(*) FROM transactions`); n != 0 || e.cursor(t) != "" {
		t.Fatalf("rows=%d cursor=%q: a failed run must change nothing", n, e.cursor(t))
	}
	e.flaky.failCursor.Store(nil)
	must(t, e.run(e.conn))
	if n := e.count(t, `SELECT count(*) FROM transactions`); n != 3 {
		t.Fatalf("rows = %d after recovery", n)
	}
}

func TestUnusableConnectionsFailPermanentlyAndWriteNothing(t *testing.T) {
	setups := map[string]string{
		"connection deleted":  `UPDATE provider_connections SET deleted_at = now()`,
		"connection disabled": `UPDATE provider_connections SET status = 'disabled'`,
		"account deleted":     `UPDATE financial_accounts SET deleted_at = now()`,
		"business deleted":    `UPDATE businesses SET deleted_at = now()`,
	}
	for name, sql := range setups {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t, twoPages())
			must(t, func() error { _, err := e.pool.Exec(e.ctx, sql); return err }())
			err := e.run(e.conn)
			if err == nil || !jobs.IsPermanent(err) {
				t.Fatalf("want a permanent failure, got %v", err)
			}
			if n := e.count(t, `SELECT count(*) FROM transactions`); n != 0 {
				t.Fatalf("rows = %d", n)
			}
		})
	}
	t.Run("unknown connection", func(t *testing.T) {
		e := newEnv(t, twoPages())
		if err := e.run(uuid.New()); err == nil || !jobs.IsPermanent(err) {
			t.Fatalf("want a permanent failure, got %v", err)
		}
	})
	t.Run("malformed payload", func(t *testing.T) {
		e := newEnv(t, twoPages())
		err := e.handler(e.ctx, jobs.Job{ID: uuid.New(), Payload: []byte(`{"connection_id":"x","extra":1}`)})
		if err == nil || !jobs.IsPermanent(err) {
			t.Fatalf("want a permanent failure, got %v", err)
		}
	})
}

func TestOverTheCapIsPermanentAndAdvancesNothing(t *testing.T) {
	e := newEnv(t, twoPages())
	e.led.WithLimits(ledger.Limits{ImportsPerHour: 100, MaxTransactions: 2, MaxTransactionsPerUser: 1000})
	err := e.run(e.conn)
	if err == nil || !jobs.IsPermanent(err) {
		t.Fatalf("want a permanent failure, got %v", err)
	}
	if n := e.count(t, `SELECT count(*) FROM transactions`); n != 0 || e.cursor(t) != "" {
		t.Fatalf("rows=%d cursor=%q", n, e.cursor(t))
	}
}

func TestInvalidProviderRowIsPermanentAndLeaksNoText(t *testing.T) {
	bad := provider.Transaction{ExternalID: "bad", PostedOn: jan5, AmountKobo: 0, Narration: "CUSTOMER NAME SECRET"}
	e := newEnv(t, []provider.Page{{Transactions: []provider.Transaction{tx("a", 5), bad}}})
	err := e.run(e.conn)
	if err == nil || !jobs.IsPermanent(err) || strings.Contains(err.Error(), "SECRET") {
		t.Fatalf("got %v", err)
	}
	if n := e.count(t, `SELECT count(*) FROM transactions`); n != 0 {
		t.Fatalf("rows = %d", n)
	}
}

func TestEndlessPaginationStopsAtTheBound(t *testing.T) {
	e := newEnv(t, twoPages())
	e.handler = providersync.NewHandler(e.pool, provider.NewRegistry(endless{e.flaky.Fake}), e.led)
	err := e.run(e.conn)
	if err == nil || !jobs.IsPermanent(err) {
		t.Fatalf("want a permanent failure, got %v", err)
	}
	if n := e.count(t, `SELECT count(*) FROM transactions`); n != 0 {
		t.Fatalf("rows = %d", n)
	}
}

func TestAuditRowHoldsCountsAndNoNarration(t *testing.T) {
	e := newEnv(t, twoPages())
	must(t, e.run(e.conn))
	var after string
	must(t, e.pool.QueryRow(e.ctx, `
		SELECT after_state::text FROM audit_events WHERE business_id = $1 AND action = 'sync_provider' AND result = 'allowed'`,
		e.biz).Scan(&after))
	if !strings.Contains(after, `"rows_inserted": 3`) || strings.Contains(after, "POS SETTLEMENT") {
		t.Fatalf("audit after_state = %s", after)
	}
}
