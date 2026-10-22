// internal/ledger/provider_rows_test.go
package ledger_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/db"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/ledger"
)

var jan5 = time.Date(2026, 1, 5, 0, 0, 0, 0, time.UTC)

func row(external string, kobo int64) ledger.ProviderRow {
	return ledger.ProviderRow{ExternalID: external, PostedOn: jan5, AmountKobo: kobo, Narration: "POS SETTLEMENT " + external}
}

// insertRows runs InsertProviderRows in its own transaction, as the sync handler does.
func (s importSetup) insertRows(t *testing.T, rows ...ledger.ProviderRow) (inserted, duplicate int, err error) {
	t.Helper()
	return s.insertRowsFor(s.biz, s.acct, rows...)
}

func (s importSetup) insertRowsFor(biz, acct uuid.UUID, rows ...ledger.ProviderRow) (inserted, duplicate int, err error) {
	err = db.WithTx(s.e.ctx, s.e.pool, func(tx pgx.Tx) error {
		var err error
		inserted, duplicate, err = s.e.svc.InsertProviderRows(s.e.ctx, tx, biz, acct, rows)
		return err
	})
	return
}

func (s importSetup) storedCount(t *testing.T) int {
	t.Helper()
	return s.e.count(t, `SELECT count(*) FROM transactions WHERE business_id = $1`, s.biz)
}

func TestProviderRowsAreInsertedCategorizedAndDeduplicated(t *testing.T) {
	s := setupImport(t)
	inserted, duplicate, err := s.insertRows(t, row("a", 500000), row("b", -4500000))
	if err != nil || inserted != 2 || duplicate != 0 {
		t.Fatalf("first insert: %d %d %v", inserted, duplicate, err)
	}
	if n := s.e.count(t, `SELECT count(*) FROM transactions WHERE business_id = $1 AND source = 'provider' AND category <> 'uncategorized'`, s.biz); n < 1 {
		t.Fatalf("rows should be categorized, categorized count %d", n)
	}
	inserted, duplicate, err = s.insertRows(t, row("a", 500000), row("b", -4500000))
	if err != nil || inserted != 0 || duplicate != 2 {
		t.Fatalf("replay: %d %d %v", inserted, duplicate, err)
	}
	if s.storedCount(t) != 2 {
		t.Fatalf("stored %d, want 2", s.storedCount(t))
	}
}

func TestProviderRowWithSameExternalIDKeepsTheFirstAmount(t *testing.T) {
	s := setupImport(t)
	if _, _, err := s.insertRows(t, row("a", 500000)); err != nil {
		t.Fatal(err)
	}
	inserted, duplicate, err := s.insertRows(t, row("a", 999999))
	if err != nil || inserted != 0 || duplicate != 1 {
		t.Fatalf("%d %d %v", inserted, duplicate, err)
	}
	var kobo int64
	if err := s.e.pool.QueryRow(s.e.ctx, `SELECT amount_kobo FROM transactions WHERE external_id = 'a'`).Scan(&kobo); err != nil || kobo != 500000 {
		t.Fatalf("amount %d err %v: the first write must win", kobo, err)
	}
}

func TestProviderRowsRespectTheBusinessAndUserCaps(t *testing.T) {
	s := setupImport(t)
	s.e.svc.WithLimits(ledger.Limits{ImportsPerHour: 100, MaxTransactions: 3, MaxTransactionsPerUser: 1000})
	if _, _, err := s.insertRows(t, row("a", 1), row("b", 2)); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.insertRows(t, row("c", 3), row("d", 4)); !errors.Is(err, ledger.ErrTransactionLimit) {
		t.Fatalf("business cap: want ErrTransactionLimit, got %v", err)
	}
	if s.storedCount(t) != 2 {
		t.Fatalf("a refused batch stored rows: %d", s.storedCount(t))
	}

	s.e.svc.WithLimits(ledger.Limits{ImportsPerHour: 100, MaxTransactions: 1000, MaxTransactionsPerUser: 3})
	other := s.e.business(t, s.owner)
	otherAcct := s.e.account(t, other, "Main")
	if _, _, err := s.insertRowsFor(other, otherAcct, row("x", 1), row("y", 2)); !errors.Is(err, ledger.ErrTransactionLimit) {
		t.Fatalf("user cap across businesses: want ErrTransactionLimit, got %v", err)
	}
}

func TestProviderRowsRefuseAMissingDeletedOrForeignAccount(t *testing.T) {
	s := setupImport(t)
	if _, err := s.e.pool.Exec(s.e.ctx, `UPDATE financial_accounts SET deleted_at = now() WHERE id = $1`, s.acct); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.insertRows(t, row("a", 1)); !errors.Is(err, ledger.ErrNotFound) {
		t.Fatalf("deleted account: %v", err)
	}
	live := s.e.account(t, s.biz, "Second")
	otherBiz := s.e.business(t, uuid.New())
	if _, _, err := s.insertRowsFor(otherBiz, live, row("a", 1)); !errors.Is(err, ledger.ErrNotFound) {
		t.Fatalf("account of another business: %v", err)
	}
	if _, err := s.e.pool.Exec(s.e.ctx, `UPDATE businesses SET deleted_at = now() WHERE id = $1`, s.biz); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.insertRowsFor(s.biz, live, row("a", 1)); !errors.Is(err, ledger.ErrNotFound) {
		t.Fatalf("deleted business: %v", err)
	}
}

func TestInvalidProviderRowsAreRejectedWholeWithoutEchoingText(t *testing.T) {
	s := setupImport(t)
	bad := map[string]ledger.ProviderRow{
		"zero amount":       row("a", 0),
		"amount too large":  row("a", 10_000_000_000_001),
		"amount too small":  row("a", -10_000_000_000_001),
		"old date":          {ExternalID: "a", PostedOn: time.Date(1999, 12, 31, 0, 0, 0, 0, time.UTC), AmountKobo: 1, Narration: "x"},
		"far future date":   {ExternalID: "a", PostedOn: time.Now().AddDate(0, 0, 10), AmountKobo: 1, Narration: "x"},
		"empty external id": {ExternalID: "", PostedOn: jan5, AmountKobo: 1, Narration: "x"},
		"long external id":  {ExternalID: strings.Repeat("e", 201), PostedOn: jan5, AmountKobo: 1, Narration: "x"},
		"nul external id":   {ExternalID: "a" + string(rune(0)) + "b", PostedOn: jan5, AmountKobo: 1, Narration: "x"},
		"bad utf8 id":       {ExternalID: "a" + string([]byte{0xff}) + "b", PostedOn: jan5, AmountKobo: 1, Narration: "x"},
	}
	for name, r := range bad {
		_, _, err := s.insertRows(t, row("good", 5), r)
		if !errors.Is(err, ledger.ErrInvalidProviderRow) {
			t.Errorf("%s: want ErrInvalidProviderRow, got %v", name, err)
			continue
		}
		var re *ledger.ProviderRowError
		if !errors.As(err, &re) || re.Index != 1 {
			t.Errorf("%s: want the bad row's index 1, got %v", name, err)
		}
		if strings.Contains(err.Error(), "POS") || strings.Contains(err.Error(), "nnnn") {
			t.Errorf("%s: error echoes row text: %v", name, err)
		}
	}
	if s.storedCount(t) != 0 {
		t.Fatalf("a rejected batch stored %d rows", s.storedCount(t))
	}
}

func TestConcurrentProviderInsertsCannotOverflowTheBalance(t *testing.T) {
	s := setupImport(t)
	// The per-row CHECK would need ~920k rows to reach the ceiling, so this throwaway database drops it.
	if _, err := s.e.pool.Exec(s.e.ctx, `
		DO $$ DECLARE c text; BEGIN
			FOR c IN SELECT conname FROM pg_constraint WHERE conrelid = 'transactions'::regclass AND contype = 'c' AND pg_get_constraintdef(oid) LIKE '%amount_kobo%'
			LOOP EXECUTE format('ALTER TABLE transactions DROP CONSTRAINT %I', c); END LOOP;
		END $$`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.e.pool.Exec(s.e.ctx, `
		INSERT INTO transactions (business_id, account_id, source, external_id, posted_on, amount_kobo, narration, category, category_rule, categorizer_version)
		VALUES ($1, $2, 'csv', 'seed', DATE '2026-01-01', 9223372036854775807 - 7, 'seed', 'uncategorized', 'none', 1)`,
		s.biz, s.acct); err != nil {
		t.Fatal(err)
	}
	tx1, err := s.e.pool.Begin(s.e.ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx1.Rollback(s.e.ctx) }()
	if _, _, err := s.e.svc.InsertProviderRows(s.e.ctx, tx1, s.biz, s.acct, []ledger.ProviderRow{row("a", 5)}); err != nil {
		t.Fatal(err)
	}
	second := make(chan error, 1)
	go func() {
		_, _, err := s.insertRows(t, row("b", 5)) // must wait for tx1's account lock
		second <- err
	}()
	select {
	case err := <-second:
		t.Fatalf("the second insert must wait for the first to finish, returned %v", err)
	case <-time.After(300 * time.Millisecond):
	}
	if err := tx1.Commit(s.e.ctx); err != nil {
		t.Fatal(err)
	}
	if err := <-second; !errors.Is(err, ledger.ErrBalanceRange) {
		t.Fatalf("the second insert would push the balance past int64: want ErrBalanceRange, got %v", err)
	}
	if s.storedCount(t) != 2 { // the seed row and row a
		t.Fatalf("stored %d, want 2", s.storedCount(t))
	}
}

func TestLongNarrationIsTruncatedNotRejected(t *testing.T) {
	s := setupImport(t)
	long := ledger.ProviderRow{ExternalID: "long", PostedOn: jan5, AmountKobo: 7, Narration: strings.Repeat("n", 900)}
	if inserted, _, err := s.insertRows(t, long); err != nil || inserted != 1 {
		t.Fatalf("a long narration must be stored: inserted %d, err %v", inserted, err)
	}
	if n := s.e.count(t, `SELECT count(*) FROM transactions WHERE external_id = 'long' AND char_length(narration) = 500`); n != 1 {
		t.Fatalf("want one stored row with a 500 character narration, got %d", n)
	}
}
