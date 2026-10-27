// internal/charts/cashposition_test.go
package charts_test

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/authn"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/authz"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/charts"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/db"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/forecastrun"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/testdb"
)

// today is a Wednesday, so asOf (yesterday UTC) is Tuesday 2026-10-27 and its week starts Monday 2026-10-26.
var today = time.Date(2026, 10, 28, 15, 30, 0, 0, time.UTC)

type env struct {
	svc  *charts.Service
	pool *pgxpool.Pool
	ctx  context.Context
	biz  uuid.UUID
	user uuid.UUID
}

func newEnv(t *testing.T) *env {
	t.Helper()
	dsn := testdb.Start(t)
	ctx := context.Background()
	if err := db.Migrate(ctx, dsn); err != nil {
		t.Fatal(err)
	}
	clock := func() time.Time { return today }
	pool, err := db.Connect(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	svc := charts.NewService(pool, forecastrun.NewService(pool).WithClock(clock)).WithClock(clock)
	e := &env{svc: svc, pool: pool, ctx: ctx}
	e.biz = e.newBusiness(t)
	e.user = uuid.New()
	if _, err := pool.Exec(ctx, `INSERT INTO memberships (user_id, business_id, role) VALUES ($1, $2, 'viewer')`, e.user, e.biz); err != nil {
		t.Fatal(err)
	}
	return e
}

func (e *env) newBusiness(t *testing.T) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	if err := e.pool.QueryRow(e.ctx, `INSERT INTO businesses (name, created_by) VALUES ('Shop', $1) RETURNING id`, uuid.New()).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func (e *env) account(t *testing.T, biz uuid.UUID, name string, opening int64) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	if err := e.pool.QueryRow(e.ctx, `
		INSERT INTO financial_accounts (business_id, name, kind, opening_balance_kobo, created_by)
		VALUES ($1, $2, 'bank', $3, $4) RETURNING id`, biz, name, opening, uuid.New()).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

var txCounter int

func (e *env) tx(t *testing.T, biz, account uuid.UUID, day string, amount int64) {
	t.Helper()
	txCounter++
	if _, err := e.pool.Exec(e.ctx, `
		INSERT INTO transactions (business_id, account_id, source, external_id, posted_on, amount_kobo, narration, category, category_rule, categorizer_version)
		VALUES ($1, $2, 'csv', 'c' || $3::int, $4::date, $5, 'seed', 'uncategorized', 'none', 1)`,
		biz, account, txCounter, day, amount); err != nil {
		t.Fatal(err)
	}
}

func day(s string) time.Time {
	d, err := time.Parse("2006-01-02", s)
	if err != nil {
		panic(err)
	}
	return d
}

func TestCashPositionEmptyBusinessIsEmptyState(t *testing.T) {
	e := newEnv(t)
	got, err := e.svc.CashPosition(e.ctx, e.biz, 30)
	if err != nil || got.State != charts.StateEmpty || got.Currency != "NGN" || got.Points == nil || len(got.Points) != 0 {
		t.Fatalf("no accounts: %+v, %v; want empty state with a non-nil empty slice", got, err)
	}
	// An account with an opening balance but no transactions is also empty, not a flat run of one value.
	e.account(t, e.biz, "Main", 500000)
	got, err = e.svc.CashPosition(e.ctx, e.biz, 30)
	if err != nil || got.State != charts.StateEmpty || len(got.Points) != 0 {
		t.Fatalf("account without transactions: %+v, %v; want empty state", got, err)
	}
}

// The expected values are fixture arithmetic: opening balances 100000 + 50000, then the transactions up to and
// including asOf (2026-10-27). This is the balance forecastrun's loadHistory gives for the same as_of.
func TestCashPositionLastPointEqualsLedgerBalance(t *testing.T) {
	e := newEnv(t)
	a := e.account(t, e.biz, "A", 100000)
	b := e.account(t, e.biz, "B", 50000)
	e.tx(t, e.biz, a, "2026-10-20", 20000)
	e.tx(t, e.biz, a, "2026-10-25", -5000)
	e.tx(t, e.biz, a, "2026-10-27", 1000)
	e.tx(t, e.biz, b, "2026-10-26", 7000)
	e.tx(t, e.biz, b, "2026-10-28", 999999) // after asOf: not in the series

	got, err := e.svc.CashPosition(e.ctx, e.biz, 7)
	if err != nil || got.State != charts.StateOK || got.Currency != "NGN" {
		t.Fatalf("cash position: %+v, %v", got, err)
	}
	wantBalances := []int64{170000, 170000, 170000, 170000, 165000, 172000, 173000}
	if len(got.Points) != len(wantBalances) {
		t.Fatalf("%d points, want %d: %+v", len(got.Points), len(wantBalances), got.Points)
	}
	for i, p := range got.Points {
		wantDay := day("2026-10-21").AddDate(0, 0, i)
		if !p.Day.Equal(wantDay) || p.BalanceKobo != wantBalances[i] {
			t.Errorf("point %d = %s %d, want %s %d", i, p.Day.Format("2006-01-02"), p.BalanceKobo, wantDay.Format("2006-01-02"), wantBalances[i])
		}
	}
}

func TestCashPositionExcludesSoftDeletedAccounts(t *testing.T) {
	e := newEnv(t)
	live := e.account(t, e.biz, "Live", 100000)
	gone := e.account(t, e.biz, "Gone", 777777)
	e.tx(t, e.biz, live, "2026-10-26", 1000)
	e.tx(t, e.biz, gone, "2026-10-26", 3333)
	if _, err := e.pool.Exec(e.ctx, `UPDATE financial_accounts SET deleted_at = now() WHERE id = $1`, gone); err != nil {
		t.Fatal(err)
	}
	got, err := e.svc.CashPosition(e.ctx, e.biz, 7)
	if err != nil || got.State != charts.StateOK {
		t.Fatalf("cash position: %+v, %v", got, err)
	}
	if last := got.Points[len(got.Points)-1].BalanceKobo; last != 101000 {
		t.Fatalf("last balance %d, want 101000 (soft-deleted account excluded)", last)
	}

	// A business whose only transactions sit on a deleted account has no live history: empty.
	solo := e.newBusiness(t)
	soloAcct := e.account(t, solo, "Only", 5)
	e.tx(t, solo, soloAcct, "2026-10-26", 10)
	if _, err := e.pool.Exec(e.ctx, `UPDATE financial_accounts SET deleted_at = now() WHERE id = $1`, soloAcct); err != nil {
		t.Fatal(err)
	}
	if got, err := e.svc.CashPosition(e.ctx, solo, 7); err != nil || got.State != charts.StateEmpty {
		t.Fatalf("only deleted accounts: %+v, %v; want empty", got, err)
	}
}

func TestCashPositionIsScopedToTheBusiness(t *testing.T) {
	e := newEnv(t)
	mine := e.account(t, e.biz, "Mine", 1000)
	e.tx(t, e.biz, mine, "2026-10-26", 100)
	other := e.newBusiness(t)
	theirs := e.account(t, other, "Theirs", 900000)
	e.tx(t, other, theirs, "2026-10-26", 900)
	got, err := e.svc.CashPosition(e.ctx, e.biz, 7)
	if err != nil || got.Points[len(got.Points)-1].BalanceKobo != 1100 {
		t.Fatalf("cash position %+v, %v; want 1100 from this business only", got, err)
	}
}

type fixedRole struct{ role authz.Role }

func (f fixedRole) RoleFor(context.Context, uuid.UUID, uuid.UUID) (authz.Role, error) {
	return f.role, nil
}

type nopAudit struct{}

func (nopAudit) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	return pgconn.CommandTag{}, nil
}

func (e *env) get(t *testing.T, path string) *httptest.ResponseRecorder {
	t.Helper()
	router := chi.NewRouter()
	router.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(w, r.WithContext(authn.WithUserID(r.Context(), e.user)))
		})
	})
	router.Route("/businesses/{business_id}/charts", charts.Routes(e.svc, fixedRole{authz.RoleViewer}, nopAudit{},
		slog.New(slog.NewTextHandler(io.Discard, nil)), nil))
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest("GET", "/businesses/"+e.biz.String()+"/charts"+path, nil))
	return rec
}

func TestCashPositionDaysBounds(t *testing.T) {
	e := newEnv(t)
	for _, query := range []string{"?days=6", "?days=366", "?days=0", "?days=-1", "?days=abc", "?days=", "?days=30&days=40", "?days=30&bogus=1"} {
		rec := e.get(t, "/cash-position"+query)
		var env struct {
			Error struct {
				Code string `json:"code"`
			} `json:"error"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil || rec.Code != http.StatusBadRequest || env.Error.Code != "invalid_request" {
			t.Errorf("GET cash-position%s = %d %s, want 400 invalid_request", query, rec.Code, rec.Body.String())
		}
	}
	for _, query := range []string{"", "?days=7", "?days=365"} {
		if rec := e.get(t, "/cash-position"+query); rec.Code != http.StatusOK {
			t.Errorf("GET cash-position%s = %d %s, want 200", query, rec.Code, rec.Body.String())
		}
	}
}
