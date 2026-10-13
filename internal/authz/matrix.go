// internal/authz/matrix.go
package authz

import "errors"

// ErrNoMembership means the caller has no active membership in the business.
var ErrNoMembership = errors.New("no membership")

type Role string

const (
	RoleOwner      Role = "owner"
	RoleAdmin      Role = "admin"
	RoleAccountant Role = "accountant"
	RoleViewer     Role = "viewer"
)

func ParseRole(s string) (Role, bool) {
	switch Role(s) {
	case RoleOwner, RoleAdmin, RoleAccountant, RoleViewer:
		return Role(s), true
	}
	return "", false
}

type Action string

const (
	ViewBusiness           Action = "view_business"
	EditBusinessSettings   Action = "edit_business_settings"
	DeleteBusiness         Action = "delete_business"
	ViewMembers            Action = "view_members"
	InviteMember           Action = "invite_member"
	ChangeMemberRole       Action = "change_member_role"
	RemoveMember           Action = "remove_member"
	ViewProviderConnection Action = "view_provider_connections"
	ConnectProvider        Action = "connect_provider"
	DisconnectProvider     Action = "disconnect_provider"
	TriggerManualSync      Action = "trigger_manual_sync"
	ViewTransactions       Action = "view_transactions"
	ViewInvoices           Action = "view_invoices"
	UploadInvoice          Action = "upload_invoice"
	EditInvoice            Action = "edit_invoice"
	DeleteInvoice          Action = "delete_invoice"
	ViewForecast           Action = "view_forecast"
	RunForecast            Action = "run_forecast"
	ViewForecastHistory    Action = "view_forecast_history"
	ViewScenarios          Action = "view_scenarios"
	CreateScenario         Action = "create_scenario"
	DeleteScenario         Action = "delete_scenario"
	ViewAlerts             Action = "view_alerts"
	AcknowledgeAlert       Action = "acknowledge_alert"
	ViewRecommendations    Action = "view_recommendations"
	ViewAuditLog           Action = "view_audit_log"
	UseChatbot             Action = "use_chatbot"
	ViewCharts             Action = "view_charts"
	CreateFinancialAccount Action = "create_financial_account"
	ImportTransactions     Action = "import_transactions"
)

var (
	everyone   = []Role{RoleOwner, RoleAdmin, RoleAccountant, RoleViewer}
	writers    = []Role{RoleOwner, RoleAdmin, RoleAccountant}
	managers   = []Role{RoleOwner, RoleAdmin}
	ownersOnly = []Role{RoleOwner}
)

var matrix = map[Action][]Role{
	ViewBusiness:           everyone,
	EditBusinessSettings:   managers,
	DeleteBusiness:         ownersOnly,
	ViewMembers:            everyone,
	InviteMember:           managers,
	ChangeMemberRole:       managers,
	RemoveMember:           managers,
	ViewProviderConnection: everyone,
	ConnectProvider:        managers,
	DisconnectProvider:     managers,
	TriggerManualSync:      writers,
	ViewTransactions:       everyone,
	ViewInvoices:           everyone,
	UploadInvoice:          writers,
	EditInvoice:            writers,
	DeleteInvoice:          managers,
	ViewForecast:           everyone,
	RunForecast:            writers,
	ViewForecastHistory:    everyone,
	ViewScenarios:          everyone,
	CreateScenario:         writers,
	DeleteScenario:         managers,
	ViewAlerts:             everyone,
	AcknowledgeAlert:       writers,
	ViewRecommendations:    everyone,
	ViewAuditLog:           managers,
	UseChatbot:             everyone,
	ViewCharts:             everyone,
	CreateFinancialAccount: writers,
	ImportTransactions:     writers,
}

// Can reports whether role may perform action. Anything not listed is denied.
func Can(role Role, action Action) bool {
	for _, allowed := range matrix[action] {
		if allowed == role {
			return true
		}
	}
	return false
}
