// internal/ledger/transactions_test.go
package ledger_test

import (
	"errors"
	"fmt"
	"testing"

	"github.com/google/uuid"

	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/ledger"
)

func seedMany(t *testing.T, e *env, biz, acct uuid.UUID, n int) {
	t.Helper()
	for i := 0; i < n; i++ {
		// Several rows share a day on purpose, so paging must break ties on id.
		e.txn(t, biz, acct, fmt.Sprintf("2026-01-%02d", 1+i%10), int64(100+i), fmt.Sprintf("seed-%d", i))
	}
}

func TestPaginationVisitsEveryRowExactlyOnceInOrder(t *testing.T) {
	e := newEnv(t)
	owner := uuid.New()
	biz := e.business(t, owner)
	acct := e.account(t, biz, "Main")
	seedMany(t, e, biz, acct, 60)

	seen := map[uuid.UUID]bool{}
	cursor, pages, lastDay := "", 0, "9999-99-99"
	for {
		page, err := e.svc.ListTransactions(e.ctx, biz, nil, 25, cursor)
		if err != nil {
			t.Fatal(err)
		}
		pages++
		for _, tx := range page.Items {
			if seen[tx.ID] {
				t.Fatalf("row %s appeared twice", tx.ID)
			}
			seen[tx.ID] = true
			if tx.PostedOn > lastDay {
				t.Fatalf("order broke: %s after %s", tx.PostedOn, lastDay)
			}
			lastDay = tx.PostedOn
		}
		if page.NextCursor == nil {
			break
		}
		cursor = *page.NextCursor
	}
	if len(seen) != 60 || pages != 3 {
		t.Fatalf("saw %d rows in %d pages, want 60 in 3", len(seen), pages)
	}
}

func TestPaginationEdgesAndValidation(t *testing.T) {
	e := newEnv(t)
	owner := uuid.New()
	biz := e.business(t, owner)
	acct := e.account(t, biz, "Main")
	empty, err := e.svc.ListTransactions(e.ctx, biz, nil, 25, "")
	if err != nil || empty.Items == nil || len(empty.Items) != 0 || empty.NextCursor != nil {
		t.Fatalf("an empty ledger returns [] and no cursor: %+v %v", empty, err)
	}
	seedMany(t, e, biz, acct, 25)
	exact, _ := e.svc.ListTransactions(e.ctx, biz, nil, 25, "")
	if len(exact.Items) != 25 || exact.NextCursor != nil {
		t.Fatalf("exactly one full page has no next cursor: %d %v", len(exact.Items), exact.NextCursor)
	}
	for _, limit := range []int{0, -1, 101} {
		if _, err := e.svc.ListTransactions(e.ctx, biz, nil, limit, ""); !errors.Is(err, ledger.ErrInvalidLimit) {
			t.Errorf("limit %d: %v", limit, err)
		}
	}
	if _, err := e.svc.ListTransactions(e.ctx, biz, nil, 25, "garbage"); !errors.Is(err, ledger.ErrInvalidCursor) {
		t.Errorf("garbage cursor: %v", err)
	}
}

func TestListNeverCrossesBusinesses(t *testing.T) {
	e := newEnv(t)
	a, b := uuid.New(), uuid.New()
	bizA, bizB := e.business(t, a), e.business(t, b)
	acctA, acctB := e.account(t, bizA, "A"), e.account(t, bizB, "B")
	seedMany(t, e, bizA, acctA, 30)
	idB := e.txn(t, bizB, acctB, "2026-01-01", 500, "b-1")

	pageA, _ := e.svc.ListTransactions(e.ctx, bizA, nil, 10, "")
	if pageA.NextCursor == nil {
		t.Fatal("expected a cursor")
	}
	// Business A's cursor and A's account id replayed against business B's ledger leak nothing.
	got, err := e.svc.ListTransactions(e.ctx, bizB, nil, 100, *pageA.NextCursor)
	if err != nil {
		t.Fatal(err)
	}
	for _, tx := range got.Items {
		if tx.AccountID == acctA {
			t.Fatalf("business B saw business A's row %s", tx.ID)
		}
	}
	filtered, _ := e.svc.ListTransactions(e.ctx, bizB, &acctA, 100, "")
	if len(filtered.Items) != 0 {
		t.Fatalf("filtering B's ledger by A's account returned %d rows", len(filtered.Items))
	}
	mine, _ := e.svc.ListTransactions(e.ctx, bizB, nil, 100, "")
	if len(mine.Items) != 1 || mine.Items[0].ID != idB {
		t.Fatalf("business B should see exactly its own row: %+v", mine.Items)
	}
}

func TestGetTransactionIsScopedToTheBusiness(t *testing.T) {
	e := newEnv(t)
	a, b := uuid.New(), uuid.New()
	bizA, bizB := e.business(t, a), e.business(t, b)
	acctA := e.account(t, bizA, "A")
	id := e.txn(t, bizA, acctA, "2026-01-05", -1575, "x")
	tx, err := e.svc.GetTransaction(e.ctx, bizA, id)
	if err != nil || tx.Amount.Amount != -1575 || tx.Amount.Currency != "NGN" || tx.PostedOn != "2026-01-05" {
		t.Fatalf("%+v %v", tx, err)
	}
	if _, err := e.svc.GetTransaction(e.ctx, bizB, id); !errors.Is(err, ledger.ErrNotFound) {
		t.Fatalf("another business's transaction id must look like it does not exist: %v", err)
	}
	if _, err := e.svc.GetTransaction(e.ctx, bizA, uuid.New()); !errors.Is(err, ledger.ErrNotFound) {
		t.Fatalf("unknown id: %v", err)
	}
}
