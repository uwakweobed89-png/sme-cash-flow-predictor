// internal/providersync/handler_test.go
package providersync_test

import (
	"context"
	"errors"
	"fmt"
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

// scripted returns a fixed page for every cursor.
type scripted struct {
	*fake.Fake
	page func(cursor string) provider.Page
}

func (s scripted) Fetch(_ context.Context, _, cursor string) (provider.Page, error) {
	return s.page(cursor), nil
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

// use swaps in a provider that returns scripted pages.
func (e *env) use(page func(cursor string) provider.Page) {
	e.handler = providersync.NewHandler(e.pool, provider.NewRegistry(scripted{Fake: e.flaky.Fake, page: page}), e.led)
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

func (e *env) rows(t *testing.T) int { return e.count(t, `SELECT count(*) FROM transactions`) }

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
	if n := e.rows(t); n != 3 || before != after {
		t.Fatalf("rows=%d balance %d -> %d", n, before, after)
	}
}

func TestProviderErrorOnALaterPageKeepsEarlierPagesThenRecovers(t *testing.T) {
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
	if n := e.rows(t); n != 2 || e.cursor(t) != "" {
		t.Fatalf("rows=%d cursor=%q: page one is committed, the cursor stays on it", n, e.cursor(t))
	}
	e.flaky.failCursor.Store(nil)
	must(t, e.run(e.conn))
	if n := e.rows(t); n != 3 || e.cursor(t) != "p1" {
		t.Fatalf("after recovery rows=%d cursor=%q", n, e.cursor(t))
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
			if n := e.rows(t); n != 0 {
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

func TestOverTheCapKeepsEarlierPagesAndDiesPermanently(t *testing.T) {
	e := newEnv(t, twoPages())
	e.led.WithLimits(ledger.Limits{ImportsPerHour: 100, MaxTransactions: 2, MaxTransactionsPerUser: 1000})
	err := e.run(e.conn)
	if err == nil || !jobs.IsPermanent(err) {
		t.Fatalf("want a permanent failure, got %v", err)
	}
	if n := e.rows(t); n != 2 || e.cursor(t) != "" {
		t.Fatalf("rows=%d cursor=%q: page one fits and stays, page two is refused whole", n, e.cursor(t))
	}
}

func TestInvalidRowsAreSkippedNotFatal(t *testing.T) {
	bad := []provider.Transaction{
		{ExternalID: "zero", PostedOn: jan5, AmountKobo: 0, Narration: "CUSTOMER NAME SECRET"},
		{ExternalID: "nul" + string(rune(0)), PostedOn: jan5, AmountKobo: 5, Narration: "x"},
		{ExternalID: "old", PostedOn: time.Date(1999, 1, 1, 0, 0, 0, 0, time.UTC), AmountKobo: 5, Narration: "x"},
	}
	e := newEnv(t, []provider.Page{{Transactions: append([]provider.Transaction{tx("a", 5)}, bad...)}})
	must(t, e.run(e.conn))
	if n := e.rows(t); n != 1 {
		t.Fatalf("rows = %d, want only the valid one", n)
	}
	var after string
	must(t, e.pool.QueryRow(e.ctx, `SELECT after_state::text FROM audit_events WHERE action = 'sync_provider'`).Scan(&after))
	if !strings.Contains(after, `"rows_skipped": 3`) || strings.Contains(after, "SECRET") {
		t.Fatalf("audit after_state = %s", after)
	}
}

func TestAHistoryLongerThanOneRunIsBackfilledAcrossRuns(t *testing.T) {
	const total = 25
	e := newEnv(t, nil)
	e.use(func(cursor string) provider.Page {
		index := 0
		if cursor != "" {
			fmt.Sscanf(cursor, "p%d", &index)
		}
		page := provider.Page{Transactions: []provider.Transaction{tx(fmt.Sprintf("r%d", index), int64(index+1))}}
		if index+1 < total {
			page.NextCursor = fmt.Sprintf("p%d", index+1)
		}
		return page
	})
	must(t, e.run(e.conn))
	if n := e.rows(t); n != 20 || e.cursor(t) != "p19" {
		t.Fatalf("first run: rows=%d cursor=%q, want 20 and p19", n, e.cursor(t))
	}
	must(t, e.run(e.conn))
	if n := e.rows(t); n != total || e.cursor(t) != "p24" {
		t.Fatalf("second run: rows=%d cursor=%q, want %d and p24", n, e.cursor(t), total)
	}
}

func TestAnEndlessProviderStopsAtTheBound(t *testing.T) {
	e := newEnv(t, nil)
	e.use(func(string) provider.Page {
		return provider.Page{Transactions: []provider.Transaction{tx("x", 1)}, NextCursor: "more"}
	})
	must(t, e.run(e.conn))
	if n := e.rows(t); n != 1 || e.cursor(t) != "more" {
		t.Fatalf("rows=%d cursor=%q", n, e.cursor(t))
	}
}

func TestAnOversizedPageIsPermanentAndStoresNothing(t *testing.T) {
	e := newEnv(t, nil)
	e.use(func(string) provider.Page {
		page := provider.Page{}
		for i := 0; i < 1001; i++ {
			page.Transactions = append(page.Transactions, tx(fmt.Sprintf("r%d", i), 1))
		}
		return page
	})
	err := e.run(e.conn)
	if err == nil || !jobs.IsPermanent(err) || e.rows(t) != 0 {
		t.Fatalf("err=%v rows=%d", err, e.rows(t))
	}
}

func TestABadNextCursorIsPermanentAfterTheGoodPageCommits(t *testing.T) {
	for name, cursor := range map[string]string{
		"nul":       "a" + string(rune(0)) + "b",
		"bad utf8":  "a" + string([]byte{0xff}) + "b",
		"oversized": strings.Repeat("c", 501),
	} {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t, nil)
			e.use(func(string) provider.Page {
				return provider.Page{Transactions: []provider.Transaction{tx("x", 1)}, NextCursor: cursor}
			})
			err := e.run(e.conn)
			if err == nil || !jobs.IsPermanent(err) || e.rows(t) != 1 || e.cursor(t) != "" {
				t.Fatalf("err=%v rows=%d cursor=%q", err, e.rows(t), e.cursor(t))
			}
		})
	}
}

func TestAuditRowsHoldCountsAndNoNarration(t *testing.T) {
	e := newEnv(t, twoPages())
	must(t, e.run(e.conn))
	var inserted int
	must(t, e.pool.QueryRow(e.ctx, `
		SELECT COALESCE(sum((after_state->>'rows_inserted')::int), 0) FROM audit_events
		WHERE business_id = $1 AND action = 'sync_provider' AND result = 'allowed'`, e.biz).Scan(&inserted))
	var leaked int
	must(t, e.pool.QueryRow(e.ctx, `SELECT count(*) FROM audit_events WHERE after_state::text LIKE '%POS SETTLEMENT%'`).Scan(&leaked))
	if inserted != 3 || leaked != 0 {
		t.Fatalf("audited inserts %d (want 3), rows containing narration %d", inserted, leaked)
	}
}
