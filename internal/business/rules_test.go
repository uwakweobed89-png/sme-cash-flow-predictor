// internal/business/rules_test.go
package business

import (
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/authz"
)

func TestCheckChange(t *testing.T) {
	me, other := uuid.New(), uuid.New()
	owner := Caller{UserID: me, Role: authz.RoleOwner}
	admin := Caller{UserID: me, Role: authz.RoleAdmin}

	tests := []struct {
		name    string
		caller  Caller
		target  uuid.UUID
		current authz.Role
		next    authz.Role
		remove  bool
		owners  int
		want    error
	}{
		{"owner promotes viewer to admin", owner, other, authz.RoleViewer, authz.RoleAdmin, false, 1, nil},
		{"cannot change own role", owner, me, authz.RoleOwner, authz.RoleAdmin, false, 2, ErrSelfRoleChange},
		{"admin cannot grant owner", admin, other, authz.RoleViewer, authz.RoleOwner, false, 1, ErrOwnerOnly},
		{"admin cannot demote an owner", admin, other, authz.RoleOwner, authz.RoleViewer, false, 2, ErrOwnerOnly},
		{"admin cannot remove an owner", admin, other, authz.RoleOwner, "", true, 2, ErrOwnerOnly},
		{"owner can demote another owner when two exist", owner, other, authz.RoleOwner, authz.RoleAdmin, false, 2, nil},
		{"cannot demote the last owner", Caller{UserID: me, Role: authz.RoleOwner}, other, authz.RoleOwner, authz.RoleAdmin, false, 1, ErrLastOwner},
		{"cannot remove the last owner", owner, other, authz.RoleOwner, "", true, 1, ErrLastOwner},
		{"owner can leave when another owner exists", owner, me, authz.RoleOwner, "", true, 2, nil},
		{"last owner cannot leave", owner, me, authz.RoleOwner, "", true, 1, ErrLastOwner},
		{"admin can remove a viewer", admin, other, authz.RoleViewer, "", true, 1, nil},
		{"admin can leave", admin, me, authz.RoleAdmin, "", true, 1, nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := checkChange(tc.caller, tc.target, tc.current, tc.next, tc.remove, tc.owners)
			if !errors.Is(got, tc.want) {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}

func TestCleanName(t *testing.T) {
	good, err := cleanName("  Ade's Pharmacy  ")
	if err != nil || good != "Ade's Pharmacy" {
		t.Fatalf("got %q, %v", good, err)
	}
	for _, bad := range []string{"", "   ", strings.Repeat("a", 121)} {
		if _, err := cleanName(bad); !errors.Is(err, ErrInvalidName) {
			t.Errorf("cleanName(%q) should be ErrInvalidName, got %v", bad, err)
		}
	}
}
