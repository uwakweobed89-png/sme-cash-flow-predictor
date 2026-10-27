// internal/demo/service_test.go
package demo_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/alerts"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/business"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/db"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/demo"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/forecastrun"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/ledger"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/testdb"
)

type env struct {
	pool       *pgxpool.Pool
	businesses *business.Service
	svc        *demo.Service
}

func newEnv(t *testing.T, limits *ledger.Limits) *env {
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
	businesses := business.NewService(pool)
	ledgerSvc := ledger.NewService(pool)
	if limits != nil {
		ledgerSvc = ledgerSvc.WithLimits(*limits)
	}
	forecasts := forecastrun.NewService(pool).WithClock(func() time.Time { return fixedNow })
	svc := demo.NewService(pool, businesses, ledgerSvc, forecasts, alerts.NewService(pool)).
		WithClock(func() time.Time { return fixedNow })
	return &env{pool: pool, businesses: businesses, svc: svc}
}

func (e *env) count(t *testing.T, query string, args ...any) int {
	t.Helper()
	var n int
	if err := e.pool.QueryRow(context.Background(), query, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestCreateBuildsOwnerBusinessAccountAndRows(t *testing.T) {
	e := newEnv(t, nil)
	ctx, user := context.Background(), uuid.New()
	biz, created, err := e.svc.Create(ctx, user, "req-demo")
	if err != nil || !created {
		t.Fatalf("Create = %+v, created %v, err %v", biz, created, err)
	}
	if biz.Name != demo.BusinessName || biz.OperatingReserveKobo != demo.OperatingReserveKobo {
		t.Errorf("business %+v, want name %q and reserve %d", biz, demo.BusinessName, demo.OperatingReserveKobo)
	}
	if n := e.count(t, `SELECT count(*) FROM businesses WHERE id = $1 AND is_demo AND created_by = $2 AND deleted_at IS NULL`, biz.ID, user); n != 1 {
		t.Errorf("demo business rows %d, want 1", n)
	}
	if n := e.count(t, `SELECT count(*) FROM memberships WHERE business_id = $1 AND user_id = $2 AND role = 'owner'`, biz.ID, user); n != 1 {
		t.Errorf("owner memberships %d, want 1", n)
	}
	if n := e.count(t, `SELECT count(*) FROM financial_accounts WHERE business_id = $1 AND opening_balance_kobo = $2`, biz.ID, demo.OpeningBalanceKobo); n != 1 {
		t.Errorf("accounts %d, want 1 with the demo opening balance", n)
	}
	want := len(demo.Rows(demo.Seed, fixedNow, demo.HistoryDays))
	if n := e.count(t, `SELECT count(*) FROM transactions WHERE business_id = $1 AND source = 'provider'`, biz.ID); n != want {
		t.Errorf("transactions %d, want %d", n, want)
	}
	if n := e.count(t, `SELECT count(DISTINCT category) FROM transactions WHERE business_id = $1`, biz.ID); n < 5 {
		t.Errorf("distinct categories %d, want at least 5", n)
	}
	for _, action := range []string{"create_business", "create_demo_business"} {
		if n := e.count(t, `SELECT count(*) FROM audit_events WHERE business_id = $1 AND user_id = $2 AND action = $3 AND result = 'allowed'`, biz.ID, user, action); n != 1 {
			t.Errorf("audit rows for %s = %d, want 1", action, n)
		}
	}
}

func TestCreateIsAtomicWhenRowInsertFails(t *testing.T) {
	e := newEnv(t, &ledger.Limits{MaxTransactions: 10})
	ctx, user := context.Background(), uuid.New()
	if _, _, err := e.svc.Create(ctx, user, "req-demo"); err == nil {
		t.Fatal("Create succeeded although the row cap is 10")
	}
	for name, query := range map[string]string{
		"businesses":         `SELECT count(*) FROM businesses`,
		"memberships":        `SELECT count(*) FROM memberships`,
		"financial accounts": `SELECT count(*) FROM financial_accounts`,
		"transactions":       `SELECT count(*) FROM transactions`,
		"audit events":       `SELECT count(*) FROM audit_events`,
	} {
		if n := e.count(t, query); n != 0 {
			t.Errorf("%s left behind after a failed create: %d", name, n)
		}
	}
}

func TestSecondCallReturnsTheSameBusiness200(t *testing.T) {
	e := newEnv(t, nil)
	ctx, user := context.Background(), uuid.New()
	first, created, err := e.svc.Create(ctx, user, "req-1")
	if err != nil || !created {
		t.Fatalf("first = %v created %v", err, created)
	}
	rows := e.count(t, `SELECT count(*) FROM transactions`)
	audits := e.count(t, `SELECT count(*) FROM audit_events`)
	second, created, err := e.svc.Create(ctx, user, "req-2")
	if err != nil || created || second.ID != first.ID {
		t.Fatalf("second = %+v created %v err %v, want the first business and created=false", second, created, err)
	}
	if e.count(t, `SELECT count(*) FROM businesses`) != 1 || e.count(t, `SELECT count(*) FROM transactions`) != rows || e.count(t, `SELECT count(*) FROM audit_events`) != audits {
		t.Error("the repeat call wrote data")
	}
}

func TestConcurrentCallsCreateExactlyOne(t *testing.T) {
	e := newEnv(t, nil)
	ctx, user := context.Background(), uuid.New()
	const callers = 8
	type result struct {
		id      uuid.UUID
		created bool
		err     error
	}
	results := make([]result, callers)
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := range results {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			biz, created, err := e.svc.Create(ctx, user, "req-race")
			results[i] = result{biz.ID, created, err}
		}()
	}
	close(start)
	wg.Wait()
	createdCount := 0
	for i, r := range results {
		if r.err != nil {
			t.Fatalf("caller %d: %v", i, r.err)
		}
		if r.created {
			createdCount++
		}
		if r.id != results[0].id {
			t.Errorf("caller %d got business %s, caller 0 got %s", i, r.id, results[0].id)
		}
	}
	if createdCount != 1 {
		t.Errorf("%d callers reported created, want exactly 1", createdCount)
	}
	if n := e.count(t, `SELECT count(*) FROM businesses WHERE created_by = $1 AND is_demo`, user); n != 1 {
		t.Errorf("demo businesses %d, want 1", n)
	}
	want := len(demo.Rows(demo.Seed, fixedNow, demo.HistoryDays))
	if n := e.count(t, `SELECT count(*) FROM transactions`); n != want {
		t.Errorf("transactions %d, want %d (rows from the losing callers must roll back)", n, want)
	}
}

func TestDemoProducesStoredRunAndOneOpenAlert(t *testing.T) {
	e := newEnv(t, nil)
	biz, created, err := e.svc.Create(context.Background(), uuid.New(), "req-demo")
	if err != nil || !created {
		t.Fatalf("Create = %v created %v", err, created)
	}
	if n := e.count(t, `SELECT count(*) FROM forecast_runs WHERE business_id = $1 AND horizon_days = 30`, biz.ID); n != 1 {
		t.Errorf("30 day runs %d, want 1", n)
	}
	if n := e.count(t, `SELECT count(*) FROM alerts WHERE business_id = $1 AND kind = 'low_balance' AND status = 'open'`, biz.ID); n != 1 {
		t.Errorf("open low_balance alerts %d, want 1", n)
	}
	if n := e.count(t, `SELECT count(*) FROM alerts WHERE business_id = $1`, biz.ID); n != 1 {
		t.Errorf("alerts %d, want exactly 1", n)
	}
}

func TestDemoCountsTowardBusinessCap(t *testing.T) {
	e := newEnv(t, nil)
	ctx, user := context.Background(), uuid.New()
	for i := 0; i < business.MaxBusinessesPerUser-1; i++ {
		if _, err := e.businesses.Create(ctx, user, "req", "Shop"); err != nil {
			t.Fatal(err)
		}
	}
	demoBiz, created, err := e.svc.Create(ctx, user, "req-demo")
	if err != nil || !created {
		t.Fatalf("demo as the 10th business = %v created %v", err, created)
	}
	if _, err := e.businesses.Create(ctx, user, "req", "One too many"); !errors.Is(err, business.ErrBusinessLimit) {
		t.Fatalf("11th business = %v, want ErrBusinessLimit", err)
	}
	again, created, err := e.svc.Create(ctx, user, "req-demo-2")
	if err != nil || created || again.ID != demoBiz.ID {
		t.Fatalf("second demo call at the cap = %+v created %v err %v, want the existing demo business", again, created, err)
	}

	full := uuid.New()
	for i := 0; i < business.MaxBusinessesPerUser; i++ {
		if _, err := e.businesses.Create(ctx, full, "req", "Shop"); err != nil {
			t.Fatal(err)
		}
	}
	if _, _, err := e.svc.Create(ctx, full, "req-demo"); !errors.Is(err, business.ErrBusinessLimit) {
		t.Fatalf("demo for a user at the cap = %v, want ErrBusinessLimit", err)
	}
	if n := e.count(t, `SELECT count(*) FROM businesses WHERE created_by = $1`, full); n != business.MaxBusinessesPerUser {
		t.Errorf("businesses after refused demo %d, want %d", n, business.MaxBusinessesPerUser)
	}
}
