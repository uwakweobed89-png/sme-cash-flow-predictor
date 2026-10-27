// internal/business/service_test.go
package business_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/authz"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/business"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/db"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/testdb"
)

func newServiceWithPool(t *testing.T) (*business.Service, *pgxpool.Pool) {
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
	return business.NewService(pool), pool
}

func newService(t *testing.T) *business.Service {
	t.Helper()
	svc, _ := newServiceWithPool(t)
	return svc
}

func ownerCount(t *testing.T, svc *business.Service, id uuid.UUID) int {
	t.Helper()
	members, err := svc.ListMembers(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, m := range members {
		if m.Role == authz.RoleOwner {
			n++
		}
	}
	return n
}

func TestCreateMakesCreatorOwnerAndAudits(t *testing.T) {
	svc, pool := newServiceWithPool(t)
	ctx, user := context.Background(), uuid.New()
	biz, err := svc.Create(ctx, user, "req-1", "  Ade Pharmacy ")
	if err != nil {
		t.Fatal(err)
	}
	if biz.Name != "Ade Pharmacy" || biz.Currency != "NGN" {
		t.Fatalf("unexpected business %+v", biz)
	}
	role, err := svc.RoleFor(ctx, user, biz.ID)
	if err != nil || role != authz.RoleOwner {
		t.Fatalf("role = %q, %v", role, err)
	}
	var action, after string
	if err := pool.QueryRow(ctx, `SELECT action, after_state::text FROM audit_events WHERE business_id = $1`, biz.ID).Scan(&action, &after); err != nil {
		t.Fatal(err)
	}
	if action != "create_business" || !strings.Contains(after, "Ade Pharmacy") {
		t.Fatalf("audit row: %s %s", action, after)
	}
}

func TestCreateRejectsBadName(t *testing.T) {
	svc := newService(t)
	if _, err := svc.Create(context.Background(), uuid.New(), "r", "   "); !errors.Is(err, business.ErrInvalidName) {
		t.Fatalf("got %v", err)
	}
}

func TestStrangerHasNoMembership(t *testing.T) {
	svc, ctx := newService(t), context.Background()
	biz, _ := svc.Create(ctx, uuid.New(), "r", "Shop")
	if _, err := svc.RoleFor(ctx, uuid.New(), biz.ID); !errors.Is(err, authz.ErrNoMembership) {
		t.Fatalf("want ErrNoMembership, got %v", err)
	}
	if _, err := svc.RoleFor(ctx, uuid.New(), uuid.New()); !errors.Is(err, authz.ErrNoMembership) {
		t.Fatalf("unknown business must look the same as a stranger, got %v", err)
	}
}

func TestSoftDeletedBusinessIsInvisible(t *testing.T) {
	svc, ctx, owner := newService(t), context.Background(), uuid.New()
	biz, _ := svc.Create(ctx, owner, "r", "Shop")
	c := business.Caller{UserID: owner, Role: authz.RoleOwner, RequestID: "r2"}
	if err := svc.Delete(ctx, c, biz.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.RoleFor(ctx, owner, biz.ID); !errors.Is(err, authz.ErrNoMembership) {
		t.Fatalf("deleted business must have no membership, got %v", err)
	}
	list, _ := svc.ListForUser(ctx, owner)
	if len(list) != 0 {
		t.Fatalf("deleted business still listed: %+v", list)
	}
	if _, err := svc.Get(ctx, biz.ID); !errors.Is(err, business.ErrNotFound) {
		t.Fatalf("Get on deleted: %v", err)
	}
	if _, err := svc.Update(ctx, c, biz.ID, business.UpdateInput{Name: strPtr("New")}); !errors.Is(err, business.ErrNotFound) {
		t.Fatalf("Update on deleted: %v", err)
	}
	if err := svc.Delete(ctx, c, biz.ID); !errors.Is(err, business.ErrNotFound) {
		t.Fatalf("second Delete: %v", err)
	}
	if _, err := svc.AddMember(ctx, c, biz.ID, uuid.New(), authz.RoleViewer); !errors.Is(err, business.ErrNotFound) {
		t.Fatalf("AddMember on deleted: %v", err)
	}
	if _, err := svc.ChangeRole(ctx, c, biz.ID, owner, authz.RoleAdmin); !errors.Is(err, business.ErrNotFound) {
		t.Fatalf("ChangeRole on deleted: %v", err)
	}
	if err := svc.RemoveMember(ctx, c, biz.ID, owner); !errors.Is(err, business.ErrNotFound) {
		t.Fatalf("RemoveMember on deleted: %v", err)
	}
	members, err := svc.ListMembers(ctx, biz.ID)
	if err != nil || len(members) != 0 {
		t.Fatalf("ListMembers on deleted: %+v %v", members, err)
	}
}

func TestMemberLifecycleAndInvariants(t *testing.T) {
	svc, ctx := newService(t), context.Background()
	owner, admin, viewer := uuid.New(), uuid.New(), uuid.New()
	biz, _ := svc.Create(ctx, owner, "r", "Shop")
	ownerC := business.Caller{UserID: owner, Role: authz.RoleOwner, RequestID: "r"}

	if _, err := svc.AddMember(ctx, ownerC, biz.ID, admin, authz.RoleAdmin); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.AddMember(ctx, ownerC, biz.ID, admin, authz.RoleViewer); !errors.Is(err, business.ErrAlreadyMember) {
		t.Fatalf("duplicate add: %v", err)
	}
	adminC := business.Caller{UserID: admin, Role: authz.RoleAdmin, RequestID: "r"}
	if _, err := svc.AddMember(ctx, adminC, biz.ID, viewer, authz.RoleOwner); !errors.Is(err, business.ErrOwnerOnly) {
		t.Fatalf("admin granting owner: %v", err)
	}
	if err := svc.RemoveMember(ctx, adminC, biz.ID, owner); !errors.Is(err, business.ErrOwnerOnly) {
		t.Fatalf("admin removing owner: %v", err)
	}
	if err := svc.RemoveMember(ctx, ownerC, biz.ID, owner); !errors.Is(err, business.ErrLastOwner) {
		t.Fatalf("last owner leaving: %v", err)
	}
	if _, err := svc.ChangeRole(ctx, ownerC, biz.ID, owner, authz.RoleAdmin); !errors.Is(err, business.ErrSelfRoleChange) {
		t.Fatalf("self role change: %v", err)
	}
	if _, err := svc.ChangeRole(ctx, ownerC, biz.ID, uuid.New(), authz.RoleAdmin); !errors.Is(err, business.ErrNotFound) {
		t.Fatalf("unknown target: %v", err)
	}
	if _, err := svc.ChangeRole(ctx, ownerC, biz.ID, admin, authz.Role("root")); !errors.Is(err, business.ErrNotFound) {
		t.Fatalf("invalid role: %v", err)
	}
}

// The handler-supplied Caller.Role must never be trusted: the real role is re-read under lock.
func TestForgedCallerRoleIsIgnored(t *testing.T) {
	svc, ctx := newService(t), context.Background()
	owner, admin, viewer, stranger := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	biz, _ := svc.Create(ctx, owner, "r", "Shop")
	ownerC := business.Caller{UserID: owner, Role: authz.RoleOwner, RequestID: "r"}
	if _, err := svc.AddMember(ctx, ownerC, biz.ID, admin, authz.RoleAdmin); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.AddMember(ctx, ownerC, biz.ID, viewer, authz.RoleViewer); err != nil {
		t.Fatal(err)
	}
	forged := business.Caller{UserID: admin, Role: authz.RoleOwner, RequestID: "r"}
	if _, err := svc.AddMember(ctx, forged, biz.ID, uuid.New(), authz.RoleOwner); !errors.Is(err, business.ErrOwnerOnly) {
		t.Fatalf("forged owner AddMember: %v", err)
	}
	if err := svc.RemoveMember(ctx, forged, biz.ID, owner); !errors.Is(err, business.ErrOwnerOnly) {
		t.Fatalf("forged owner RemoveMember: %v", err)
	}
	if err := svc.Delete(ctx, forged, biz.ID); !errors.Is(err, business.ErrForbidden) {
		t.Fatalf("forged owner Delete: %v", err)
	}
	viewerC := business.Caller{UserID: viewer, Role: authz.RoleAdmin, RequestID: "r"}
	if _, err := svc.AddMember(ctx, viewerC, biz.ID, uuid.New(), authz.RoleViewer); !errors.Is(err, business.ErrForbidden) {
		t.Fatalf("viewer AddMember: %v", err)
	}
	if _, err := svc.Update(ctx, viewerC, biz.ID, business.UpdateInput{Name: strPtr("Hacked")}); !errors.Is(err, business.ErrForbidden) {
		t.Fatalf("viewer Update: %v", err)
	}
	strangerC := business.Caller{UserID: stranger, Role: authz.RoleOwner, RequestID: "r"}
	if err := svc.Delete(ctx, strangerC, biz.ID); !errors.Is(err, authz.ErrNoMembership) {
		t.Fatalf("stranger Delete: %v", err)
	}
	if _, err := svc.AddMember(ctx, strangerC, biz.ID, stranger, authz.RoleOwner); !errors.Is(err, authz.ErrNoMembership) {
		t.Fatalf("stranger AddMember: %v", err)
	}
	got, err := svc.Get(ctx, biz.ID)
	if err != nil || got.Name != "Shop" {
		t.Fatalf("business changed: %+v %v", got, err)
	}
}

func TestStateChangesWriteSanitizedAudit(t *testing.T) {
	svc, pool := newServiceWithPool(t)
	ctx := context.Background()
	owner, member := uuid.New(), uuid.New()
	biz, _ := svc.Create(ctx, owner, "r", "Shop")
	c := business.Caller{UserID: owner, Role: authz.RoleOwner, RequestID: "req-xyz"}
	if _, err := svc.Update(ctx, c, biz.ID, business.UpdateInput{Name: strPtr("Shop 2")}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.AddMember(ctx, c, biz.ID, member, authz.RoleViewer); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ChangeRole(ctx, c, biz.ID, member, authz.RoleAdmin); err != nil {
		t.Fatal(err)
	}
	if err := svc.RemoveMember(ctx, c, biz.ID, member); err != nil {
		t.Fatal(err)
	}
	if err := svc.Delete(ctx, c, biz.ID); err != nil {
		t.Fatal(err)
	}
	rows, err := pool.Query(ctx, `SELECT action, coalesce(before_state::text,''), coalesce(after_state::text,''), request_id
		FROM audit_events WHERE business_id = $1 ORDER BY created_at, id`, biz.ID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var actions []string
	for rows.Next() {
		var action, before, after, reqID string
		if err := rows.Scan(&action, &before, &after, &reqID); err != nil {
			t.Fatal(err)
		}
		actions = append(actions, action)
		for _, raw := range []string{before, after} {
			if raw == "" {
				continue
			}
			var m map[string]any
			if err := json.Unmarshal([]byte(raw), &m); err != nil {
				t.Fatalf("%s: audit payload not an object: %s", action, raw)
			}
			for k := range m {
				switch k {
				case "id", "name", "role", "user_id":
				default:
					t.Errorf("%s: unexpected audit key %q", action, k)
				}
			}
		}
	}
	want := "create_business,edit_business_settings,invite_member,change_member_role,remove_member,delete_business"
	if got := strings.Join(actions, ","); got != want {
		t.Fatalf("actions = %s", got)
	}
}

// A rejected change must leave no audit row and no state change.
func TestRejectedChangeWritesNothing(t *testing.T) {
	svc, pool := newServiceWithPool(t)
	ctx, owner := context.Background(), uuid.New()
	biz, _ := svc.Create(ctx, owner, "r", "Shop")
	c := business.Caller{UserID: owner, Role: authz.RoleOwner, RequestID: "r"}
	if err := svc.RemoveMember(ctx, c, biz.ID, owner); !errors.Is(err, business.ErrLastOwner) {
		t.Fatal(err)
	}
	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM audit_events WHERE business_id = $1`, biz.ID).Scan(&n); err != nil || n != 1 {
		t.Fatalf("audit rows = %d, %v", n, err)
	}
}

func TestUnexpectedErrorsDoNotLeakDriverText(t *testing.T) {
	svc, pool := newServiceWithPool(t)
	ctx, owner := context.Background(), uuid.New()
	pool.Close() // every query now fails with a driver error
	_, err := svc.Create(ctx, owner, "r", "Shop")
	if !errors.Is(err, business.ErrInternal) {
		t.Fatalf("want ErrInternal, got %v", err)
	}
	if strings.Contains(err.Error(), "pool") || strings.Contains(err.Error(), "closed") {
		t.Fatalf("driver text leaked: %q", err.Error())
	}
	if _, err := svc.RoleFor(ctx, owner, uuid.New()); !errors.Is(err, business.ErrInternal) {
		t.Fatalf("RoleFor: %v", err)
	}
	if _, err := svc.ListForUser(ctx, owner); !errors.Is(err, business.ErrInternal) {
		t.Fatalf("ListForUser: %v", err)
	}
}

func twoOwners(t *testing.T, svc *business.Service) (uuid.UUID, business.Caller, business.Caller, uuid.UUID, uuid.UUID) {
	t.Helper()
	ctx := context.Background()
	a, b := uuid.New(), uuid.New()
	biz, err := svc.Create(ctx, a, "r", "Shop")
	if err != nil {
		t.Fatal(err)
	}
	aC := business.Caller{UserID: a, Role: authz.RoleOwner, RequestID: "r"}
	bC := business.Caller{UserID: b, Role: authz.RoleOwner, RequestID: "r"}
	if _, err := svc.AddMember(ctx, aC, biz.ID, b, authz.RoleOwner); err != nil {
		t.Fatal(err)
	}
	return biz.ID, aC, bC, a, b
}

func TestConcurrentLastOwnerRemovalLeavesAnOwner(t *testing.T) {
	svc, ctx := newService(t), context.Background()
	for i := 0; i < 15; i++ {
		id, aC, bC, a, b := twoOwners(t, svc)
		results := raceTwo(
			func() error { return svc.RemoveMember(ctx, aC, id, b) },
			func() error { return svc.RemoveMember(ctx, bC, id, a) },
		)
		assertOneWins(t, results)
		if n := ownerCount(t, svc, id); n != 1 {
			t.Fatalf("iteration %d: owners = %d", i, n)
		}
	}
}

func TestConcurrentMutualDemotionLeavesAnOwner(t *testing.T) {
	svc, ctx := newService(t), context.Background()
	for i := 0; i < 15; i++ {
		id, aC, bC, a, b := twoOwners(t, svc)
		results := raceTwo(
			func() error { _, err := svc.ChangeRole(ctx, aC, id, b, authz.RoleViewer); return err },
			func() error { _, err := svc.ChangeRole(ctx, bC, id, a, authz.RoleViewer); return err },
		)
		assertOneWins(t, results)
		if n := ownerCount(t, svc, id); n != 1 {
			t.Fatalf("iteration %d: owners = %d", i, n)
		}
	}
}

func TestConcurrentRemoveAndDemoteLeavesAnOwner(t *testing.T) {
	svc, ctx := newService(t), context.Background()
	for i := 0; i < 15; i++ {
		id, aC, bC, a, b := twoOwners(t, svc)
		results := raceTwo(
			func() error { return svc.RemoveMember(ctx, aC, id, b) },
			func() error { _, err := svc.ChangeRole(ctx, bC, id, a, authz.RoleAdmin); return err },
		)
		assertOneWins(t, results)
		if n := ownerCount(t, svc, id); n != 1 {
			t.Fatalf("iteration %d: owners = %d", i, n)
		}
	}
}

func raceTwo(f, g func() error) [2]error {
	var out [2]error
	var wg sync.WaitGroup
	start := make(chan struct{})
	wg.Add(2)
	go func() { defer wg.Done(); <-start; out[0] = f() }()
	go func() { defer wg.Done(); <-start; out[1] = g() }()
	close(start)
	wg.Wait()
	return out
}

// Exactly one racer succeeds; the loser is refused because the first commit left a single
// owner (ErrLastOwner) or removed/demoted the loser's own caller (no membership or owner only).
func assertOneWins(t *testing.T, results [2]error) {
	t.Helper()
	wins, refused := 0, 0
	for _, err := range results {
		switch {
		case err == nil:
			wins++
		case errors.Is(err, business.ErrLastOwner), errors.Is(err, authz.ErrNoMembership), errors.Is(err, business.ErrOwnerOnly), errors.Is(err, business.ErrForbidden):
			refused++
		default:
			t.Fatalf("unexpected error: %v", err)
		}
	}
	if wins != 1 || refused != 1 {
		t.Fatalf("want exactly one winner, got %v", results)
	}
}

func TestBusinessesPerUserAreCapped(t *testing.T) {
	svc, pool := newServiceWithPool(t)
	ctx := context.Background()
	user := uuid.New()
	for i := 0; i < business.MaxBusinessesPerUser; i++ {
		if _, err := svc.Create(ctx, user, "req", "Shop"); err != nil {
			t.Fatalf("business %d: %v", i, err)
		}
	}
	if _, err := svc.Create(ctx, user, "req", "One too many"); !errors.Is(err, business.ErrBusinessLimit) {
		t.Fatalf("want ErrBusinessLimit, got %v", err)
	}
	if _, err := svc.Create(ctx, uuid.New(), "req", "Someone else"); err != nil {
		t.Fatalf("another user must be unaffected: %v", err)
	}
	// Deleted businesses stop counting.
	if _, err := pool.Exec(ctx, `UPDATE businesses SET deleted_at = now() WHERE created_by = $1 AND id = (SELECT id FROM businesses WHERE created_by = $1 LIMIT 1)`, user); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Create(ctx, user, "req", "After a delete"); err != nil {
		t.Fatalf("a deleted business frees a place: %v", err)
	}
}

func TestRacingCreatesCannotExceedTheBusinessCap(t *testing.T) {
	svc, pool := newServiceWithPool(t)
	ctx := context.Background()
	user := uuid.New()
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := 0; i < business.MaxBusinessesPerUser*2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			_, _ = svc.Create(ctx, user, "req", "Racer")
		}()
	}
	close(start)
	wg.Wait()
	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM businesses WHERE created_by = $1 AND deleted_at IS NULL`, user).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != business.MaxBusinessesPerUser {
		t.Fatalf("created %d businesses, want exactly %d", n, business.MaxBusinessesPerUser)
	}
}
