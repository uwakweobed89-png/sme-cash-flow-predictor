// internal/server/connections_integration_test.go
package server_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func withoutRequestID(body string) string {
	if i := strings.Index(body, `"request_id"`); i >= 0 {
		return body[:i]
	}
	return body
}

func connectBody(acct, ref string) map[string]string {
	return map[string]string{"account_id": acct, "provider": "fake", "external_ref": ref}
}

func createConnection(t *testing.T, c *client, biz, acct, ref string) string {
	t.Helper()
	rec := c.do("POST", apiBase+"/"+biz+"/connections", connectBody(acct, ref))
	if rec.Code != http.StatusCreated {
		t.Fatalf("create connection = %d %s", rec.Code, rec.Body.String())
	}
	var conn struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(decodeEnvelope(t, rec).Data, &conn); err != nil || conn.ID == "" {
		t.Fatalf("connection response: %s", rec.Body.String())
	}
	return conn.ID
}

func TestOwnerCreatesAndListsAConnectionWithAnAuditRow(t *testing.T) {
	hn := setup(t)
	owner := hn.newClient()
	biz := createBusiness(t, owner)
	acct := createAccount(t, owner, biz, "Main")
	id := createConnection(t, owner, biz, acct, "acc-1")

	rec := owner.do("GET", apiBase+"/"+biz+"/connections", nil)
	var list []struct {
		ID, Provider, Status string
		ExternalRef          string `json:"external_ref"`
	}
	if rec.Code != http.StatusOK || json.Unmarshal(decodeEnvelope(t, rec).Data, &list) != nil || len(list) != 1 ||
		list[0].ID != id || list[0].Provider != "fake" || list[0].Status != "active" {
		t.Fatalf("list = %d %s", rec.Code, rec.Body.String())
	}
	if n := hn.count(`SELECT count(*) FROM audit_events WHERE business_id = $1 AND action = 'connect_provider' AND result = 'allowed'`, biz); n != 1 {
		t.Fatalf("allowed audit rows = %d, want 1", n)
	}
}

func TestConnectionRulesAndRoles(t *testing.T) {
	hn := setup(t)
	owner, viewer, accountant := hn.newClient(), hn.newClient(), hn.newClient()
	biz := createBusiness(t, owner)
	addMember(t, owner, biz, viewer, "viewer")
	addMember(t, owner, biz, accountant, "accountant")
	acct := createAccount(t, owner, biz, "Main")
	otherBiz := createBusiness(t, owner)
	otherAcct := createAccount(t, owner, otherBiz, "Other")

	if rec := viewer.do("POST", apiBase+"/"+biz+"/connections", connectBody(acct, "acc-1")); rec.Code != http.StatusForbidden {
		t.Fatalf("viewer create = %d", rec.Code)
	}
	if n := hn.count(`SELECT count(*) FROM audit_events WHERE business_id = $1 AND action = 'connect_provider' AND result = 'denied'`, biz); n != 1 {
		t.Fatalf("denied audit rows = %d, want 1", n)
	}
	if rec := accountant.do("POST", apiBase+"/"+biz+"/connections", connectBody(acct, "acc-1")); rec.Code != http.StatusForbidden {
		t.Fatalf("accountant create = %d: only owners and admins connect a provider", rec.Code)
	}
	if rec := viewer.do("GET", apiBase+"/"+biz+"/connections", nil); rec.Code != http.StatusOK {
		t.Fatalf("viewer list = %d", rec.Code)
	}
	if rec := owner.do("POST", apiBase+"/"+biz+"/connections", connectBody(otherAcct, "acc-1")); rec.Code != http.StatusNotFound {
		t.Fatalf("account of another business = %d, want 404", rec.Code)
	}
	if rec := owner.do("POST", apiBase+"/"+biz+"/connections", map[string]string{"account_id": acct, "provider": "mono", "external_ref": "x"}); rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("unknown provider = %d, want 422", rec.Code)
	}
	if rec := owner.do("POST", apiBase+"/"+biz+"/connections", connectBody(acct, "  ")); rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("blank reference = %d, want 422", rec.Code)
	}
	createConnection(t, owner, biz, acct, "acc-1")
	if rec := owner.do("POST", apiBase+"/"+biz+"/connections", connectBody(acct, "acc-1")); rec.Code != http.StatusConflict {
		t.Fatalf("duplicate = %d, want 409", rec.Code)
	}
	// Uniqueness is per business: a reference cannot be squatted, and a 409 reveals nothing about other tenants.
	if rec := owner.do("POST", apiBase+"/"+otherBiz+"/connections", connectBody(otherAcct, "acc-1")); rec.Code != http.StatusCreated {
		t.Fatalf("the same provider reference in another business = %d, want 201", rec.Code)
	}
}

func TestManualSyncEnqueuesOneJobPerDayAndRespectsRoles(t *testing.T) {
	hn := setup(t)
	owner, accountant, viewer := hn.newClient(), hn.newClient(), hn.newClient()
	biz := createBusiness(t, owner)
	addMember(t, owner, biz, accountant, "accountant")
	addMember(t, owner, biz, viewer, "viewer")
	acct := createAccount(t, owner, biz, "Main")
	conn := createConnection(t, owner, biz, acct, "acc-1")
	path := apiBase + "/" + biz + "/connections/" + conn + "/sync"

	first := owner.do("POST", path, nil)
	second := accountant.do("POST", path, nil)
	if first.Code != http.StatusAccepted || second.Code != http.StatusAccepted {
		t.Fatalf("sync = %d and %d", first.Code, second.Code)
	}
	var a, b struct {
		JobID string `json:"job_id"`
	}
	if json.Unmarshal(decodeEnvelope(t, first).Data, &a) != nil || json.Unmarshal(decodeEnvelope(t, second).Data, &b) != nil || a.JobID == "" || a.JobID != b.JobID {
		t.Fatalf("same-day syncs must share one job: %q vs %q", a.JobID, b.JobID)
	}
	if n := hn.count(`SELECT count(*) FROM jobs WHERE type = 'sync_provider'`); n != 1 {
		t.Fatalf("jobs = %d, want 1", n)
	}
	if rec := viewer.do("POST", path, nil); rec.Code != http.StatusForbidden {
		t.Fatalf("viewer sync = %d, want 403", rec.Code)
	}
	if rec := owner.do("POST", apiBase+"/"+biz+"/connections/"+uuid.NewString()+"/sync", nil); rec.Code != http.StatusNotFound {
		t.Fatalf("unknown connection = %d, want 404", rec.Code)
	}
	if rec := owner.do("POST", apiBase+"/"+biz+"/connections/not-a-uuid/sync", nil); rec.Code != http.StatusNotFound {
		t.Fatalf("malformed connection id = %d, want 404", rec.Code)
	}
}

func TestConnectionFromAnotherBusinessCannotBeSyncedAndEnqueuesNothing(t *testing.T) {
	hn := setup(t)
	owner, other := hn.newClient(), hn.newClient()
	biz := createBusiness(t, owner)
	acct := createAccount(t, owner, biz, "Main")
	conn := createConnection(t, owner, biz, acct, "acc-1")
	otherBiz := createBusiness(t, other)

	if rec := other.do("POST", apiBase+"/"+otherBiz+"/connections/"+conn+"/sync", nil); rec.Code != http.StatusNotFound {
		t.Fatalf("cross-business sync = %d, want 404", rec.Code)
	}
	if n := hn.count(`SELECT count(*) FROM jobs`); n != 0 {
		t.Fatalf("a refused sync enqueued %d jobs", n)
	}
}

func TestStrangerCannotTouchConnections(t *testing.T) {
	hn := setup(t)
	owner, stranger := hn.newClient(), hn.newClient()
	biz := createBusiness(t, owner)
	acct := createAccount(t, owner, biz, "Main")
	conn := createConnection(t, owner, biz, acct, "acc-1")
	auditBefore := hn.count(`SELECT count(*) FROM audit_events`)

	var bodies []string
	for _, base := range []string{biz, uuid.NewString(), "not-a-uuid"} {
		for _, call := range []*httptest.ResponseRecorder{
			stranger.do("GET", apiBase+"/"+base+"/connections", nil),
			stranger.do("POST", apiBase+"/"+base+"/connections", connectBody(acct, "acc-2")),
			stranger.do("POST", apiBase+"/"+base+"/connections/"+conn+"/sync", nil),
		} {
			if call.Code != http.StatusNotFound {
				t.Fatalf("stranger on %s = %d %s", base, call.Code, call.Body.String())
			}
			bodies = append(bodies, withoutRequestID(call.Body.String()))
		}
	}
	for _, b := range bodies {
		if b != bodies[0] {
			t.Fatalf("stranger responses differ: %q vs %q", b, bodies[0])
		}
	}
	if hn.count(`SELECT count(*) FROM audit_events`) != auditBefore || hn.count(`SELECT count(*) FROM jobs`) != 0 {
		t.Fatal("stranger calls changed state")
	}
}
