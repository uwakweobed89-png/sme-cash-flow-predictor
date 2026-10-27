package server_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/alerts"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/business"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/connections"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/db"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/demo"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/charts"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/forecastrun"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/jobs"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/ledger"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/provider"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/provider/fake"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/server"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/testdb"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/testutil"
)

const apiBase = "/api/v1/businesses"

type client struct {
	t      *testing.T
	h      http.Handler
	token  string
	userID uuid.UUID
}

type harness struct {
	t         *testing.T
	pool      *pgxpool.Pool
	newClient func() *client
}

func setup(t *testing.T) *harness {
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

	issuer := testutil.NewIssuer(t)
	businessSvc, ledgerSvc, forecastSvc, alertsSvc := business.NewService(pool), ledger.NewService(pool), forecastrun.NewService(pool), alerts.NewService(pool)
	handler := server.New(server.Deps{
		Logger:     slog.New(slog.NewTextHandler(io.Discard, nil)),
		DB:         pool,
		Verifier:   issuer.Verifier(),
		Businesses: businessSvc,
		Ledger:     ledgerSvc,
		Forecasts:  forecastSvc,
		Alerts:     alertsSvc,
		Demo:       demo.NewService(pool, businessSvc, ledgerSvc, forecastSvc, alertsSvc),
		Charts:     charts.NewService(pool, forecastrun.NewService(pool)),
		Connections: connections.NewService(pool, jobs.NewQueue(pool),
			provider.NewRegistry(fake.New([]byte("test-secret-not-real"), nil))),
		Auditor: pool,
	})
	return &harness{t: t, pool: pool, newClient: func() *client {
		id := uuid.New()
		return &client{t: t, h: handler, token: issuer.Token(id), userID: id}
	}}
}

func (hn *harness) count(query string, args ...any) int {
	hn.t.Helper()
	var n int
	if err := hn.pool.QueryRow(context.Background(), query, args...).Scan(&n); err != nil {
		hn.t.Fatal(err)
	}
	return n
}

func (c *client) raw(method, path string, body io.Reader) *httptest.ResponseRecorder {
	c.t.Helper()
	req := httptest.NewRequest(method, path, body)
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	rec := httptest.NewRecorder()
	c.h.ServeHTTP(rec, req)
	return rec
}

func (c *client) do(method, path string, body any) *httptest.ResponseRecorder {
	c.t.Helper()
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			c.t.Fatal(err)
		}
		reader = bytes.NewReader(raw)
	}
	return c.raw(method, path, reader)
}

func createBusiness(t *testing.T, c *client) string {
	t.Helper()
	rec := c.do("POST", apiBase, map[string]string{"name": "Ade Pharmacy"})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create business = %d %s", rec.Code, rec.Body.String())
	}
	var body struct {
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || body.Data.ID == "" {
		t.Fatalf("create response: %v %s", err, rec.Body.String())
	}
	return body.Data.ID
}

func addMember(t *testing.T, owner *client, id string, who *client, role string) {
	t.Helper()
	rec := owner.do("POST", apiBase+"/"+id+"/members", map[string]string{"user_id": who.userID.String(), "role": role})
	if rec.Code != http.StatusCreated {
		t.Fatalf("add %s = %d %s", role, rec.Code, rec.Body.String())
	}
}

type route struct {
	method, suffix string
	body           any
}

// businessRoutes lists every route under /businesses/{id}; target is the member id used in member paths.
func businessRoutes(target string) []route {
	return []route{
		{"GET", "", nil},
		{"PATCH", "", map[string]string{"name": "x"}},
		{"DELETE", "", nil},
		{"GET", "/members", nil},
		{"POST", "/members", map[string]string{"user_id": uuid.NewString(), "role": "viewer"}},
		{"PATCH", "/members/" + target, map[string]string{"role": "viewer"}},
		{"DELETE", "/members/" + target, nil},
	}
}

func TestRequiresAuthentication(t *testing.T) {
	hn := setup(t)
	owner := hn.newClient()
	id := createBusiness(t, owner)
	anon := hn.newClient()
	anon.token = ""
	paths := []string{"/api/v1/me", apiBase}
	for _, rt := range businessRoutes(owner.userID.String()) {
		paths = append(paths, apiBase+"/"+id+rt.suffix)
	}
	for _, path := range paths {
		if rec := anon.do("GET", path, nil); rec.Code != http.StatusUnauthorized {
			t.Errorf("%s = %d", path, rec.Code)
		}
	}
	tampered := hn.newClient()
	tampered.token = owner.token[:len(owner.token)-2] + "xx"
	if rec := tampered.do("GET", apiBase+"/"+id, nil); rec.Code != http.StatusUnauthorized {
		t.Errorf("tampered token = %d", rec.Code)
	}
}

func TestStrangerGets404EverywhereAndLearnsNothing(t *testing.T) {
	hn := setup(t)
	owner, stranger := hn.newClient(), hn.newClient()
	id := createBusiness(t, owner)
	missing := uuid.NewString()
	auditBefore := hn.count(`SELECT count(*) FROM audit_events`)

	for _, rt := range businessRoutes(owner.userID.String()) {
		real := stranger.do(rt.method, apiBase+"/"+id+rt.suffix, rt.body)
		fake := stranger.do(rt.method, apiBase+"/"+missing+rt.suffix, rt.body)
		bad := stranger.do(rt.method, apiBase+"/not-a-uuid"+rt.suffix, rt.body)
		for name, rec := range map[string]*httptest.ResponseRecorder{"real": real, "fake": fake, "bad": bad} {
			if rec.Code != http.StatusNotFound {
				t.Errorf("%s %s (%s id) = %d, want 404", rt.method, rt.suffix, name, rec.Code)
			}
		}
		if !strings.Contains(real.Body.String(), `"not_found"`) {
			t.Errorf("stranger response is not the not_found envelope: %s", real.Body.String())
		}
		if strings.Contains(real.Body.String(), "Ade Pharmacy") || strings.Contains(real.Body.String(), owner.userID.String()) {
			t.Errorf("stranger response leaked data: %s", real.Body.String())
		}
	}

	// Probing changed nothing: the business and its sole owner are intact, and no audit row was written.
	if rec := owner.do("GET", apiBase+"/"+id, nil); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Ade Pharmacy") {
		t.Errorf("owner view after probing = %d %s", rec.Code, rec.Body.String())
	}
	if n := hn.count(`SELECT count(*) FROM memberships WHERE business_id = $1`, id); n != 1 {
		t.Errorf("memberships after probing = %d, want 1", n)
	}
	if got := hn.count(`SELECT count(*) FROM audit_events`); got != auditBefore {
		t.Errorf("stranger probing wrote %d audit rows", got-auditBefore)
	}
	if list := stranger.do("GET", apiBase, nil); strings.Contains(list.Body.String(), id) {
		t.Errorf("stranger list contains the business")
	}
}

func TestViewerCannotWriteAndDenialIsAudited(t *testing.T) {
	hn := setup(t)
	owner, viewer := hn.newClient(), hn.newClient()
	id := createBusiness(t, owner)
	addMember(t, owner, id, viewer, "viewer")
	if rec := viewer.do("GET", apiBase+"/"+id, nil); rec.Code != http.StatusOK {
		t.Fatalf("viewer read = %d", rec.Code)
	}
	denied := func() int {
		return hn.count(`SELECT count(*) FROM audit_events WHERE result = 'denied' AND business_id = $1 AND user_id = $2`, id, viewer.userID)
	}
	before := denied()
	writes := []route{
		{"PATCH", "", map[string]string{"name": "Hacked"}},
		{"DELETE", "", nil},
		{"POST", "/members", map[string]string{"user_id": uuid.NewString(), "role": "viewer"}},
		{"PATCH", "/members/" + owner.userID.String(), map[string]string{"role": "viewer"}},
		{"DELETE", "/members/" + owner.userID.String(), nil},
	}
	for _, rt := range writes {
		if rec := viewer.do(rt.method, apiBase+"/"+id+rt.suffix, rt.body); rec.Code != http.StatusForbidden {
			t.Errorf("viewer %s %s = %d, want 403", rt.method, rt.suffix, rec.Code)
		}
	}
	if got := denied(); got != before+len(writes) {
		t.Fatalf("denied audit rows = %d, want %d", got, before+len(writes))
	}
	if rec := owner.do("GET", apiBase+"/"+id, nil); !strings.Contains(rec.Body.String(), "Ade Pharmacy") {
		t.Errorf("business changed by viewer: %s", rec.Body.String())
	}
}

func TestAdminCannotTouchOwnersOrPromoteSelf(t *testing.T) {
	hn := setup(t)
	owner, admin := hn.newClient(), hn.newClient()
	id := createBusiness(t, owner)
	addMember(t, owner, id, admin, "admin")

	base := apiBase + "/" + id + "/members/"
	if rec := admin.do("PATCH", base+owner.userID.String(), map[string]string{"role": "viewer"}); rec.Code != http.StatusForbidden {
		t.Errorf("admin demoting owner = %d", rec.Code)
	}
	if rec := admin.do("DELETE", base+owner.userID.String(), nil); rec.Code != http.StatusForbidden {
		t.Errorf("admin removing owner = %d", rec.Code)
	}
	if rec := admin.do("PATCH", base+admin.userID.String(), map[string]string{"role": "owner"}); rec.Code != http.StatusForbidden {
		t.Errorf("admin promoting self = %d", rec.Code)
	}
	if rec := admin.do("POST", apiBase+"/"+id+"/members", map[string]string{"user_id": uuid.NewString(), "role": "owner"}); rec.Code != http.StatusForbidden {
		t.Errorf("admin adding owner = %d", rec.Code)
	}
	if rec := owner.do("DELETE", base+owner.userID.String(), nil); rec.Code != http.StatusConflict {
		t.Errorf("last owner leaving = %d, want 409", rec.Code)
	}
	if n := hn.count(`SELECT count(*) FROM memberships WHERE business_id = $1 AND role = 'owner'`, id); n != 1 {
		t.Errorf("owners = %d, want 1", n)
	}
}

func TestDuplicateMembershipIs409(t *testing.T) {
	hn := setup(t)
	owner, member := hn.newClient(), hn.newClient()
	id := createBusiness(t, owner)
	addMember(t, owner, id, member, "viewer")
	rec := owner.do("POST", apiBase+"/"+id+"/members", map[string]string{"user_id": member.userID.String(), "role": "admin"})
	if rec.Code != http.StatusConflict {
		t.Fatalf("duplicate member = %d %s", rec.Code, rec.Body.String())
	}
	if n := hn.count(`SELECT count(*) FROM memberships WHERE business_id = $1 AND user_id = $2 AND role = 'viewer'`, id, member.userID); n != 1 {
		t.Errorf("original membership changed, rows = %d", n)
	}
}

func TestConcurrentLastOwnerRemovalOverHTTPLeavesAnOwner(t *testing.T) {
	hn := setup(t)
	for i := 0; i < 10; i++ {
		a, b := hn.newClient(), hn.newClient()
		id := createBusiness(t, a)
		addMember(t, a, id, b, "owner")

		var wg sync.WaitGroup
		codes := make([]int, 2)
		start := make(chan struct{})
		remove := func(slot int, caller, target *client) {
			defer wg.Done()
			<-start
			codes[slot] = caller.do("DELETE", apiBase+"/"+id+"/members/"+target.userID.String(), nil).Code
		}
		wg.Add(2)
		go remove(0, a, b)
		go remove(1, b, a)
		close(start)
		wg.Wait()

		if n := hn.count(`SELECT count(*) FROM memberships WHERE business_id = $1 AND role = 'owner'`, id); n < 1 {
			t.Fatalf("iteration %d: no owner left, codes %v", i, codes)
		}
		for _, code := range codes {
			if code >= 500 {
				t.Fatalf("iteration %d: 5xx under race, codes %v", i, codes)
			}
		}
	}
}

func TestSoftDeletedBusinessIs404OnEveryRoute(t *testing.T) {
	hn := setup(t)
	owner, admin := hn.newClient(), hn.newClient()
	id := createBusiness(t, owner)
	addMember(t, owner, id, admin, "admin")
	if rec := owner.do("DELETE", apiBase+"/"+id, nil); rec.Code != http.StatusNoContent {
		t.Fatalf("delete = %d", rec.Code)
	}
	for _, who := range []*client{owner, admin} {
		for _, rt := range businessRoutes(owner.userID.String()) {
			if rec := who.do(rt.method, apiBase+"/"+id+rt.suffix, rt.body); rec.Code != http.StatusNotFound {
				t.Errorf("deleted business %s %s = %d, want 404", rt.method, rt.suffix, rec.Code)
			}
		}
		if list := who.do("GET", apiBase, nil); strings.Contains(list.Body.String(), id) {
			t.Errorf("deleted business still listed")
		}
	}
}

func TestMalformedAndOversizedBodiesAreRejected(t *testing.T) {
	hn := setup(t)
	owner, member := hn.newClient(), hn.newClient()
	id := createBusiness(t, owner)
	addMember(t, owner, id, member, "viewer")

	targets := []struct{ method, path string }{
		{"POST", apiBase},
		{"PATCH", apiBase + "/" + id},
		{"POST", apiBase + "/" + id + "/members"},
		{"PATCH", apiBase + "/" + id + "/members/" + member.userID.String()},
	}
	bodies := map[string]string{
		"not json":      `{"name":`,
		"trailing data": `{"name":"Shop"}{"name":"Two"}`,
		"null":          `null`,
		"array":         `[]`,
		"wrong type":    `{"name":123,"role":5,"user_id":7}`,
		"unknown field": `{"name":"Shop","role":"viewer","user_id":"` + uuid.NewString() + `","extra":1}`,
		"empty body":    ``,
	}
	huge := `{"name":"` + strings.Repeat("a", 2<<20) + `"}`
	for _, target := range targets {
		for name, body := range bodies {
			rec := owner.raw(target.method, target.path, strings.NewReader(body))
			if rec.Code != http.StatusBadRequest && rec.Code != http.StatusUnprocessableEntity {
				t.Errorf("%s %s with %s = %d, want 400 or 422", target.method, target.path, name, rec.Code)
			}
		}
		if rec := owner.raw(target.method, target.path, strings.NewReader(huge)); rec.Code != http.StatusRequestEntityTooLarge {
			t.Errorf("%s %s oversized = %d, want 413", target.method, target.path, rec.Code)
		}
	}
	if rec := owner.do("GET", apiBase+"/"+id, nil); !strings.Contains(rec.Body.String(), "Ade Pharmacy") {
		t.Errorf("rejected bodies changed the business: %s", rec.Body.String())
	}
	if n := hn.count(`SELECT count(*) FROM businesses`); n != 1 {
		t.Errorf("rejected creates left %d businesses, want 1", n)
	}
}

func TestInvalidNamesAreRejected(t *testing.T) {
	hn := setup(t)
	owner := hn.newClient()
	for name, body := range map[string]any{
		"empty name": map[string]string{"name": "   "},
		"too long":   map[string]string{"name": strings.Repeat("a", 121)},
	} {
		rec := owner.do("POST", apiBase, body)
		if rec.Code != http.StatusUnprocessableEntity && rec.Code != http.StatusBadRequest {
			t.Errorf("%s = %d", name, rec.Code)
		}
	}
	if n := hn.count(`SELECT count(*) FROM businesses`); n != 0 {
		t.Errorf("rejected creates left %d businesses", n)
	}
}

func TestErrorsNeverLeakInternals(t *testing.T) {
	hn := setup(t)
	owner := hn.newClient()
	id := createBusiness(t, owner)
	cases := []*httptest.ResponseRecorder{
		owner.do("POST", apiBase, map[string]string{"name": "Shop", "bogus": "x"}),
		owner.raw("POST", apiBase, strings.NewReader(`{`)),
		owner.do("GET", apiBase+"/not-a-uuid", nil),
		owner.do("DELETE", apiBase+"/"+id+"/members/"+owner.userID.String(), nil),
	}
	for _, rec := range cases {
		body := strings.ToLower(rec.Body.String())
		for _, banned := range []string{"pgx", "sql", "goroutine", ".go:", "panic", "unmarshal", "json:"} {
			if strings.Contains(body, banned) {
				t.Errorf("response contains %q: %s", banned, rec.Body.String())
			}
		}
	}
}
