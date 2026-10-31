// internal/server/alerts_integration_test.go
package server_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
)

type alertBody struct {
	ID             string  `json:"id"`
	BusinessID     string  `json:"business_id"`
	Status         string  `json:"status"`
	AcknowledgedBy *string `json:"acknowledged_by"`
	AcknowledgedAt *string `json:"acknowledged_at"`
	Severity       string  `json:"severity"`
	// AcknowledgedSeverity is the severity the acknowledger saw.
	AcknowledgedSeverity *string `json:"acknowledged_severity"`
	Summary              string  `json:"summary"`
}

func alertsPath(biz string) string { return apiBase + "/" + biz + "/alerts" }

func ackPath(biz, alert string) string { return alertsPath(biz) + "/" + alert + "/ack" }

// seedAlert stores one alert directly. The unique index allows one unresolved alert per business, so tests
// that need several seed resolved ones first.
func (hn *harness) seedAlert(biz, status string) string {
	hn.t.Helper()
	var id string
	err := hn.pool.QueryRow(context.Background(), `
		INSERT INTO alerts (business_id, forecast_run_id, kind, severity, status, first_breach_day, reserve_kobo, lower_kobo, median_kobo, resolved_at)
		VALUES ($1, gen_random_uuid(), 'low_balance', 'warning', $2, '2026-11-11', 1000000, 500000, 2000000,
			CASE WHEN $2 = 'resolved' THEN now() END)
		RETURNING id`, biz, status).Scan(&id)
	if err != nil {
		hn.t.Fatal(err)
	}
	return id
}

func decodeAlert(t *testing.T, rec *httptest.ResponseRecorder) alertBody {
	t.Helper()
	var out alertBody
	if err := json.Unmarshal(decodeEnvelope(t, rec).Data, &out); err != nil {
		t.Fatalf("alert response %q: %v", rec.Body.String(), err)
	}
	return out
}

func decodeAlertList(t *testing.T, rec *httptest.ResponseRecorder) []alertBody {
	t.Helper()
	var out struct {
		Alerts []alertBody `json:"alerts"`
	}
	if err := json.Unmarshal(decodeEnvelope(t, rec).Data, &out); err != nil {
		t.Fatalf("alert list response %q: %v", rec.Body.String(), err)
	}
	return out.Alerts
}

func TestListAlertsRolesAndStrangers(t *testing.T) {
	hn := setup(t)
	owner, viewer, stranger := hn.newClient(), hn.newClient(), hn.newClient()
	biz := createBusiness(t, owner)
	addMember(t, owner, biz, viewer, "viewer")
	resolved := hn.seedAlert(biz, "resolved")
	open := hn.seedAlert(biz, "open")

	for name, c := range map[string]*client{"owner": owner, "viewer": viewer} {
		rec := c.do("GET", alertsPath(biz), nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s GET = %d %s, want 200", name, rec.Code, rec.Body.String())
		}
		got := decodeAlertList(t, rec)
		if len(got) != 1 || got[0].ID != open || got[0].BusinessID != biz {
			t.Errorf("%s default list %+v, want only the open alert %s (not resolved %s)", name, got, open, resolved)
		}
	}
	rec := owner.do("GET", alertsPath(biz)+"?status=resolved", nil)
	if got := decodeAlertList(t, rec); rec.Code != http.StatusOK || len(got) != 1 || got[0].ID != resolved {
		t.Errorf("status=resolved = %d %+v, want the resolved alert", rec.Code, got)
	}

	for _, base := range []string{biz, uuid.NewString(), "not-a-uuid"} {
		rec := stranger.do("GET", alertsPath(base), nil)
		if rec.Code != http.StatusNotFound || decodeEnvelope(t, rec).Error.Code != "not_found" {
			t.Errorf("stranger GET %s = %d %s, want the uniform 404", base, rec.Code, rec.Body.String())
		}
	}
}

func TestListStatusFilterRejectsUnknownValue(t *testing.T) {
	hn := setup(t)
	owner := hn.newClient()
	biz := createBusiness(t, owner)
	for _, query := range []string{"?status=bogus", "?status=", "?status=open&status=resolved", "?status=OPEN"} {
		rec := owner.do("GET", alertsPath(biz)+query, nil)
		if rec.Code != http.StatusBadRequest || decodeEnvelope(t, rec).Error.Code != "invalid_request" {
			t.Errorf("GET %s = %d %s, want 400 invalid_request", query, rec.Code, rec.Body.String())
		}
	}
}

func TestAckWritesAuditRow(t *testing.T) {
	hn := setup(t)
	owner := hn.newClient()
	biz := createBusiness(t, owner)
	alert := hn.seedAlert(biz, "open")

	rec := owner.do("POST", ackPath(biz, alert), map[string]any{"expected_severity": "warning"})
	if rec.Code != http.StatusOK {
		t.Fatalf("ack = %d %s", rec.Code, rec.Body.String())
	}
	got := decodeAlert(t, rec)
	if got.ID != alert || got.Status != "acknowledged" || got.AcknowledgedBy == nil || *got.AcknowledgedBy != owner.userID.String() || got.AcknowledgedAt == nil {
		t.Fatalf("acked alert %+v", got)
	}
	if got.AcknowledgedSeverity == nil || *got.AcknowledgedSeverity != "warning" {
		t.Fatalf("acknowledged_severity %v, want warning", got.AcknowledgedSeverity)
	}
	if n := hn.count(`SELECT count(*) FROM audit_events WHERE business_id = $1 AND user_id = $2 AND entity_type = 'alert' AND entity_id = $3 AND action = 'acknowledge_alert' AND result = 'allowed'`, biz, owner.userID, alert); n != 1 {
		t.Fatalf("allowed audit rows %d, want 1", n)
	}
}

func TestAckIsIdempotentAndKeepsFirstAcknowledger(t *testing.T) {
	hn := setup(t)
	owner, accountant := hn.newClient(), hn.newClient()
	biz := createBusiness(t, owner)
	addMember(t, owner, biz, accountant, "accountant")
	alert := hn.seedAlert(biz, "open")

	first := owner.do("POST", ackPath(biz, alert), map[string]any{"expected_severity": "warning"})
	if first.Code != http.StatusOK {
		t.Fatalf("first ack = %d %s", first.Code, first.Body.String())
	}
	second := accountant.do("POST", ackPath(biz, alert), map[string]any{"expected_severity": "warning"})
	if second.Code != http.StatusOK {
		t.Fatalf("second ack = %d %s, want 200", second.Code, second.Body.String())
	}
	a, b := decodeAlert(t, first), decodeAlert(t, second)
	if b.Status != "acknowledged" || b.AcknowledgedBy == nil || *b.AcknowledgedBy != owner.userID.String() || a.AcknowledgedAt == nil || b.AcknowledgedAt == nil || *a.AcknowledgedAt != *b.AcknowledgedAt {
		t.Fatalf("second ack %+v, want the first acknowledger %s and timestamp %v kept", b, owner.userID, a.AcknowledgedAt)
	}
	if n := hn.count(`SELECT count(*) FROM audit_events WHERE business_id = $1 AND action = 'acknowledge_alert'`, biz); n != 1 {
		t.Fatalf("audit rows %d, want 1 (the repeat changes nothing)", n)
	}
}

func TestAckByViewerIs403WithDeniedAudit(t *testing.T) {
	hn := setup(t)
	owner, viewer := hn.newClient(), hn.newClient()
	biz := createBusiness(t, owner)
	addMember(t, owner, biz, viewer, "viewer")
	alert := hn.seedAlert(biz, "open")

	rec := viewer.do("POST", ackPath(biz, alert), map[string]any{"expected_severity": "warning"})
	if rec.Code != http.StatusForbidden || decodeEnvelope(t, rec).Error.Code != "forbidden" {
		t.Fatalf("viewer ack = %d %s, want 403", rec.Code, rec.Body.String())
	}
	if n := hn.count(`SELECT count(*) FROM audit_events WHERE business_id = $1 AND user_id = $2 AND action = 'acknowledge_alert' AND result = 'denied'`, biz, viewer.userID); n != 1 {
		t.Errorf("denied audit rows %d, want 1", n)
	}
	if n := hn.count(`SELECT count(*) FROM alerts WHERE id = $1 AND status = 'open' AND acknowledged_by IS NULL`, alert); n != 1 {
		t.Error("a denied viewer changed the alert")
	}
}

func TestAckResolvedAlertIs409(t *testing.T) {
	hn := setup(t)
	owner := hn.newClient()
	biz := createBusiness(t, owner)
	alert := hn.seedAlert(biz, "resolved")

	rec := owner.do("POST", ackPath(biz, alert), map[string]any{"expected_severity": "warning"})
	if rec.Code != http.StatusConflict || decodeEnvelope(t, rec).Error.Code != "conflict" {
		t.Fatalf("ack resolved = %d %s, want 409 conflict", rec.Code, rec.Body.String())
	}
	if n := hn.count(`SELECT count(*) FROM alerts WHERE id = $1 AND status = 'resolved' AND acknowledged_by IS NULL`, alert); n != 1 {
		t.Error("acknowledging a resolved alert changed it")
	}
}

func TestAckMalformedAlertIdIs404(t *testing.T) {
	hn := setup(t)
	owner := hn.newClient()
	biz := createBusiness(t, owner)
	unknown := owner.do("POST", ackPath(biz, uuid.NewString()), map[string]any{"expected_severity": "warning"})
	for _, id := range []string{"not-a-uuid", "123", "%00"} {
		rec := owner.do("POST", ackPath(biz, id), map[string]any{"expected_severity": "warning"})
		if rec.Code != http.StatusNotFound || withoutRequestID(rec.Body.String()) != withoutRequestID(unknown.Body.String()) {
			t.Errorf("ack %q = %d %s, want the unknown-id 404 %s", id, rec.Code, rec.Body.String(), unknown.Body.String())
		}
	}
}

func TestAckAnotherBusinessAlertIs404AndChangesNothing(t *testing.T) {
	hn := setup(t)
	alice, bob := hn.newClient(), hn.newClient()
	aliceBiz, bobBiz := createBusiness(t, alice), createBusiness(t, bob)
	bobAlert := hn.seedAlert(bobBiz, "open")
	auditBefore := hn.count(`SELECT count(*) FROM audit_events`)

	unknown := alice.do("POST", ackPath(aliceBiz, uuid.NewString()), map[string]any{"expected_severity": "warning"})
	if unknown.Code != http.StatusNotFound {
		t.Fatalf("unknown id = %d, want 404", unknown.Code)
	}
	rec := alice.do("POST", ackPath(aliceBiz, bobAlert), map[string]any{"expected_severity": "warning"})
	if rec.Code != http.StatusNotFound || withoutRequestID(rec.Body.String()) != withoutRequestID(unknown.Body.String()) {
		t.Fatalf("other business alert = %d %s, want exactly the unknown-id body %s", rec.Code, rec.Body.String(), unknown.Body.String())
	}
	if n := hn.count(`SELECT count(*) FROM alerts WHERE id = $1 AND status = 'open' AND acknowledged_by IS NULL AND acknowledged_at IS NULL`, bobAlert); n != 1 {
		t.Error("the other business's alert was changed")
	}
	if hn.count(`SELECT count(*) FROM audit_events`) != auditBefore {
		t.Error("a cross-business ack wrote audit rows")
	}
}

func TestAckRequiresAValidExpectedSeverity(t *testing.T) {
	hn := setup(t)
	owner := hn.newClient()
	biz := createBusiness(t, owner)
	alert := hn.seedAlert(biz, "open")

	bodies := map[string]any{
		"no body":         nil,
		"empty object":    map[string]any{},
		"empty severity":  map[string]any{"expected_severity": ""},
		"unknown value":   map[string]any{"expected_severity": "info"},
		"wrong case":      map[string]any{"expected_severity": "WARNING"},
		"wrong type":      map[string]any{"expected_severity": 1},
		"unknown field":   map[string]any{"expected_severity": "warning", "status": "resolved"},
		"misspelled name": map[string]any{"severity": "warning"},
	}
	for name, body := range bodies {
		rec := owner.do("POST", ackPath(biz, alert), body)
		if rec.Code != http.StatusBadRequest || decodeEnvelope(t, rec).Error.Code != "invalid_request" {
			t.Errorf("%s: ack = %d %s, want 400 invalid_request", name, rec.Code, rec.Body.String())
		}
	}
	if n := hn.count(`SELECT count(*) FROM alerts WHERE id = $1 AND status = 'open' AND acknowledged_by IS NULL`, alert); n != 1 {
		t.Error("a rejected body changed the alert")
	}
	if n := hn.count(`SELECT count(*) FROM audit_events WHERE business_id = $1 AND action = 'acknowledge_alert'`, biz); n != 0 {
		t.Errorf("%d audit rows after rejected bodies, want 0", n)
	}
}

func TestAckWithOutdatedSeverityIs409WithTheCurrentAlert(t *testing.T) {
	hn := setup(t)
	owner := hn.newClient()
	biz := createBusiness(t, owner)
	alert := hn.seedAlert(biz, "open") // severity warning

	rec := owner.do("POST", ackPath(biz, alert), map[string]any{"expected_severity": "critical"})
	env := decodeEnvelope(t, rec)
	if rec.Code != http.StatusConflict || env.Error.Code != "severity_changed" {
		t.Fatalf("ack = %d %s, want 409 severity_changed", rec.Code, rec.Body.String())
	}
	var details struct {
		Alert alertBody `json:"alert"`
	}
	if err := json.Unmarshal(env.Error.Details, &details); err != nil || details.Alert.ID != alert || details.Alert.Severity != "warning" || details.Alert.Status != "open" {
		t.Fatalf("details %s (%v), want the current open warning alert", env.Error.Details, err)
	}
	if n := hn.count(`SELECT count(*) FROM alerts WHERE id = $1 AND status = 'open' AND acknowledged_by IS NULL AND acknowledged_severity IS NULL`, alert); n != 1 {
		t.Error("a refused ack changed the alert")
	}
	if n := hn.count(`SELECT count(*) FROM audit_events WHERE business_id = $1 AND action = 'acknowledge_alert'`, biz); n != 0 {
		t.Errorf("%d audit rows after a refused ack, want 0", n)
	}
}

func TestAckRejectsMalformedRawBodies(t *testing.T) {
	hn := setup(t)
	owner := hn.newClient()
	biz := createBusiness(t, owner)
	alert := hn.seedAlert(biz, "open")

	raws := map[string]string{
		"null":          `null`,
		"empty":         ``,
		"trailing data": `{"expected_severity":"warning"}{}`,
		"not json":      `warning`,
		"array":         `["warning"]`,
	}
	for name, raw := range raws {
		rec := owner.raw("POST", ackPath(biz, alert), strings.NewReader(raw))
		if rec.Code != http.StatusBadRequest || decodeEnvelope(t, rec).Error.Code != "invalid_request" {
			t.Errorf("%s: ack = %d %s, want 400 invalid_request", name, rec.Code, rec.Body.String())
		}
	}
	big := `{"expected_severity":"` + strings.Repeat("a", 1<<21) + `"}`
	if rec := owner.raw("POST", ackPath(biz, alert), strings.NewReader(big)); rec.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("oversized body = %d, want 413", rec.Code)
	}
	if n := hn.count(`SELECT count(*) FROM alerts WHERE id = $1 AND status = 'open' AND acknowledged_by IS NULL`, alert); n != 1 {
		t.Error("a rejected body changed the alert")
	}
}
