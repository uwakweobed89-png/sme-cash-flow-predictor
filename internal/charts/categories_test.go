// internal/charts/categories_test.go
package charts_test

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/google/uuid"

	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/charts"
)

// txIn seeds a transaction with a chosen category (the shared helper always uses uncategorized).
func (e *env) txIn(t *testing.T, biz, account uuid.UUID, day, category string, amount int64) {
	t.Helper()
	txCounter++
	if _, err := e.pool.Exec(e.ctx, `
		INSERT INTO transactions (business_id, account_id, source, external_id, posted_on, amount_kobo, narration, category, category_rule, categorizer_version)
		VALUES ($1, $2, 'csv', 'c' || $3::int, $4::date, $5, 'seed', $6, 'none', 1)`,
		biz, account, txCounter, day, amount, category); err != nil {
		t.Fatal(err)
	}
}

func shareSum(items []charts.CategoryShare) int {
	total := 0
	for _, item := range items {
		total += item.ShareBPS
	}
	return total
}

func TestCategoriesSharesSumToExactly10000(t *testing.T) {
	e := newEnv(t)
	a := e.account(t, e.biz, "A", 0)
	// Three equal categories: 3333.33 bps each, so floors sum to 9999 and one category must take the extra bp.
	for _, category := range []string{"rent", "payroll", "supplier"} {
		e.txIn(t, e.biz, a, "2026-10-20", category, -1000)
	}
	got, err := e.svc.Categories(e.ctx, e.biz, 30, "out")
	if err != nil || got.State != charts.StateOK || len(got.Items) != 3 {
		t.Fatalf("categories: %+v, %v", got, err)
	}
	if sum := shareSum(got.Items); sum != 10000 {
		t.Fatalf("shares sum to %d, want 10000: %+v", sum, got.Items)
	}
	// Ties in total and remainder break by category name: payroll gets the extra basis point.
	want := []charts.CategoryShare{
		{Category: "payroll", TotalKobo: 1000, ShareBPS: 3334},
		{Category: "rent", TotalKobo: 1000, ShareBPS: 3333},
		{Category: "supplier", TotalKobo: 1000, ShareBPS: 3333},
	}
	for i, item := range got.Items {
		if item != want[i] {
			t.Errorf("item %d = %+v, want %+v", i, item, want[i])
		}
	}
}

func TestCategoriesTopSixPlusOther(t *testing.T) {
	e := newEnv(t)
	a := e.account(t, e.biz, "A", 0)
	for i := 1; i <= 8; i++ {
		e.txIn(t, e.biz, a, "2026-10-20", fmt.Sprintf("cat%d", i), int64(-i*1000))
	}
	got, err := e.svc.Categories(e.ctx, e.biz, 30, "out")
	if err != nil || len(got.Items) != 7 {
		t.Fatalf("categories: %+v, %v; want 6 plus other", got, err)
	}
	wantNames := []string{"cat8", "cat7", "cat6", "cat5", "cat4", "cat3", "other"}
	for i, item := range got.Items {
		if item.Category != wantNames[i] {
			t.Errorf("item %d = %q, want %q", i, item.Category, wantNames[i])
		}
	}
	if other := got.Items[6]; other.TotalKobo != 3000 {
		t.Errorf("other total %d, want 3000 (cat1 + cat2)", other.TotalKobo)
	}
	if sum := shareSum(got.Items); sum != 10000 {
		t.Errorf("shares sum to %d, want 10000", sum)
	}

	// Exactly six categories: no other row.
	six := newEnv(t)
	acct := six.account(t, six.biz, "A", 0)
	for i := 1; i <= 6; i++ {
		six.txIn(t, six.biz, acct, "2026-10-20", fmt.Sprintf("cat%d", i), int64(-i*1000))
	}
	got, err = six.svc.Categories(six.ctx, six.biz, 30, "out")
	if err != nil || len(got.Items) != 6 || got.Items[5].Category == "other" {
		t.Fatalf("six categories: %+v, %v; want six rows and no other", got, err)
	}
}

func TestCategoriesOutAndInSeparate(t *testing.T) {
	e := newEnv(t)
	a := e.account(t, e.biz, "A", 0)
	e.txIn(t, e.biz, a, "2026-10-20", "rent", -4000)
	e.txIn(t, e.biz, a, "2026-10-21", "supplier", -1000)
	e.txIn(t, e.biz, a, "2026-10-22", "pos_settlement", 9000)
	e.txIn(t, e.biz, a, "2026-10-28", "rent", -777777) // after asOf: excluded
	e.txIn(t, e.biz, a, "2026-09-01", "rent", -555555) // before the 30 day window: excluded

	out, err := e.svc.Categories(e.ctx, e.biz, 30, "out")
	if err != nil || out.Direction != "out" || out.Days != 30 || len(out.Items) != 2 {
		t.Fatalf("out: %+v, %v", out, err)
	}
	if out.Items[0] != (charts.CategoryShare{Category: "rent", TotalKobo: 4000, ShareBPS: 8000}) ||
		out.Items[1] != (charts.CategoryShare{Category: "supplier", TotalKobo: 1000, ShareBPS: 2000}) {
		t.Errorf("out items %+v", out.Items)
	}
	in, err := e.svc.Categories(e.ctx, e.biz, 30, "in")
	if err != nil || in.Direction != "in" || len(in.Items) != 1 || in.Items[0].TotalKobo != 9000 || in.Items[0].ShareBPS != 10000 {
		t.Fatalf("in: %+v, %v", in, err)
	}
}

func TestCategoriesEmptyBusinessIsEmpty(t *testing.T) {
	e := newEnv(t)
	got, err := e.svc.Categories(e.ctx, e.biz, 30, "out")
	if err != nil || got.State != charts.StateEmpty || got.Currency != "NGN" || got.Items == nil || len(got.Items) != 0 {
		t.Fatalf("no transactions: %+v, %v; want empty state with a non-nil empty slice", got, err)
	}
	// Inflows only: the outflow chart is empty.
	a := e.account(t, e.biz, "A", 0)
	e.txIn(t, e.biz, a, "2026-10-20", "pos_settlement", 100)
	if got, err := e.svc.Categories(e.ctx, e.biz, 30, "out"); err != nil || got.State != charts.StateEmpty {
		t.Fatalf("only inflows: %+v, %v; want empty outflow chart", got, err)
	}
	// A soft-deleted account does not count.
	gone := e.account(t, e.biz, "Gone", 0)
	e.txIn(t, e.biz, gone, "2026-10-20", "rent", -500)
	if _, err := e.pool.Exec(e.ctx, `UPDATE financial_accounts SET deleted_at = now() WHERE id = $1`, gone); err != nil {
		t.Fatal(err)
	}
	if got, err := e.svc.Categories(e.ctx, e.biz, 30, "out"); err != nil || got.State != charts.StateEmpty {
		t.Fatalf("deleted account: %+v, %v; want empty", got, err)
	}
}

func TestCategoriesQueryValidation(t *testing.T) {
	e := newEnv(t)
	for _, query := range []string{"?days=6", "?days=366", "?days=x", "?direction=sideways", "?direction=", "?direction=out&direction=in", "?bogus=1"} {
		if rec := e.get(t, "/categories"+query); rec.Code != http.StatusBadRequest {
			t.Errorf("GET categories%s = %d %s, want 400", query, rec.Code, rec.Body.String())
		}
	}
	for _, query := range []string{"", "?days=7&direction=in", "?days=365"} {
		if rec := e.get(t, "/categories"+query); rec.Code != http.StatusOK {
			t.Errorf("GET categories%s = %d %s, want 200", query, rec.Code, rec.Body.String())
		}
	}
}
