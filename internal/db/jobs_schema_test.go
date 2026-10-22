// internal/db/jobs_schema_test.go
package db

import "testing"

const insertJob = `
	INSERT INTO jobs (type, payload, status, max_attempts, idempotency_key)
	VALUES ('sync_provider', '{}', $1, 5, $2)`

func TestMigration00004Jobs(t *testing.T) {
	pool, ctx := migratedPool(t)
	if _, err := pool.Exec(ctx, insertJob, "bogus", "k1"); err == nil {
		t.Fatal("a job with an unknown status must be rejected")
	}
	for _, status := range []string{"queued", "running", "done", "failed", "dead"} {
		if _, err := pool.Exec(ctx, insertJob, status, "key-"+status); err != nil {
			t.Fatalf("status %s: %v", status, err)
		}
	}
	if _, err := pool.Exec(ctx, insertJob, "queued", "key-queued"); err == nil {
		t.Fatal("a duplicate idempotency key must be rejected")
	}
}

func TestMigration00004ProviderSourceAndConnections(t *testing.T) {
	pool, ctx := migratedPool(t)
	biz := seedBusiness(t, pool, ctx)
	acct := seedAccount(t, pool, ctx, biz, "Main")
	insert := func(source string) error {
		_, err := pool.Exec(ctx, `
			INSERT INTO transactions (business_id, account_id, source, external_id, posted_on, amount_kobo, narration, category, category_rule, categorizer_version)
			VALUES ($1, $2, $3, 'x1', DATE '2026-01-05', 5000, 'POS', 'uncategorized', 'none', 1)`, biz, acct, source)
		return err
	}
	if err := insert("provider"); err != nil {
		t.Fatalf("source provider must be accepted: %v", err)
	}
	if err := insert("x"); err == nil {
		t.Fatal("an unknown source must be rejected")
	}

	connect := func(business, account, ref string) error {
		_, err := pool.Exec(ctx, `
			INSERT INTO provider_connections (business_id, account_id, provider, external_ref, created_by)
			VALUES ($1, $2, 'fake', $3, gen_random_uuid())`, business, account, ref)
		return err
	}
	if err := connect(biz, acct, "acc-1"); err != nil {
		t.Fatal(err)
	}
	bizB := seedBusiness(t, pool, ctx)
	acctB := seedAccount(t, pool, ctx, bizB, "Main")
	if err := connect(bizB, acctB, "acc-1"); err != nil {
		t.Fatalf("uniqueness is per business, so another business may use the same reference: %v", err)
	}
	if err := connect(biz, acct, "acc-1"); err == nil {
		t.Fatal("one business must not connect the same provider account twice")
	}
	if err := connect(bizB, acct, "acc-2"); err == nil {
		t.Fatal("a connection must not point at another business's account")
	}
	if _, err := pool.Exec(ctx, `UPDATE provider_connections SET deleted_at = now() WHERE business_id = $1 AND external_ref = 'acc-1'`, biz); err != nil {
		t.Fatal(err)
	}
	if err := connect(biz, acct, "acc-1"); err != nil {
		t.Fatalf("a deleted connection frees the provider account in its business: %v", err)
	}
}
