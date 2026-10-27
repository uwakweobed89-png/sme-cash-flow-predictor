// internal/charts/cashflow_test.go
package charts_test

import (
	"net/http"
	"testing"

	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/charts"
)

type wantPeriod struct {
	start             string
	inflow, out, nett int64
}

func checkPeriods(t *testing.T, got charts.CashFlow, want []wantPeriod) {
	t.Helper()
	if got.State != charts.StateOK || got.Currency != "NGN" || len(got.Periods) != len(want) {
		t.Fatalf("cash flow %+v, want %d periods in state ok", got, len(want))
	}
	for i, p := range got.Periods {
		w := want[i]
		if !p.Start.Equal(day(w.start)) || p.InflowKobo != w.inflow || p.OutflowKobo != w.out || p.NetKobo != w.nett {
			t.Errorf("period %d = %s in %d out %d net %d, want %s in %d out %d net %d",
				i, p.Start.Format("2006-01-02"), p.InflowKobo, p.OutflowKobo, p.NetKobo, w.start, w.inflow, w.out, w.nett)
		}
	}
}

func TestCashFlowWeekBucketsStartMonday(t *testing.T) {
	e := newEnv(t)
	a := e.account(t, e.biz, "A", 0)
	e.tx(t, e.biz, a, "2026-10-13", 5000)  // Tuesday, week of 12 Oct
	e.tx(t, e.biz, a, "2026-10-18", -2000) // Sunday, still the week of 12 Oct
	e.tx(t, e.biz, a, "2026-10-19", -3000) // Monday starts the week of 19 Oct
	e.tx(t, e.biz, a, "2026-10-25", 100)   // Sunday, week of 19 Oct
	e.tx(t, e.biz, a, "2026-10-26", 400)   // Monday, week of 26 Oct (asOf is Tuesday 27 Oct)
	e.tx(t, e.biz, a, "2026-10-28", 9999)  // after asOf: excluded

	got, err := e.svc.CashFlow(e.ctx, e.biz, "week", 4)
	if err != nil {
		t.Fatal(err)
	}
	checkPeriods(t, got, []wantPeriod{
		{"2026-10-05", 0, 0, 0}, // empty period inside the range appears with zeros
		{"2026-10-12", 5000, 2000, 3000},
		{"2026-10-19", 100, 3000, -2900},
		{"2026-10-26", 400, 0, 400},
	})
}

func TestCashFlowOutflowIsPositiveAndNetIsSigned(t *testing.T) {
	e := newEnv(t)
	a := e.account(t, e.biz, "A", 0)
	e.tx(t, e.biz, a, "2026-10-21", -8000)
	e.tx(t, e.biz, a, "2026-10-22", 3000)
	got, err := e.svc.CashFlow(e.ctx, e.biz, "week", 1)
	if err != nil {
		t.Fatal(err)
	}
	// 21 and 22 Oct are in the week of 19 Oct, but a one period window is the current week (26 Oct): zeros.
	checkPeriods(t, got, []wantPeriod{{"2026-10-26", 0, 0, 0}})

	got, err = e.svc.CashFlow(e.ctx, e.biz, "week", 2)
	if err != nil {
		t.Fatal(err)
	}
	checkPeriods(t, got, []wantPeriod{{"2026-10-19", 3000, 8000, -5000}, {"2026-10-26", 0, 0, 0}})
}

func TestCashFlowMonthBoundaries(t *testing.T) {
	e := newEnv(t)
	a := e.account(t, e.biz, "A", 0)
	e.tx(t, e.biz, a, "2026-07-31", 55)   // before the window
	e.tx(t, e.biz, a, "2026-08-31", 7)    // last day of August
	e.tx(t, e.biz, a, "2026-09-30", 100)  // last day of September
	e.tx(t, e.biz, a, "2026-10-01", -200) // first day of October
	e.tx(t, e.biz, a, "2026-10-27", 50)   // asOf
	e.tx(t, e.biz, a, "2026-10-28", 9999) // after asOf
	got, err := e.svc.CashFlow(e.ctx, e.biz, "month", 3)
	if err != nil {
		t.Fatal(err)
	}
	checkPeriods(t, got, []wantPeriod{
		{"2026-08-01", 7, 0, 7},
		{"2026-09-01", 100, 0, 100},
		{"2026-10-01", 50, 200, -150},
	})
}

func TestCashFlowEmptyAndSoftDeleted(t *testing.T) {
	e := newEnv(t)
	got, err := e.svc.CashFlow(e.ctx, e.biz, "month", 6)
	if err != nil || got.State != charts.StateEmpty || got.Currency != "NGN" || got.Periods == nil || len(got.Periods) != 0 {
		t.Fatalf("no transactions: %+v, %v; want empty state, non-nil empty periods", got, err)
	}
	gone := e.account(t, e.biz, "Gone", 0)
	e.tx(t, e.biz, gone, "2026-10-26", 100)
	if _, err := e.pool.Exec(e.ctx, `UPDATE financial_accounts SET deleted_at = now() WHERE id = $1`, gone); err != nil {
		t.Fatal(err)
	}
	if got, err := e.svc.CashFlow(e.ctx, e.biz, "month", 6); err != nil || got.State != charts.StateEmpty {
		t.Fatalf("only deleted accounts: %+v, %v; want empty", got, err)
	}
}

func TestCashFlowQueryValidation(t *testing.T) {
	e := newEnv(t)
	for _, query := range []string{"?period=day", "?period=Week", "?period=", "?periods=0", "?periods=25", "?periods=x", "?period=week&period=month", "?bogus=1"} {
		if rec := e.get(t, "/cash-flow"+query); rec.Code != http.StatusBadRequest {
			t.Errorf("GET cash-flow%s = %d %s, want 400", query, rec.Code, rec.Body.String())
		}
	}
	for _, query := range []string{"", "?period=month&periods=24", "?period=week&periods=1"} {
		if rec := e.get(t, "/cash-flow"+query); rec.Code != http.StatusOK {
			t.Errorf("GET cash-flow%s = %d %s, want 200", query, rec.Code, rec.Body.String())
		}
	}
}
