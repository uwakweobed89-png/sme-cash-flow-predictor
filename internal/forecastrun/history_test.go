// internal/forecastrun/history_test.go
package forecastrun_test

import (
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestHistoryMatchesLoadHistoryAndExcludesDeletedAccounts(t *testing.T) {
	e := newEnv(t)
	owner := uuid.New()
	biz := e.business(t, owner)
	live := e.account(t, biz, 0)
	gone := e.account(t, biz, 777)
	e.exec(t, `UPDATE financial_accounts SET deleted_at = now() WHERE id = $1`, gone)
	e.fill(t, biz, live, 60, 1_000)
	e.exec(t, `
		INSERT INTO transactions (business_id, account_id, source, external_id, posted_on, amount_kobo, narration, category, category_rule, categorizer_version)
		VALUES ($1, $2, 'csv', 'future', DATE '2026-03-02', 9999999, 'seed', 'uncategorized', 'none', 1),
		       ($1, $3, 'csv', 'ghost', DATE '2026-02-27', 8888888, 'seed', 'uncategorized', 'none', 1)`, biz, live, gone)

	history, balance, asOf, err := e.svc.History(e.ctx, biz)
	if err != nil {
		t.Fatal(err)
	}
	// The same business through Run is the reference: History must hand over exactly what a run would use.
	run, err := e.svc.Run(e.ctx, caller(owner), biz, 7)
	if err != nil {
		t.Fatal(err)
	}
	if len(history) != run.HistoryDays || balance != run.OpeningBalanceKobo || !asOf.Equal(run.AsOf) {
		t.Fatalf("History = %d days, %d kobo, %s; Run used %d days, %d kobo, %s",
			len(history), balance, asOf, run.HistoryDays, run.OpeningBalanceKobo, run.AsOf)
	}
	if want := time.Date(2026, 2, 28, 0, 0, 0, 0, time.UTC); !asOf.Equal(want) {
		t.Fatalf("asOf %s, want %s", asOf, want)
	}
	if balance != 60*1_000 {
		t.Fatalf("balance %d: a deleted account or a future row leaked in", balance)
	}
	for _, day := range history {
		if day.NetKobo != 1_000 {
			t.Fatalf("day %s net %d, want 1000", day.Date.Format("2006-01-02"), day.NetKobo)
		}
	}
}

func TestHistoryOfABusinessWithNoTransactionsIsEmpty(t *testing.T) {
	e := newEnv(t)
	biz := e.business(t, uuid.New())
	history, balance, _, err := e.svc.History(e.ctx, biz)
	if err != nil || len(history) != 0 || balance != 0 {
		t.Fatalf("History = %d days, %d kobo, %v; want empty", len(history), balance, err)
	}
}
