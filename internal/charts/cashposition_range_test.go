// internal/charts/cashposition_range_test.go
package charts_test

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/charts"
)

// "today" in these tests is 2026-10-28, so asOf (the last allowed day) is 2026-10-27.

func firstDayOf(t *testing.T, got charts.CashPosition) string {
	t.Helper()
	if got.FirstDay == nil {
		return "<nil>"
	}
	return *got.FirstDay
}

func TestCashPositionFirstDayIsTheEarliestLiveTransaction(t *testing.T) {
	e := newEnv(t)
	got, err := e.svc.CashPosition(e.ctx, e.biz, 30)
	if err != nil || got.FirstDay != nil {
		t.Fatalf("business with no transactions: first_day %s, %v; want nil", firstDayOf(t, got), err)
	}

	live := e.account(t, e.biz, "Live", 0)
	gone := e.account(t, e.biz, "Gone", 0)
	e.tx(t, e.biz, gone, "2019-01-05", 1000)
	e.tx(t, e.biz, live, "2022-03-10", 50000)
	e.tx(t, e.biz, live, "2026-10-01", 7000)
	if _, err := e.pool.Exec(e.ctx, `UPDATE financial_accounts SET deleted_at = now() WHERE id = $1`, gone); err != nil {
		t.Fatal(err)
	}
	other := e.newBusiness(t)
	otherAccount := e.account(t, other, "Other", 0)
	e.tx(t, other, otherAccount, "2015-06-01", 1)

	got, err = e.svc.CashPosition(e.ctx, e.biz, 30)
	if err != nil || firstDayOf(t, got) != "2022-03-10" {
		t.Fatalf("first_day = %s, %v; want 2022-03-10 (a deleted account and another business must not count)", firstDayOf(t, got), err)
	}
}

func TestCashPositionRangeReachesFourYearsBack(t *testing.T) {
	e := newEnv(t)
	a := e.account(t, e.biz, "Main", 100000)
	e.tx(t, e.biz, a, "2022-03-10", 50000)
	e.tx(t, e.biz, a, "2022-03-12", -20000)
	e.tx(t, e.biz, a, "2026-10-01", 9000)

	got, err := e.svc.CashPositionRange(e.ctx, e.biz, day("2022-03-08"), day("2022-03-14"))
	if err != nil || got.State != charts.StateOK || len(got.Points) != 7 {
		t.Fatalf("range: %+v, %v; want 7 points in the ok state", got, err)
	}
	// Opening 100000 is flat until the first transaction; each day then adds its net flow.
	want := []int64{100000, 100000, 150000, 150000, 130000, 130000, 130000}
	for i, point := range got.Points {
		if point.BalanceKobo != want[i] || !point.Day.Equal(day("2022-03-08").AddDate(0, 0, i)) {
			t.Errorf("point %d = %v %d, want %d on %s", i, point.Day, point.BalanceKobo, want[i],
				day("2022-03-08").AddDate(0, 0, i).Format("2006-01-02"))
		}
	}
	if firstDayOf(t, got) != "2022-03-10" {
		t.Errorf("first_day = %s, want 2022-03-10", firstDayOf(t, got))
	}
}

func TestCashPositionRangeBeforeAnyTransactionIsEmptyButNamesTheFirstDay(t *testing.T) {
	e := newEnv(t)
	a := e.account(t, e.biz, "Main", 100000)
	e.tx(t, e.biz, a, "2022-03-10", 50000)

	got, err := e.svc.CashPositionRange(e.ctx, e.biz, day("2021-01-01"), day("2021-01-31"))
	if err != nil || got.State != charts.StateEmpty || len(got.Points) != 0 || firstDayOf(t, got) != "2022-03-10" {
		t.Fatalf("window before the ledger: %+v, %v; want empty with first_day 2022-03-10", got, err)
	}
}

func TestCashPositionRangeIsScopedToTheBusiness(t *testing.T) {
	e := newEnv(t)
	a := e.account(t, e.biz, "Mine", 100000)
	e.tx(t, e.biz, a, "2022-03-10", 1000)
	other := e.newBusiness(t)
	b := e.account(t, other, "Theirs", 900000)
	e.tx(t, other, b, "2022-03-10", 5000)

	got, err := e.svc.CashPositionRange(e.ctx, e.biz, day("2022-03-10"), day("2022-03-10"))
	if err != nil || len(got.Points) != 1 || got.Points[0].BalanceKobo != 101000 {
		t.Fatalf("range for my business: %+v, %v; want 101000 and nothing from the other business", got, err)
	}
}

func TestCashPositionRangeLimits(t *testing.T) {
	e := newEnv(t)
	cases := []struct {
		name     string
		from, to string
		wantErr  bool
	}{
		{"one day", "2026-10-27", "2026-10-27", false},
		{"a year (366 points)", "2025-10-27", "2026-10-27", false},
		{"367 points", "2025-10-26", "2026-10-27", true},
		{"to is today (not yesterday)", "2026-10-01", "2026-10-28", true},
		{"to is tomorrow", "2026-10-01", "2026-10-29", true},
		{"from after to", "2026-10-10", "2026-10-09", true},
		{"before 2000", "1999-12-31", "2000-01-05", true},
		{"from 2000", "2000-01-01", "2000-01-31", false},
	}
	for _, tc := range cases {
		_, err := e.svc.CashPositionRange(e.ctx, e.biz, day(tc.from), day(tc.to))
		if tc.wantErr && err != charts.ErrInvalid {
			t.Errorf("%s: err = %v, want ErrInvalid", tc.name, err)
		}
		if !tc.wantErr && err != nil {
			t.Errorf("%s: err = %v, want nil", tc.name, err)
		}
	}
}

func TestCashPositionRangeQueryValidation(t *testing.T) {
	e := newEnv(t)
	bad := []string{
		"?from=2026-10-01",
		"?to=2026-10-27",
		"?from=2026-10-01&to=2026-10-27&days=30",
		"?from=2026-10-01&days=30",
		"?from=2026/10/01&to=2026-10-27",
		"?from=2026-10-01&to=27-10-2026",
		"?from=2026-13-01&to=2026-10-27",
		"?from=2026-10-01&to=2026-10-28",
		"?from=2025-10-26&to=2026-10-27",
		"?from=2026-10-10&to=2026-10-09",
		"?from=&to=",
		"?from=2026-10-01&from=2026-10-02&to=2026-10-27",
		"?from=2026-10-01&to=2026-10-27&bogus=1",
	}
	for _, query := range bad {
		rec := e.get(t, "/cash-position"+query)
		var body struct {
			Error struct {
				Code    string `json:"code"`
				Message string `json:"message"`
			} `json:"error"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || rec.Code != http.StatusBadRequest || body.Error.Code != "invalid_request" {
			t.Errorf("GET cash-position%s = %d %s, want 400 invalid_request", query, rec.Code, rec.Body.String())
		}
	}
	for _, query := range []string{"?from=2026-10-01&to=2026-10-27", "?from=2025-10-27&to=2026-10-27", "?from=2026-10-27&to=2026-10-27"} {
		if rec := e.get(t, "/cash-position"+query); rec.Code != http.StatusOK {
			t.Errorf("GET cash-position%s = %d %s, want 200", query, rec.Code, rec.Body.String())
		}
	}
}

func TestCashPositionResponseCarriesFirstDayAsADate(t *testing.T) {
	type response struct {
		Data struct {
			State    string  `json:"state"`
			FirstDay *string `json:"first_day"`
		} `json:"data"`
	}
	e := newEnv(t)
	a := e.account(t, e.biz, "Main", 0)
	e.tx(t, e.biz, a, "2023-05-17", 100)

	var body response
	rec := e.get(t, "/cash-position?from=2023-05-17&to=2023-05-18")
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || rec.Code != http.StatusOK || body.Data.State != "ok" ||
		body.Data.FirstDay == nil || *body.Data.FirstDay != "2023-05-17" {
		t.Fatalf("response = %d %s, want ok with first_day 2023-05-17", rec.Code, rec.Body.String())
	}

	// A business with no transactions reports first_day as null.
	empty := newEnv(t)
	var none response
	rec = empty.get(t, "/cash-position?days=30")
	if err := json.Unmarshal(rec.Body.Bytes(), &none); err != nil || none.Data.FirstDay != nil || rec.Code != http.StatusOK {
		t.Fatalf("empty business: %d %s, want first_day null", rec.Code, rec.Body.String())
	}
}

func TestCashPositionRangeExcludesSoftDeletedAccounts(t *testing.T) {
	e := newEnv(t)
	live := e.account(t, e.biz, "Live", 100000)
	gone := e.account(t, e.biz, "Gone", 500000)
	e.tx(t, e.biz, live, "2022-03-10", 1000)
	e.tx(t, e.biz, gone, "2022-03-11", 9999)
	if _, err := e.pool.Exec(e.ctx, `UPDATE financial_accounts SET deleted_at = now() WHERE id = $1`, gone); err != nil {
		t.Fatal(err)
	}

	got, err := e.svc.CashPositionRange(e.ctx, e.biz, day("2022-03-10"), day("2022-03-12"))
	if err != nil || len(got.Points) != 3 {
		t.Fatalf("range: %+v, %v; want 3 points", got, err)
	}
	for i, point := range got.Points {
		if point.BalanceKobo != 101000 {
			t.Errorf("point %d = %d, want 101000 (the deleted account's opening balance and transaction must not count)", i, point.BalanceKobo)
		}
	}
}

func TestCashPositionRangeCountsTransactionsOnTheFirstAndLastDay(t *testing.T) {
	e := newEnv(t)
	a := e.account(t, e.biz, "Main", 0)
	e.tx(t, e.biz, a, "2022-03-01", 100) // before the window: carried into the opening balance
	e.tx(t, e.biz, a, "2022-03-10", 10)  // on the first day of the window
	e.tx(t, e.biz, a, "2022-03-12", 1)   // on the last day of the window
	e.tx(t, e.biz, a, "2022-03-13", 1000) // after the window: must not count

	got, err := e.svc.CashPositionRange(e.ctx, e.biz, day("2022-03-10"), day("2022-03-12"))
	if err != nil {
		t.Fatal(err)
	}
	want := []int64{110, 110, 111}
	if len(got.Points) != 3 {
		t.Fatalf("points = %+v, want 3", got.Points)
	}
	for i, point := range got.Points {
		if point.BalanceKobo != want[i] {
			t.Errorf("point %d = %d, want %d", i, point.BalanceKobo, want[i])
		}
	}
}

func TestCashPositionRangeAcrossALeapDay(t *testing.T) {
	e := newEnv(t)
	a := e.account(t, e.biz, "Main", 50)
	e.tx(t, e.biz, a, "2024-02-29", 7)

	got, err := e.svc.CashPositionRange(e.ctx, e.biz, day("2024-02-28"), day("2024-03-01"))
	if err != nil || len(got.Points) != 3 {
		t.Fatalf("range: %+v, %v; want 3 points", got, err)
	}
	days := []string{"2024-02-28", "2024-02-29", "2024-03-01"}
	balances := []int64{50, 57, 57}
	for i, point := range got.Points {
		if point.Day.Format("2006-01-02") != days[i] || point.BalanceKobo != balances[i] {
			t.Errorf("point %d = %s %d, want %s %d", i, point.Day.Format("2006-01-02"), point.BalanceKobo, days[i], balances[i])
		}
	}
}

func TestCashPositionRangeResponseHasTheRequestedDays(t *testing.T) {
	e := newEnv(t)
	a := e.account(t, e.biz, "Main", 100)
	e.tx(t, e.biz, a, "2026-10-26", 5)

	rec := e.get(t, "/cash-position?from=2026-10-25&to=2026-10-27")
	var body struct {
		Data struct {
			Points []struct {
				Day         string `json:"day"`
				BalanceKobo int64  `json:"balance_kobo"`
			} `json:"points"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || rec.Code != http.StatusOK || len(body.Data.Points) != 3 {
		t.Fatalf("response = %d %s, want 3 points", rec.Code, rec.Body.String())
	}
	wantDays := []string{"2026-10-25T00:00:00Z", "2026-10-26T00:00:00Z", "2026-10-27T00:00:00Z"}
	wantBalances := []int64{100, 105, 105}
	for i, point := range body.Data.Points {
		if point.Day != wantDays[i] || point.BalanceKobo != wantBalances[i] {
			t.Errorf("point %d = %s %d, want %s %d", i, point.Day, point.BalanceKobo, wantDays[i], wantBalances[i])
		}
	}
}
