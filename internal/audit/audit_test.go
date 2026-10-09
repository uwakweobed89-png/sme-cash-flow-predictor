package audit_test

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/audit"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/db"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/testdb"
)

func TestWriteStoresEventWithStates(t *testing.T) {
	dsn := testdb.Start(t)
	ctx := context.Background()
	if err := db.Migrate(ctx, dsn); err != nil {
		t.Fatal(err)
	}
	pool, err := db.Connect(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	biz, user := uuid.New(), uuid.New()
	err = audit.Write(ctx, pool, audit.Event{
		BusinessID: &biz, UserID: &user,
		EntityType: "invoice", EntityID: "inv-1", Action: "delete_invoice",
		Result: audit.ResultAllowed, RequestID: "req-1",
		Before: map[string]string{"status": "unpaid"}, After: nil,
	})
	if err != nil {
		t.Fatal(err)
	}

	var action, result, before string
	var after *string
	err = pool.QueryRow(ctx, `SELECT action, result, before_state::text, after_state::text FROM audit_events WHERE request_id='req-1'`).Scan(&action, &result, &before, &after)
	if err != nil {
		t.Fatal(err)
	}
	if action != "delete_invoice" || result != "allowed" || before != `{"status": "unpaid"}` || after != nil {
		t.Fatalf("stored wrong: %s %s %s %v", action, result, before, after)
	}
}

func TestWriteCommitsAndRollsBackWithTransaction(t *testing.T) {
	dsn := testdb.Start(t)
	ctx := context.Background()
	if err := db.Migrate(ctx, dsn); err != nil {
		t.Fatal(err)
	}
	pool, err := db.Connect(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := audit.Write(ctx, tx, audit.Event{EntityType: "business", Action: "x", Result: audit.ResultDenied, RequestID: "req-rb"}); err != nil {
		t.Fatal(err)
	}
	if err := tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM audit_events WHERE request_id='req-rb'`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("rolled back audit row persisted: %d %v", n, err)
	}
}

func TestWriteReturnsErrorWhenInsertFails(t *testing.T) {
	dsn := testdb.Start(t)
	ctx := context.Background()
	pool, err := db.Connect(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	// Not migrated: the table is missing, so the insert fails.
	err = audit.Write(ctx, pool, audit.Event{EntityType: "b", Action: "x", Result: audit.ResultAllowed, RequestID: "r"})
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestWriteRejectsInvalidResult(t *testing.T) {
	if err := audit.Write(context.Background(), nil, audit.Event{Result: "maybe"}); err == nil {
		t.Fatal("an invalid result must be rejected before touching the database")
	}
}
