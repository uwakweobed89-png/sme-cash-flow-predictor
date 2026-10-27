// internal/business/reserve_hook_test.go
package business_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/authz"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/business"
)

type reserveCall struct {
	businessID uuid.UUID
	reserve    int64
}

func int64Ptr(value int64) *int64 { return &value }

func TestReserveChangeHookRunsOnlyWhenTheReserveChanges(t *testing.T) {
	svc, _ := newServiceWithPool(t)
	ctx, user := context.Background(), uuid.New()
	var calls []reserveCall
	svc = svc.WithOnReserveChange(func(_ context.Context, _ pgx.Tx, businessID uuid.UUID, reserveKobo int64) error {
		calls = append(calls, reserveCall{businessID, reserveKobo})
		return nil
	})
	biz, err := svc.Create(ctx, user, "req", "Shop")
	if err != nil {
		t.Fatal(err)
	}
	caller := business.Caller{UserID: user, Role: authz.RoleOwner, RequestID: "req"}

	if _, err := svc.Update(ctx, caller, biz.ID, business.UpdateInput{Name: strPtr("Shop 2")}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Update(ctx, caller, biz.ID, business.UpdateInput{OperatingReserveKobo: int64Ptr(0)}); err != nil {
		t.Fatal(err)
	}
	if len(calls) != 0 {
		t.Fatalf("hook calls %+v for a name-only and a same-value update, want none", calls)
	}

	if _, err := svc.Update(ctx, caller, biz.ID, business.UpdateInput{Name: strPtr("Shop 3"), OperatingReserveKobo: int64Ptr(900)}); err != nil {
		t.Fatal(err)
	}
	if len(calls) != 1 || calls[0].businessID != biz.ID || calls[0].reserve != 900 {
		t.Fatalf("hook calls %+v, want one call with reserve 900", calls)
	}
	if _, err := svc.Update(ctx, caller, biz.ID, business.UpdateInput{OperatingReserveKobo: int64Ptr(900)}); err != nil {
		t.Fatal(err)
	}
	if len(calls) != 1 {
		t.Fatalf("hook calls %+v after a repeat of the same reserve, want still one", calls)
	}
}

func TestReserveChangeHookFailureRollsBackTheUpdate(t *testing.T) {
	svc, pool := newServiceWithPool(t)
	ctx, user := context.Background(), uuid.New()
	biz, err := svc.Create(ctx, user, "req", "Shop")
	if err != nil {
		t.Fatal(err)
	}
	boom := errors.New("enqueue failed")
	failing := svc.WithOnReserveChange(func(_ context.Context, tx pgx.Tx, businessID uuid.UUID, _ int64) error {
		// The hook's own write must roll back with the update.
		if _, err := tx.Exec(ctx, `INSERT INTO audit_events (business_id, entity_type, entity_id, action, result) VALUES ($1, 'marker', 'x', 'marker', 'allowed')`, businessID); err != nil {
			return err
		}
		return boom
	})
	caller := business.Caller{UserID: user, Role: authz.RoleOwner, RequestID: "req"}
	if _, err := failing.Update(ctx, caller, biz.ID, business.UpdateInput{OperatingReserveKobo: int64Ptr(500)}); err == nil {
		t.Fatal("update succeeded although the hook failed")
	}
	var reserve int64
	var markers int
	if err := pool.QueryRow(ctx, `SELECT operating_reserve_kobo FROM businesses WHERE id = $1`, biz.ID).Scan(&reserve); err != nil || reserve != 0 {
		t.Fatalf("reserve = %d (%v), want the update rolled back to 0", reserve, err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM audit_events WHERE entity_type = 'marker'`).Scan(&markers); err != nil || markers != 0 {
		t.Fatalf("markers = %d (%v), want the hook write rolled back", markers, err)
	}
}
