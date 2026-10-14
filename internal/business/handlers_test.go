package business_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/authn"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/business"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/httpx"
)

// newAPI mounts the business routes behind a stand-in authn step that trusts the X-Test-User header.
func newAPI(t *testing.T) (http.Handler, *pgxpool.Pool) {
	t.Helper()
	svc, pool := newServiceWithPool(t)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	r := chi.NewRouter()
	r.Use(httpx.RequestID)
	r.Route("/businesses", func(r chi.Router) {
		r.Use(func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				id, err := uuid.Parse(req.Header.Get("X-Test-User"))
				if err != nil {
					httpx.WriteError(w, req, http.StatusUnauthorized, "unauthorized", "Sign in to continue.")
					return
				}
				next.ServeHTTP(w, req.WithContext(authn.WithUserID(req.Context(), id)))
			})
		})
		business.Routes(svc, svc, pool, logger)(r)
	})
	return r, pool
}

func call(h http.Handler, user uuid.UUID, method, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("X-Test-User", user.String())
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func dataID(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	var out struct {
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	return out.Data.ID
}

func errCode(rec *httptest.ResponseRecorder) string {
	var out struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return out.Error.Code
}

func expect(t *testing.T, label string, rec *httptest.ResponseRecorder, want int) {
	t.Helper()
	if rec.Code != want {
		t.Fatalf("%s: got %d want %d body=%s", label, rec.Code, want, rec.Body)
	}
}

func TestHandlersEndToEndAuthorization(t *testing.T) {
	api, pool := newAPI(t)
	owner, admin, viewer, stranger := uuid.New(), uuid.New(), uuid.New(), uuid.New()

	rec := call(api, owner, "POST", "/businesses/", `{"name":"Acme"}`)
	expect(t, "create", rec, 201)
	biz := dataID(t, rec)
	base := "/businesses/" + biz

	expect(t, "add admin", call(api, owner, "POST", base+"/members", `{"user_id":"`+admin.String()+`","role":"admin"}`), 201)
	expect(t, "add viewer", call(api, owner, "POST", base+"/members", `{"user_id":"`+viewer.String()+`","role":"viewer"}`), 201)
	expect(t, "dup member", call(api, owner, "POST", base+"/members", `{"user_id":"`+viewer.String()+`","role":"viewer"}`), 409)
	expect(t, "bad role", call(api, owner, "POST", base+"/members", `{"user_id":"`+uuid.NewString()+`","role":"god"}`), 400)
	expect(t, "unknown field", call(api, owner, "POST", base+"/members", `{"user_id":"`+uuid.NewString()+`","role":"viewer","x":1}`), 400)
	expect(t, "admin adds owner", call(api, admin, "POST", base+"/members", `{"user_id":"`+uuid.NewString()+`","role":"owner"}`), 403)

	// Viewer: reads fine, writes forbidden, and the denied write is audited.
	expect(t, "viewer get", call(api, viewer, "GET", base+"/", ""), 200)
	expect(t, "viewer members", call(api, viewer, "GET", base+"/members", ""), 200)
	expect(t, "viewer patch", call(api, viewer, "PATCH", base+"/", `{"name":"Hack"}`), 403)
	expect(t, "viewer delete", call(api, viewer, "DELETE", base+"/", ""), 403)
	expect(t, "viewer invite", call(api, viewer, "POST", base+"/members", `{"user_id":"`+uuid.NewString()+`","role":"viewer"}`), 403)
	var denied int
	if err := pool.QueryRow(context.Background(),
		`SELECT count(*) FROM audit_events WHERE business_id=$1 AND user_id=$2 AND result='denied' AND action='edit_business_settings'`,
		biz, viewer).Scan(&denied); err != nil || denied != 1 {
		t.Fatalf("denied audit rows = %d err=%v", denied, err)
	}

	// Stranger and nonexistent business are indistinguishable.
	a := call(api, stranger, "GET", base+"/", "")
	b := call(api, stranger, "GET", "/businesses/"+uuid.NewString()+"/", "")
	c := call(api, stranger, "GET", "/businesses/not-a-uuid/", "")
	for _, rec := range []*httptest.ResponseRecorder{a, b, c} {
		expect(t, "stranger", rec, 404)
		if errCode(rec) != "not_found" {
			t.Fatalf("code %s", errCode(rec))
		}
	}
	expect(t, "stranger members", call(api, stranger, "GET", base+"/members", ""), 404)
	expect(t, "stranger patch", call(api, stranger, "PATCH", base+"/", `{"name":"x"}`), 404)
	expect(t, "stranger delete", call(api, stranger, "DELETE", base+"/", ""), 404)

	// Role rules.
	expect(t, "self role", call(api, owner, "PATCH", base+"/members/"+owner.String(), `{"role":"viewer"}`), 403)
	expect(t, "last owner remove", call(api, owner, "DELETE", base+"/members/"+owner.String(), ""), 409)
	expect(t, "admin demotes owner", call(api, admin, "PATCH", base+"/members/"+owner.String(), `{"role":"viewer"}`), 403)
	expect(t, "bad target id", call(api, owner, "PATCH", base+"/members/zzz", `{"role":"viewer"}`), 404)
	expect(t, "bad role change", call(api, owner, "PATCH", base+"/members/"+viewer.String(), `{"role":"god"}`), 400)
	expect(t, "unknown target", call(api, owner, "PATCH", base+"/members/"+uuid.NewString(), `{"role":"viewer"}`), 404)
	expect(t, "change role", call(api, owner, "PATCH", base+"/members/"+viewer.String(), `{"role":"accountant"}`), 200)
	expect(t, "remove viewer", call(api, owner, "DELETE", base+"/members/"+viewer.String(), ""), 204)
	expect(t, "removed user is stranger", call(api, viewer, "GET", base+"/", ""), 404)

	expect(t, "empty name", call(api, owner, "PATCH", base+"/", `{"name":"  "}`), 422)
	expect(t, "patch", call(api, owner, "PATCH", base+"/", `{"name":"Acme 2"}`), 200)
	expect(t, "list", call(api, owner, "GET", "/businesses/", ""), 200)
	expect(t, "admin delete", call(api, admin, "DELETE", base+"/", ""), 403)
	expect(t, "delete", call(api, owner, "DELETE", base+"/", ""), 204)
	expect(t, "gone", call(api, owner, "GET", base+"/", ""), 404)
}

func TestFailMapsEveryServiceSentinelWithoutLeaks(t *testing.T) {
	api, pool := newAPI(t)
	owner := uuid.New()
	rec := call(api, owner, "POST", "/businesses/", `{"name":"Acme"}`)
	expect(t, "create", rec, 201)
	// Break the database to force an unexpected error; the body must carry no detail.
	if _, err := pool.Exec(context.Background(), `ALTER TABLE memberships RENAME TO memberships_x`); err != nil {
		t.Fatal(err)
	}
	out := call(api, owner, "GET", "/businesses/", "")
	expect(t, "internal", out, 500)
	if strings.Contains(out.Body.String(), "memberships") || errCode(out) != "internal_error" {
		t.Fatalf("leak: %s", out.Body)
	}
}

func auditCount(t *testing.T, pool *pgxpool.Pool, where string, args ...any) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM audit_events WHERE `+where, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestServiceDenialsWriteExactlyOneDeniedRow(t *testing.T) {
	api, pool := newAPI(t)
	owner, admin, viewer, stranger := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	rec := call(api, owner, "POST", "/businesses/", `{"name":"Acme"}`)
	expect(t, "create", rec, 201)
	biz := dataID(t, rec)
	base := "/businesses/" + biz
	expect(t, "add admin", call(api, owner, "POST", base+"/members", `{"user_id":"`+admin.String()+`","role":"admin"}`), 201)
	expect(t, "add viewer", call(api, owner, "POST", base+"/members", `{"user_id":"`+viewer.String()+`","role":"viewer"}`), 201)

	denied := func(user uuid.UUID, action string) int {
		return auditCount(t, pool, `business_id=$1 AND user_id=$2 AND action=$3 AND result='denied'`, biz, user, action)
	}

	expect(t, "admin adds owner", call(api, admin, "POST", base+"/members", `{"user_id":"`+uuid.NewString()+`","role":"owner"}`), 403)
	if n := denied(admin, "invite_member"); n != 1 {
		t.Fatalf("admin add owner denied rows = %d", n)
	}
	expect(t, "admin promotes to owner", call(api, admin, "PATCH", base+"/members/"+viewer.String(), `{"role":"owner"}`), 403)
	if n := denied(admin, "change_member_role"); n != 1 {
		t.Fatalf("admin promote denied rows = %d", n)
	}
	expect(t, "self role", call(api, owner, "PATCH", base+"/members/"+owner.String(), `{"role":"viewer"}`), 403)
	if n := denied(owner, "change_member_role"); n != 1 {
		t.Fatalf("self role denied rows = %d", n)
	}
	expect(t, "last owner", call(api, owner, "DELETE", base+"/members/"+owner.String(), ""), 409)
	if n := denied(owner, "remove_member"); n != 1 {
		t.Fatalf("last owner denied rows = %d", n)
	}

	// 404, 409 (already member) and 400 outcomes write no denied row.
	before := auditCount(t, pool, `result='denied'`)
	expect(t, "dup", call(api, owner, "POST", base+"/members", `{"user_id":"`+viewer.String()+`","role":"viewer"}`), 409)
	expect(t, "bad role", call(api, owner, "POST", base+"/members", `{"user_id":"`+uuid.NewString()+`","role":"god"}`), 400)
	expect(t, "unknown target", call(api, owner, "DELETE", base+"/members/"+uuid.NewString(), ""), 404)
	expect(t, "stranger patch", call(api, stranger, "PATCH", base+"/", `{"name":"x"}`), 404)
	expect(t, "stranger add", call(api, stranger, "POST", base+"/members", `{"user_id":"`+uuid.NewString()+`","role":"viewer"}`), 404)
	expect(t, "stranger delete", call(api, stranger, "DELETE", base+"/", ""), 404)
	if after := auditCount(t, pool, `result='denied'`); after != before {
		t.Fatalf("denied rows grew from %d to %d on 404/409/400", before, after)
	}
	if n := auditCount(t, pool, `user_id=$1`, stranger); n != 0 {
		t.Fatalf("stranger caused %d audit rows", n)
	}
}

type failingAuditor struct{}

func (failingAuditor) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	return pgconn.CommandTag{}, errors.New("audit down")
}

func TestFailedServiceDenialAuditStill403(t *testing.T) {
	svc, pool := newServiceWithPool(t)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	r := chi.NewRouter()
	r.Use(httpx.RequestID)
	r.Route("/businesses", func(r chi.Router) {
		r.Use(func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				id, _ := uuid.Parse(req.Header.Get("X-Test-User"))
				next.ServeHTTP(w, req.WithContext(authn.WithUserID(req.Context(), id)))
			})
		})
		business.Routes(svc, svc, failingAuditor{}, logger)(r)
	})
	owner, admin := uuid.New(), uuid.New()
	rec := call(r, owner, "POST", "/businesses/", `{"name":"Acme"}`)
	expect(t, "create", rec, 201)
	base := "/businesses/" + dataID(t, rec)
	expect(t, "add admin", call(r, owner, "POST", base+"/members", `{"user_id":"`+admin.String()+`","role":"admin"}`), 201)
	expect(t, "admin adds owner", call(r, admin, "POST", base+"/members", `{"user_id":"`+uuid.NewString()+`","role":"owner"}`), 403)
	if n := auditCount(t, pool, `result='denied'`); n != 0 {
		t.Fatalf("denied rows = %d", n)
	}
}

func TestBusinessCapIsA422OverHTTP(t *testing.T) {
	h, _ := newAPI(t)
	user := uuid.New()
	for i := 0; i < business.MaxBusinessesPerUser; i++ {
		if rec := call(h, user, "POST", "/businesses", `{"name":"Shop"}`); rec.Code != http.StatusCreated {
			t.Fatalf("business %d = %d %s", i, rec.Code, rec.Body.String())
		}
	}
	rec := call(h, user, "POST", "/businesses", `{"name":"One too many"}`)
	if rec.Code != http.StatusUnprocessableEntity || errCode(rec) != "unprocessable" {
		t.Fatalf("want 422 unprocessable, got %d %s", rec.Code, rec.Body.String())
	}
}
