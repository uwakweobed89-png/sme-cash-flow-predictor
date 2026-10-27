// internal/server/demo_integration_test.go
package server_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const demoPath = "/api/v1/demo/business"

type demoBody struct {
	ID                   string `json:"id"`
	IsDemo               bool   `json:"is_demo"`
	OperatingReserveKobo int64  `json:"operating_reserve_kobo"`
}

func decodeDemo(t *testing.T, rec *httptest.ResponseRecorder) demoBody {
	t.Helper()
	var out demoBody
	if err := json.Unmarshal(decodeEnvelope(t, rec).Data, &out); err != nil {
		t.Fatalf("demo response %q: %v", rec.Body.String(), err)
	}
	return out
}

func TestDemoCreatesThenReturnsTheSameBusiness(t *testing.T) {
	hn := setup(t)
	user := hn.newClient()

	first := user.do("POST", demoPath, nil)
	if first.Code != http.StatusCreated {
		t.Fatalf("first call = %d %s, want 201", first.Code, first.Body.String())
	}
	created := decodeDemo(t, first)
	if !created.IsDemo || created.OperatingReserveKobo <= 0 || created.ID == "" {
		t.Fatalf("created demo %+v, want is_demo true and a reserve", created)
	}
	second := user.do("POST", demoPath, nil)
	if second.Code != http.StatusOK {
		t.Fatalf("second call = %d %s, want 200", second.Code, second.Body.String())
	}
	if again := decodeDemo(t, second); again.ID != created.ID || !again.IsDemo {
		t.Errorf("second call %+v, want the first business %s", again, created.ID)
	}
	if rec := user.do("GET", apiBase+"/"+created.ID+"/alerts", nil); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "low_balance") {
		t.Errorf("alerts for the demo = %d %s, want the low_balance alert", rec.Code, rec.Body.String())
	}
}

func TestDemoRejectsABody(t *testing.T) {
	hn := setup(t)
	user := hn.newClient()
	for name, body := range map[string]string{"object": `{"name":"x"}`, "array": `[]`, "text": `hello`} {
		if rec := user.raw("POST", demoPath, strings.NewReader(body)); rec.Code != http.StatusBadRequest {
			t.Errorf("%s body = %d %s, want 400", name, rec.Code, rec.Body.String())
		}
	}
	if rec := hn.newClient().raw("POST", demoPath, strings.NewReader(strings.Repeat("a", 4096))); rec.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("oversized body = %d, want 413", rec.Code)
	}
	if n := hn.count(`SELECT count(*) FROM businesses`); n != 0 {
		t.Errorf("rejected bodies created %d businesses", n)
	}
}

func TestDemoAnonymousIs401(t *testing.T) {
	hn := setup(t)
	anon := hn.newClient()
	anon.token = ""
	if rec := anon.do("POST", demoPath, nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous = %d %s, want 401", rec.Code, rec.Body.String())
	}
	if n := hn.count(`SELECT count(*) FROM businesses`); n != 0 {
		t.Errorf("anonymous call created %d businesses", n)
	}
}

func TestDemoBusinessIsPrivateToItsCreator(t *testing.T) {
	hn := setup(t)
	owner, other := hn.newClient(), hn.newClient()
	id := decodeDemo(t, owner.do("POST", demoPath, nil)).ID

	for _, suffix := range []string{"", "/alerts", "/forecasts/latest", "/accounts", "/transactions", "/members"} {
		rec := other.do("GET", apiBase+"/"+id+suffix, nil)
		if rec.Code != http.StatusNotFound {
			t.Errorf("another user GET %s = %d %s, want 404", suffix, rec.Code, rec.Body.String())
		}
	}
	if list := other.do("GET", apiBase, nil); strings.Contains(list.Body.String(), id) {
		t.Error("another user's business list contains the demo business")
	}
	otherDemo := decodeDemo(t, other.do("POST", demoPath, nil))
	if otherDemo.ID == id {
		t.Error("two users share one demo business")
	}
	if n := hn.count(`SELECT count(*) FROM businesses WHERE is_demo`); n != 2 {
		t.Errorf("demo businesses %d, want one per user (2)", n)
	}
}

func TestDemoRateLimited(t *testing.T) {
	hn := setup(t)
	user := hn.newClient()
	for i := 0; i < 3; i++ {
		if rec := user.do("POST", demoPath, nil); rec.Code >= http.StatusBadRequest {
			t.Fatalf("call %d = %d %s, want success inside the burst", i+1, rec.Code, rec.Body.String())
		}
	}
	rec := user.do("POST", demoPath, nil)
	if rec.Code != http.StatusTooManyRequests || rec.Header().Get("Retry-After") == "" {
		t.Fatalf("4th call = %d %s, want 429 with Retry-After", rec.Code, rec.Body.String())
	}
	// The limit is per user: another user is unaffected.
	if rec := hn.newClient().do("POST", demoPath, nil); rec.Code != http.StatusCreated {
		t.Errorf("other user = %d, want 201", rec.Code)
	}
}
