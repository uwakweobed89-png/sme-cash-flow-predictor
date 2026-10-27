// internal/demo/profile_test.go
package demo_test

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/demo"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/ledger"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/money"
)

// fixedNow is the clock every demo test uses; the opening balance and reserve constants were tuned against it.
var fixedNow = time.Date(2026, 10, 20, 15, 30, 0, 0, time.UTC)

func TestRowsAreDeterministicForSeedAndClock(t *testing.T) {
	first := demo.Rows(demo.Seed, fixedNow, demo.HistoryDays)
	second := demo.Rows(demo.Seed, fixedNow.Add(5*time.Hour), demo.HistoryDays)
	if len(first) == 0 || !reflect.DeepEqual(first, second) {
		t.Fatalf("same seed and UTC date gave different rows (%d vs %d)", len(first), len(second))
	}
	if other := demo.Rows(demo.Seed+1, fixedNow, demo.HistoryDays); reflect.DeepEqual(first, other) {
		t.Error("a different seed gave identical rows")
	}
	lastDay := first[len(first)-1].PostedOn
	if want := time.Date(2026, 10, 19, 0, 0, 0, 0, time.UTC); !lastDay.Equal(want) {
		t.Errorf("last day %v, want %v (the day before the clock)", lastDay, want)
	}
	if firstDay := first[0].PostedOn; !firstDay.Equal(time.Date(2026, 4, 23, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("first day %v, want 180 days before 2026-10-20", firstDay)
	}
}

func TestRowsHaveAtLeastFiveCategoriesAfterCategorizing(t *testing.T) {
	seen := map[ledger.Category]int{}
	for _, r := range demo.Rows(demo.Seed, fixedNow, demo.HistoryDays) {
		category, _ := ledger.Categorize(r.Narration, money.Kobo(r.AmountKobo))
		seen[category]++
	}
	if len(seen) < 5 {
		t.Fatalf("categories %v, want at least 5 distinct", seen)
	}
	if seen[ledger.CategoryUncategorized] != 0 {
		t.Errorf("%d rows are uncategorized: %v", seen[ledger.CategoryUncategorized], seen)
	}
	if seen[ledger.CategoryPayroll] < 5 || seen[ledger.CategoryRent] < 5 {
		t.Errorf("payroll %d and rent %d, want one per month", seen[ledger.CategoryPayroll], seen[ledger.CategoryRent])
	}
}

func TestRowsPassValidProviderRow(t *testing.T) {
	rows := demo.Rows(demo.Seed, fixedNow, demo.HistoryDays)
	ids := map[string]bool{}
	for i, r := range rows {
		if !ledger.ValidProviderRow(r, fixedNow) {
			t.Fatalf("row %d is not a valid provider row: %+v", i, r)
		}
		if ids[r.ExternalID] || !strings.HasPrefix(r.ExternalID, "demo-") {
			t.Fatalf("row %d external id %q is duplicated or has no demo- prefix", i, r.ExternalID)
		}
		ids[r.ExternalID] = true
	}
	if rows[0].ExternalID != "demo-20260423-1" {
		t.Errorf("first external id %q, want demo-20260423-1", rows[0].ExternalID)
	}
}
