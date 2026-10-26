// internal/server/forecast_integration_test.go
package server_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
)

type forecastBody struct {
	ID           string `json:"id"`
	BusinessID   string `json:"business_id"`
	HorizonDays  int    `json:"horizon_days"`
	Model        string `json:"model"`
	ModelParams  string `json:"model_params"`
	StaleDays    int    `json:"stale_days"`
	Experimental bool   `json:"experimental"`
	Points       []struct {
		Day               string `json:"day"`
		BalanceMedianKobo int64  `json:"balance_median_kobo"`
	} `json:"points"`
}

// seedHistory gives an account 70 days of ledger ending yesterday (UTC), the span the forecast reads.
func (hn *harness) seedHistory(biz, acct string) {
	hn.t.Helper()
	if _, err := hn.pool.Exec(context.Background(), `
		INSERT INTO transactions (business_id, account_id, source, external_id, posted_on, amount_kobo, narration, category, category_rule, categorizer_version)
		SELECT $1, $2, 'csv', 'f' || g, (now() AT TIME ZONE 'utc')::date - 1 - g, 100000 + (g % 7) * 5000, 'seed', 'uncategorized', 'none', 1
		FROM generate_series(0, 69) AS g`, biz, acct); err != nil {
		hn.t.Fatal(err)
	}
}

func forecastPath(biz string) string { return apiBase + "/" + biz + "/forecasts" }

func decodeForecast(t *testing.T, rec *httptest.ResponseRecorder) forecastBody {
	t.Helper()
	var out forecastBody
	if err := json.Unmarshal(decodeEnvelope(t, rec).Data, &out); err != nil {
		t.Fatalf("forecast response %q: %v", rec.Body.String(), err)
	}
	return out
}

func TestForecastRunAndLatestEndToEnd(t *testing.T) {
	hn := setup(t)
	owner := hn.newClient()
	biz := createBusiness(t, owner)
	acct := createAccount(t, owner, biz, "Main")
	hn.seedHistory(biz, acct)

	rec := owner.do("POST", forecastPath(biz), map[string]any{"horizon_days": 30})
	if rec.Code != http.StatusCreated {
		t.Fatalf("first run = %d %s", rec.Code, rec.Body.String())
	}
	first := decodeForecast(t, rec)
	if first.HorizonDays != 30 || len(first.Points) != 30 || !first.Experimental || first.BusinessID != biz || first.ModelParams == "" {
		t.Fatalf("run body: %+v", first)
	}

	again := owner.do("POST", forecastPath(biz), map[string]any{"horizon_days": 30})
	if again.Code != http.StatusOK || decodeForecast(t, again).ID != first.ID {
		t.Fatalf("identical re-run = %d, want 200 and the same run: %s", again.Code, again.Body.String())
	}

	latest := owner.do("GET", forecastPath(biz)+"/latest?horizon_days=30", nil)
	if latest.Code != http.StatusOK {
		t.Fatalf("latest = %d %s", latest.Code, latest.Body.String())
	}
	got := decodeForecast(t, latest)
	if got.ID != first.ID || got.StaleDays != 0 || !got.Experimental || len(got.Points) != 30 {
		t.Fatalf("latest: %+v", got)
	}
	if n := hn.count(`SELECT count(*) FROM audit_events WHERE business_id = $1 AND action = 'run_forecast' AND result = 'allowed'`, biz); n != 1 {
		t.Fatalf("allowed audit rows %d, want 1 (the repeat stores nothing)", n)
	}
}

func TestForecastRolesAndDeniedAuditing(t *testing.T) {
	hn := setup(t)
	owner, viewer, accountant := hn.newClient(), hn.newClient(), hn.newClient()
	biz := createBusiness(t, owner)
	addMember(t, owner, biz, viewer, "viewer")
	addMember(t, owner, biz, accountant, "accountant")
	hn.seedHistory(biz, createAccount(t, owner, biz, "Main"))
	if rec := owner.do("POST", forecastPath(biz), map[string]any{"horizon_days": 7}); rec.Code != http.StatusCreated {
		t.Fatalf("owner run = %d %s", rec.Code, rec.Body.String())
	}

	if rec := viewer.do("GET", forecastPath(biz)+"/latest?horizon_days=7", nil); rec.Code != http.StatusOK {
		t.Errorf("viewer GET latest = %d, want 200", rec.Code)
	}
	runsBefore := hn.count(`SELECT count(*) FROM forecast_runs WHERE business_id = $1`, biz)
	if rec := viewer.do("POST", forecastPath(biz), map[string]any{"horizon_days": 14}); rec.Code != http.StatusForbidden {
		t.Errorf("viewer POST = %d, want 403", rec.Code)
	}
	if n := hn.count(`SELECT count(*) FROM audit_events WHERE business_id = $1 AND user_id = $2 AND action = 'run_forecast' AND result = 'denied'`, biz, viewer.userID); n != 1 {
		t.Errorf("denied audit rows %d, want 1", n)
	}
	if hn.count(`SELECT count(*) FROM forecast_runs WHERE business_id = $1`, biz) != runsBefore {
		t.Error("a denied viewer stored a run")
	}
	if rec := accountant.do("POST", forecastPath(biz), map[string]any{"horizon_days": 14}); rec.Code != http.StatusCreated {
		t.Errorf("accountant POST = %d %s, want 201", rec.Code, rec.Body.String())
	}
}

func TestStrangerGetsTheUniform404OnForecasts(t *testing.T) {
	hn := setup(t)
	owner, stranger := hn.newClient(), hn.newClient()
	biz := createBusiness(t, owner)
	hn.seedHistory(biz, createAccount(t, owner, biz, "Main"))
	if rec := owner.do("POST", forecastPath(biz), map[string]any{"horizon_days": 30}); rec.Code != http.StatusCreated {
		t.Fatalf("owner run = %d", rec.Code)
	}
	auditBefore := hn.count(`SELECT count(*) FROM audit_events`)
	runsBefore := hn.count(`SELECT count(*) FROM forecast_runs`)

	for _, base := range []string{biz, uuid.NewString(), "not-a-uuid"} {
		for name, rec := range map[string]*httptest.ResponseRecorder{
			"POST":   stranger.do("POST", forecastPath(base), map[string]any{"horizon_days": 30}),
			"GET":    stranger.do("GET", forecastPath(base)+"/latest?horizon_days=30", nil),
			"GET 90": stranger.do("GET", forecastPath(base)+"/latest?horizon_days=90", nil),
		} {
			if rec.Code != http.StatusNotFound || decodeEnvelope(t, rec).Error.Code != "not_found" {
				t.Errorf("%s %s = %d %s, want the uniform 404", name, base, rec.Code, rec.Body.String())
			}
			if strings.Contains(rec.Body.String(), "balance") {
				t.Errorf("stranger response leaked forecast data: %s", rec.Body.String())
			}
		}
	}
	if hn.count(`SELECT count(*) FROM audit_events`) != auditBefore || hn.count(`SELECT count(*) FROM forecast_runs`) != runsBefore {
		t.Fatal("stranger probing changed state or wrote audit rows")
	}
}

func TestForecastCrossTenantIsolation(t *testing.T) {
	hn := setup(t)
	a, b := hn.newClient(), hn.newClient()
	bizA, bizB := createBusiness(t, a), createBusiness(t, b)
	hn.seedHistory(bizA, createAccount(t, a, bizA, "A main"))
	hn.seedHistory(bizB, createAccount(t, b, bizB, "B main"))
	if rec := b.do("POST", forecastPath(bizB), map[string]any{"horizon_days": 30}); rec.Code != http.StatusCreated {
		t.Fatalf("b run = %d", rec.Code)
	}
	// A owns bizA only: B's forecast must not be reachable through A's own business id either.
	if rec := a.do("GET", forecastPath(bizA)+"/latest?horizon_days=30", nil); rec.Code != http.StatusNotFound {
		t.Errorf("a has no run yet: %d, want 404", rec.Code)
	}
	if rec := a.do("GET", forecastPath(bizB)+"/latest?horizon_days=30", nil); rec.Code != http.StatusNotFound {
		t.Errorf("a reading b's forecast = %d, want 404", rec.Code)
	}
	if rec := a.do("POST", forecastPath(bizB), map[string]any{"horizon_days": 30}); rec.Code != http.StatusNotFound {
		t.Errorf("a running b's forecast = %d, want 404", rec.Code)
	}
}

func TestForecastInputValidation(t *testing.T) {
	hn := setup(t)
	owner := hn.newClient()
	biz := createBusiness(t, owner)
	hn.seedHistory(biz, createAccount(t, owner, biz, "Main"))

	bad := map[string]*httptest.ResponseRecorder{
		"horizon 8":        owner.do("POST", forecastPath(biz), map[string]any{"horizon_days": 8}),
		"horizon 0":        owner.do("POST", forecastPath(biz), map[string]any{"horizon_days": 0}),
		"missing horizon":  owner.do("POST", forecastPath(biz), map[string]any{}),
		"string horizon":   owner.do("POST", forecastPath(biz), map[string]any{"horizon_days": "30"}),
		"unknown field":    owner.do("POST", forecastPath(biz), map[string]any{"horizon_days": 30, "business_id": uuid.NewString()}),
		"no body":          owner.do("POST", forecastPath(biz), nil),
		"get no horizon":   owner.do("GET", forecastPath(biz)+"/latest", nil),
		"get text horizon": owner.do("GET", forecastPath(biz)+"/latest?horizon_days=abc", nil),
		"get horizon 8":    owner.do("GET", forecastPath(biz)+"/latest?horizon_days=8", nil),
		"get two horizons": owner.do("GET", forecastPath(biz)+"/latest?horizon_days=7&horizon_days=30", nil),
	}
	for name, rec := range bad {
		if rec.Code != http.StatusBadRequest || decodeEnvelope(t, rec).Error.Code != "invalid_request" {
			t.Errorf("%s = %d %s, want 400 invalid_request", name, rec.Code, rec.Body.String())
		}
	}
	if n := hn.count(`SELECT count(*) FROM forecast_runs WHERE business_id = $1`, biz); n != 0 {
		t.Errorf("%d runs stored by invalid requests", n)
	}
	if rec := owner.do("GET", forecastPath(biz)+"/latest?horizon_days=30", nil); rec.Code != http.StatusNotFound {
		t.Errorf("latest before any run = %d, want 404", rec.Code)
	}
}

func TestForecastWithTooLittleHistoryIs422(t *testing.T) {
	hn := setup(t)
	owner := hn.newClient()
	biz := createBusiness(t, owner)
	createAccount(t, owner, biz, "Empty")

	rec := owner.do("POST", forecastPath(biz), map[string]any{"horizon_days": 30})
	if rec.Code != http.StatusUnprocessableEntity || decodeEnvelope(t, rec).Error.Code != "unprocessable" {
		t.Fatalf("no history = %d %s, want 422", rec.Code, rec.Body.String())
	}
	if n := hn.count(`SELECT count(*) FROM forecast_runs WHERE business_id = $1`, biz); n != 0 {
		t.Fatalf("%d runs stored for a refused forecast", n)
	}
}

func TestForecastRunsAreRateLimitedPerUser(t *testing.T) {
	hn := setup(t)
	owner, other := hn.newClient(), hn.newClient()
	biz, otherBiz := createBusiness(t, owner), createBusiness(t, other)
	hn.seedHistory(biz, createAccount(t, owner, biz, "Main"))
	hn.seedHistory(otherBiz, createAccount(t, other, otherBiz, "Main"))

	// The burst is 10: runs 1 to 10 are served, run 11 is the first to be refused.
	for i := 1; i <= 10; i++ {
		if rec := owner.do("POST", forecastPath(biz), map[string]any{"horizon_days": 30}); rec.Code == http.StatusTooManyRequests {
			t.Fatalf("run %d limited, want the burst of 10 to pass", i)
		}
	}
	rec := owner.do("POST", forecastPath(biz), map[string]any{"horizon_days": 30})
	if rec.Code != http.StatusTooManyRequests || rec.Header().Get("Retry-After") == "" || decodeEnvelope(t, rec).Error.Code != "rate_limited" {
		t.Fatalf("run 11 = %d %s, want 429 rate_limited with Retry-After", rec.Code, rec.Body.String())
	}
	if rec := owner.do("GET", forecastPath(biz)+"/latest?horizon_days=30", nil); rec.Code != http.StatusOK {
		t.Errorf("reads must not be charged to the run limit: %d", rec.Code)
	}
	if rec := other.do("POST", forecastPath(otherBiz), map[string]any{"horizon_days": 30}); rec.Code != http.StatusCreated {
		t.Errorf("another user was affected by the first user's limit: %d %s", rec.Code, rec.Body.String())
	}
}

func TestConcurrentIdenticalForecastRunsStoreOne(t *testing.T) {
	hn := setup(t)
	owner := hn.newClient()
	biz := createBusiness(t, owner)
	hn.seedHistory(biz, createAccount(t, owner, biz, "Main"))

	codes := make(chan int, 8)
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			codes <- owner.do("POST", forecastPath(biz), map[string]any{"horizon_days": 14}).Code
		}()
	}
	wg.Wait()
	close(codes)
	created, ok := 0, 0
	for code := range codes {
		switch code {
		case http.StatusCreated:
			created++
		case http.StatusOK:
			ok++
		default:
			t.Errorf("unexpected status %d", code)
		}
	}
	if created != 1 || ok != 7 {
		t.Fatalf("%d created and %d existing, want exactly 1 and 7", created, ok)
	}
	if n := hn.count(`SELECT count(*) FROM forecast_runs WHERE business_id = $1`, biz); n != 1 {
		t.Fatalf("%d runs stored, want 1", n)
	}
}

func TestForecastRoutesOnADeletedBusinessAndWrongMethods(t *testing.T) {
	hn := setup(t)
	owner := hn.newClient()
	biz := createBusiness(t, owner)
	hn.seedHistory(biz, createAccount(t, owner, biz, "Main"))
	if rec := owner.do("POST", forecastPath(biz), map[string]any{"horizon_days": 30}); rec.Code != http.StatusCreated {
		t.Fatalf("run = %d", rec.Code)
	}
	for method, path := range map[string]string{"PUT": forecastPath(biz), "DELETE": forecastPath(biz), "PATCH": forecastPath(biz) + "/latest", "POST ": forecastPath(biz) + "/latest"} {
		if rec := owner.do(strings.TrimSpace(method), path, nil); rec.Code != http.StatusMethodNotAllowed {
			t.Errorf("%s %s = %d, want 405", method, path, rec.Code)
		}
	}
	for _, query := range []string{"+30", "030", "0030", "%2030", "30%20"} {
		if rec := owner.do("GET", forecastPath(biz)+"/latest?horizon_days="+query, nil); rec.Code != http.StatusBadRequest {
			t.Errorf("horizon_days=%q = %d, want 400", query, rec.Code)
		}
	}

	if rec := owner.do("DELETE", apiBase+"/"+biz, nil); rec.Code != http.StatusNoContent && rec.Code != http.StatusOK {
		t.Fatalf("delete business = %d %s", rec.Code, rec.Body.String())
	}
	for name, rec := range map[string]*httptest.ResponseRecorder{
		"POST": owner.do("POST", forecastPath(biz), map[string]any{"horizon_days": 30}),
		"GET":  owner.do("GET", forecastPath(biz)+"/latest?horizon_days=30", nil),
	} {
		if rec.Code != http.StatusNotFound || decodeEnvelope(t, rec).Error.Code != "not_found" {
			t.Errorf("%s on a deleted business = %d %s, want the uniform 404", name, rec.Code, rec.Body.String())
		}
	}
}
