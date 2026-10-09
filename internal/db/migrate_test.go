package db

import (
	"context"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/testdb"
)

func migratedPool(t *testing.T) (*pgxpool.Pool, context.Context) {
	t.Helper()
	dsn := testdb.Start(t)
	ctx := context.Background()
	if err := Migrate(ctx, dsn); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	pool, err := Connect(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool, ctx
}

func TestMigrateIsRepeatable(t *testing.T) {
	dsn := testdb.Start(t)
	ctx := context.Background()
	for i := 0; i < 2; i++ {
		if err := Migrate(ctx, dsn); err != nil {
			t.Fatalf("run %d: %v", i, err)
		}
	}
}

func TestMembershipUniquePerUserAndBusiness(t *testing.T) {
	pool, ctx := migratedPool(t)
	var businessID string
	if err := pool.QueryRow(ctx, `INSERT INTO businesses (name, created_by) VALUES ('Shop', gen_random_uuid()) RETURNING id`).Scan(&businessID); err != nil {
		t.Fatal(err)
	}
	userID := "11111111-1111-1111-1111-111111111111"
	if _, err := pool.Exec(ctx, `INSERT INTO memberships (user_id, business_id, role) VALUES ($1,$2,'owner')`, userID, businessID); err != nil {
		t.Fatal(err)
	}
	_, err := pool.Exec(ctx, `INSERT INTO memberships (user_id, business_id, role) VALUES ($1,$2,'viewer')`, userID, businessID)
	if err == nil {
		t.Fatal("duplicate membership must be rejected")
	}
}

func TestBusinessRejectsOtherCurrenciesAndBadRoles(t *testing.T) {
	pool, ctx := migratedPool(t)
	if _, err := pool.Exec(ctx, `INSERT INTO businesses (name, currency, created_by) VALUES ('x','USD', gen_random_uuid())`); err == nil {
		t.Fatal("non-NGN currency must be rejected in the MVP")
	}
	var businessID string
	_ = pool.QueryRow(ctx, `INSERT INTO businesses (name, created_by) VALUES ('Shop', gen_random_uuid()) RETURNING id`).Scan(&businessID)
	if _, err := pool.Exec(ctx, `INSERT INTO memberships (user_id, business_id, role) VALUES (gen_random_uuid(), $1, 'superuser')`, businessID); err == nil {
		t.Fatal("unknown role must be rejected")
	}
}

func TestAuditEventsAreAppendOnly(t *testing.T) {
	pool, ctx := migratedPool(t)
	if _, err := pool.Exec(ctx, `INSERT INTO audit_events (entity_type, action, result, request_id) VALUES ('business','create_business','allowed','r1')`); err != nil {
		t.Fatal(err)
	}
	for name, stmt := range map[string]string{
		"update":   `UPDATE audit_events SET action = 'tampered'`,
		"delete":   `DELETE FROM audit_events`,
		"truncate": `TRUNCATE audit_events`,
	} {
		_, err := pool.Exec(ctx, stmt)
		if err == nil || !strings.Contains(err.Error(), "append-only") {
			t.Errorf("%s should fail with an append-only error, got %v", name, err)
		}
	}
}
