// internal/server/charts_integration_test.go
package server_test

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/google/uuid"
)

func chartsPath(biz, chart string) string { return apiBase + "/" + biz + "/charts/" + chart }

func TestChartsStrangerIs404ViewerIs200(t *testing.T) {
	hn := setup(t)
	owner, viewer, stranger := hn.newClient(), hn.newClient(), hn.newClient()
	biz := createBusiness(t, owner)
	addMember(t, owner, biz, viewer, "viewer")

	for _, chart := range []string{"cash-position", "cash-flow"} {
		for name, c := range map[string]*client{"owner": owner, "viewer": viewer} {
			rec := c.do("GET", chartsPath(biz, chart), nil)
			var body struct {
				State    string            `json:"state"`
				Currency string            `json:"currency"`
				Points   []json.RawMessage `json:"points"`
				Periods  []json.RawMessage `json:"periods"`
			}
			if rec.Code != http.StatusOK || json.Unmarshal(decodeEnvelope(t, rec).Data, &body) != nil || body.State != "empty" || body.Currency != "NGN" {
				t.Errorf("%s GET %s = %d %s, want 200 with state empty and NGN", name, chart, rec.Code, rec.Body.String())
			}
		}
		for _, target := range []string{biz, uuid.NewString(), "not-a-uuid"} {
			rec := stranger.do("GET", chartsPath(target, chart), nil)
			if rec.Code != http.StatusNotFound || decodeEnvelope(t, rec).Error.Code != "not_found" {
				t.Errorf("stranger GET %s on %s = %d %s, want the uniform 404", chart, target, rec.Code, rec.Body.String())
			}
		}
	}
}

func TestChartsRateLimitedPerUser(t *testing.T) {
	hn := setup(t)
	owner, other := hn.newClient(), hn.newClient()
	biz, otherBiz := createBusiness(t, owner), createBusiness(t, other)

	// The burst is 20: requests 1 to 20 are served, 21 is the first refused. Both chart routes share the bucket.
	for i := 1; i <= 20; i++ {
		if rec := owner.do("GET", chartsPath(biz, "cash-position"), nil); rec.Code == http.StatusTooManyRequests {
			t.Fatalf("request %d limited, want the burst of 20 to pass", i)
		}
	}
	rec := owner.do("GET", chartsPath(biz, "cash-flow"), nil)
	if rec.Code != http.StatusTooManyRequests || rec.Header().Get("Retry-After") == "" || decodeEnvelope(t, rec).Error.Code != "rate_limited" {
		t.Fatalf("request 21 = %d %s, want 429 rate_limited with Retry-After", rec.Code, rec.Body.String())
	}
	if rec := other.do("GET", chartsPath(otherBiz, "cash-position"), nil); rec.Code != http.StatusOK {
		t.Errorf("another user was affected by the first user's limit: %d %s", rec.Code, rec.Body.String())
	}
}
