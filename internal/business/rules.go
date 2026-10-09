// internal/business/rules.go
package business

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/authz"
)

const maxNameRunes = 120

func cleanName(raw string) (string, error) {
	name := strings.TrimSpace(raw)
	if n := utf8.RuneCountInString(name); n < 1 || n > maxNameRunes {
		return "", ErrInvalidName
	}
	// Control characters (NUL, newlines, tabs, escapes) have no place in a display name, and
	// NUL would otherwise reach Postgres as a driver error and surface as a 500.
	if strings.ContainsFunc(name, unicode.IsControl) {
		return "", ErrInvalidName
	}
	return name, nil
}

// checkChange enforces the member-change invariants. owners is the current owner count,
// read under a row lock by the caller. For a removal, next is ignored.
func checkChange(caller Caller, target uuid.UUID, current, next authz.Role, remove bool, owners int) error {
	if !remove && caller.UserID == target {
		return ErrSelfRoleChange
	}
	touchesOwner := current == authz.RoleOwner || (!remove && next == authz.RoleOwner)
	if touchesOwner && caller.Role != authz.RoleOwner {
		return ErrOwnerOnly
	}
	losesOwner := current == authz.RoleOwner && (remove || next != authz.RoleOwner)
	if losesOwner && owners <= 1 {
		return ErrLastOwner
	}
	return nil
}
