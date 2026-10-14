// internal/ledger/testenv_test.go
package ledger_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/db"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/ledger"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/testdb"
)

type env struct {
	svc  *ledger.Service
	pool *pgxpool.Pool
	ctx  context.Context
}

func newEnv(t *testing.T) *env {
	t.Helper()
	dsn := testdb.Start(t)
	ctx := context.Background()
	if err := db.Migrate(ctx, dsn); err != nil {
		t.Fatal(err)
	}
	pool, err := db.Connect(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return &env{svc: ledger.NewService(pool), pool: pool, ctx: ctx}
}

func caller(user uuid.UUID) ledger.Caller { return ledger.Caller{UserID: user, RequestID: "req-test"} }

// business inserts a live business with owner as its owner and returns its id.
func (e *env) business(t *testing.T, owner uuid.UUID) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	if err := e.pool.QueryRow(e.ctx, `INSERT INTO businesses (name, created_by) VALUES ('Shop', $1) RETURNING id`, owner).Scan(&id); err != nil {
		t.Fatal(err)
	}
	e.member(t, id, owner, "owner")
	return id
}

func (e *env) member(t *testing.T, businessID, user uuid.UUID, role string) {
	t.Helper()
	if _, err := e.pool.Exec(e.ctx, `INSERT INTO memberships (user_id, business_id, role) VALUES ($1, $2, $3)`, user, businessID, role); err != nil {
		t.Fatal(err)
	}
}

// account inserts an account directly (no audit row) and returns its id.
func (e *env) account(t *testing.T, businessID uuid.UUID, name string) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	if err := e.pool.QueryRow(e.ctx, `
		INSERT INTO financial_accounts (business_id, name, kind, created_by) VALUES ($1, $2, 'bank', gen_random_uuid()) RETURNING id`,
		businessID, name).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

// txn inserts a transaction directly and returns its id.
func (e *env) txn(t *testing.T, businessID, accountID uuid.UUID, day string, kobo int64, external string) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	if err := e.pool.QueryRow(e.ctx, `
		INSERT INTO transactions (business_id, account_id, source, external_id, posted_on, amount_kobo, narration, category, category_rule, categorizer_version)
		VALUES ($1, $2, 'csv', $3, $4::date, $5, 'seed', 'uncategorized', 'none', 1) RETURNING id`,
		businessID, accountID, external, day, kobo).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func (e *env) count(t *testing.T, query string, args ...any) int {
	t.Helper()
	var n int
	if err := e.pool.QueryRow(e.ctx, query, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}
