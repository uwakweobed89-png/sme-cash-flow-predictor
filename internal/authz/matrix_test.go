// internal/authz/matrix_test.go
package authz

import "testing"

// expected is written out independently from matrix.go so a typo in one is caught by the other.
// Columns: owner, admin, accountant, viewer.
var expected = map[Action]string{
	"view_business":             "oaav",
	"edit_business_settings":    "oa--",
	"delete_business":           "o---",
	"view_members":              "oaav",
	"invite_member":             "oa--",
	"change_member_role":        "oa--",
	"remove_member":             "oa--",
	"view_provider_connections": "oaav",
	"connect_provider":          "oa--",
	"disconnect_provider":       "oa--",
	"trigger_manual_sync":       "oaa-",
	"view_transactions":         "oaav",
	"view_invoices":             "oaav",
	"upload_invoice":            "oaa-",
	"edit_invoice":              "oaa-",
	"delete_invoice":            "oa--",
	"view_forecast":             "oaav",
	"run_forecast":              "oaa-",
	"view_forecast_history":     "oaav",
	"view_scenarios":            "oaav",
	"create_scenario":           "oaa-",
	"delete_scenario":           "oa--",
	"view_alerts":               "oaav",
	"acknowledge_alert":         "oaa-",
	"view_recommendations":      "oaav",
	"view_audit_log":            "oa--",
	"use_chatbot":               "oaav",
	"view_charts":               "oaav",
	"create_financial_account":  "oaa-",
	"import_transactions":       "oaa-",
}

var roles = []Role{RoleOwner, RoleAdmin, RoleAccountant, RoleViewer}

func TestMatrixMatchesArchitectureTable(t *testing.T) {
	for action, cells := range expected {
		if len(cells) != len(roles) {
			t.Fatalf("bad test row for %s", action)
		}
		for i, role := range roles {
			want := cells[i] != '-'
			if got := Can(role, action); got != want {
				t.Errorf("Can(%s, %s) = %v, want %v", role, action, got, want)
			}
		}
	}
}

func TestMatrixHasNoUndocumentedActions(t *testing.T) {
	if len(matrix) != len(expected) {
		t.Fatalf("matrix has %d actions, architecture table has %d", len(matrix), len(expected))
	}
	for action := range matrix {
		if _, ok := expected[action]; !ok {
			t.Errorf("action %q is not in the architecture table", action)
		}
	}
}

func TestDefaultDeny(t *testing.T) {
	if Can(RoleOwner, "does_not_exist") {
		t.Error("unknown action must be denied even for owner")
	}
	if Can("superuser", "view_business") {
		t.Error("unknown role must be denied")
	}
	if Can("", "view_business") {
		t.Error("empty role must be denied")
	}
}

func TestParseRole(t *testing.T) {
	for _, name := range []string{"owner", "admin", "accountant", "viewer"} {
		if r, ok := ParseRole(name); !ok || string(r) != name {
			t.Errorf("ParseRole(%q) = %q, %v", name, r, ok)
		}
	}
	for _, bad := range []string{"", "OWNER", "root", "owner "} {
		if _, ok := ParseRole(bad); ok {
			t.Errorf("ParseRole(%q) should fail", bad)
		}
	}
}
