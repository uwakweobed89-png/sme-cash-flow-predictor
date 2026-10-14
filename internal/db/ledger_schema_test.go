// internal/db/ledger_schema_test.go
package db

import (
	"context"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

func seedBusiness(t *testing.T, pool *pgxpool.Pool, ctx context.Context) string {
	t.Helper()
	var id string
	if err := pool.QueryRow(ctx, `INSERT INTO businesses (name, created_by) VALUES ('Shop', gen_random_uuid()) RETURNING id`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func seedAccount(t *testing.T, pool *pgxpool.Pool, ctx context.Context, businessID, name string) string {
	t.Helper()
	var id string
	if err := pool.QueryRow(ctx, `
		INSERT INTO financial_accounts (business_id, name, kind, created_by)
		VALUES ($1, $2, 'bank', gen_random_uuid()) RETURNING id`, businessID, name).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

const insertTxn = `
	INSERT INTO transactions (business_id, account_id, source, external_id, posted_on, amount_kobo, narration, category, category_rule, categorizer_version)
	VALUES ($1, $2, 'csv', $3, DATE '2026-01-05', $4, 'POS', 'uncategorized', 'none', 1)`

func TestTransactionDedupeConstraint(t *testing.T) {
	pool, ctx := migratedPool(t)
	biz := seedBusiness(t, pool, ctx)
	acct := seedAccount(t, pool, ctx, biz, "Main")
	other := seedAccount(t, pool, ctx, biz, "Savings")
	if _, err := pool.Exec(ctx, insertTxn, biz, acct, "csv:v1:aaa", 5000); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, insertTxn, biz, acct, "csv:v1:aaa", 5000); err == nil {
		t.Fatal("the same external id in the same account must be rejected")
	}
	if _, err := pool.Exec(ctx, insertTxn, biz, other, "csv:v1:aaa", 5000); err != nil {
		t.Fatalf("the same external id in another account is a different transaction: %v", err)
	}
}

func TestTransactionCannotCrossBusinesses(t *testing.T) {
	pool, ctx := migratedPool(t)
	bizA, bizB := seedBusiness(t, pool, ctx), seedBusiness(t, pool, ctx)
	acctA := seedAccount(t, pool, ctx, bizA, "Main")
	if _, err := pool.Exec(ctx, insertTxn, bizB, acctA, "csv:v1:bbb", 5000); err == nil {
		t.Fatal("a transaction in business B must not reference business A's account")
	}
	var importID string
	if err := pool.QueryRow(ctx, `
		INSERT INTO imports (business_id, account_id, uploaded_by, file_sha256, byte_size, rows_total)
		VALUES ($1, $2, gen_random_uuid(), repeat('a', 64), 10, 1) RETURNING id`, bizA, acctA).Scan(&importID); err != nil {
		t.Fatal(err)
	}
	acctB := seedAccount(t, pool, ctx, bizB, "Main")
	_, err := pool.Exec(ctx, `
		INSERT INTO transactions (business_id, account_id, source, external_id, posted_on, amount_kobo, narration, category, category_rule, categorizer_version, import_id)
		VALUES ($1, $2, 'csv', 'csv:v1:ccc', DATE '2026-01-05', 100, 'x', 'uncategorized', 'none', 1, $3)`, bizB, acctB, importID)
	if err == nil {
		t.Fatal("a transaction must not reference another business's import")
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO imports (business_id, account_id, uploaded_by, file_sha256, byte_size)
		VALUES ($1, $2, gen_random_uuid(), repeat('a', 64), 1)`, bizB, acctA); err == nil {
		t.Fatal("an import must not reference another business's account")
	}
}

func TestTransactionAmountAndCurrencyChecks(t *testing.T) {
	pool, ctx := migratedPool(t)
	biz := seedBusiness(t, pool, ctx)
	acct := seedAccount(t, pool, ctx, biz, "Main")
	for name, amount := range map[string]int64{"zero": 0, "too large": 10_000_000_000_001, "too small": -10_000_000_000_001} {
		if _, err := pool.Exec(ctx, insertTxn, biz, acct, "csv:v1:"+name, amount); err == nil {
			t.Errorf("amount %s (%d) must be rejected", name, amount)
		}
	}
	for _, amount := range []int64{-10_000_000_000_000, 10_000_000_000_000, -1, 1} {
		if _, err := pool.Exec(ctx, insertTxn, biz, acct, "csv:v1:ok"+strings.Repeat("x", int(amount%7+7)), amount); err != nil {
			t.Errorf("amount %d must be accepted: %v", amount, err)
		}
	}
	if _, err := pool.Exec(ctx, `UPDATE transactions SET currency = 'USD'`); err == nil {
		t.Error("non-NGN currency must be rejected")
	}
	if _, err := pool.Exec(ctx, `INSERT INTO financial_accounts (business_id, name, kind, currency, created_by) VALUES ($1, 'Usd', 'bank', 'USD', gen_random_uuid())`, biz); err == nil {
		t.Error("non-NGN account currency must be rejected")
	}
}

func TestAccountNamesAreUniquePerBusinessIgnoringCaseAndDeletes(t *testing.T) {
	pool, ctx := migratedPool(t)
	biz, other := seedBusiness(t, pool, ctx), seedBusiness(t, pool, ctx)
	acct := seedAccount(t, pool, ctx, biz, "GTBank Main")
	if _, err := pool.Exec(ctx, `INSERT INTO financial_accounts (business_id, name, kind, created_by) VALUES ($1, 'gtbank main', 'bank', gen_random_uuid())`, biz); err == nil {
		t.Fatal("a case-insensitive duplicate name must be rejected")
	}
	if _, err := pool.Exec(ctx, `INSERT INTO financial_accounts (business_id, name, kind, created_by) VALUES ($1, 'GTBank Main', 'bank', gen_random_uuid())`, other); err != nil {
		t.Fatalf("the same name in another business is fine: %v", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE financial_accounts SET deleted_at = now() WHERE id = $1`, acct); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO financial_accounts (business_id, name, kind, created_by) VALUES ($1, 'GTBank Main', 'bank', gen_random_uuid())`, biz); err != nil {
		t.Fatalf("a soft-deleted account frees its name: %v", err)
	}
}

func TestAccountKindAndOpeningBalanceChecks(t *testing.T) {
	pool, ctx := migratedPool(t)
	biz := seedBusiness(t, pool, ctx)
	bad := []string{
		`INSERT INTO financial_accounts (business_id, name, kind, created_by) VALUES ($1, 'x', 'crypto', gen_random_uuid())`,
		`INSERT INTO financial_accounts (business_id, name, kind, created_by) VALUES ($1, '', 'bank', gen_random_uuid())`,
		`INSERT INTO financial_accounts (business_id, name, kind, opening_balance_kobo, created_by) VALUES ($1, 'y', 'bank', 10000000000001, gen_random_uuid())`,
	}
	for _, stmt := range bad {
		if _, err := pool.Exec(ctx, stmt, biz); err == nil {
			t.Errorf("must be rejected: %s", stmt)
		}
	}
}
