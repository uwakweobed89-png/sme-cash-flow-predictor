package authz_test

import (
	"context"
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

	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/authn"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/authz"
)

type fakeLookup struct {
	role authz.Role
	err  error
}

func (f fakeLookup) RoleFor(context.Context, uuid.UUID, uuid.UUID) (authz.Role, error) {
	return f.role, f.err
}

type fakeAuditor struct {
	calls int
	err   error
}

func (f *fakeAuditor) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	f.calls++
	return pgconn.CommandTag{}, f.err
}

func serve(lookup authz.RoleLookup, aud *fakeAuditor, method, id string, withUser bool) (*httptest.ResponseRecorder, *bool) {
	reached := false
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	r := chi.NewRouter()
	r.Route("/b/{business_id}", func(r chi.Router) {
		r.With(authz.Require(lookup, aud, logger, authz.EditBusinessSettings)).MethodFunc(method, "/", func(w http.ResponseWriter, req *http.Request) {
			reached = true
			w.WriteHeader(http.StatusNoContent)
		})
	})
	req := httptest.NewRequest(method, "/b/"+id+"/", strings.NewReader(""))
	if withUser {
		req = req.WithContext(authn.WithUserID(req.Context(), uuid.New()))
	}
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	return rec, &reached
}

func TestRequireDecisions(t *testing.T) {
	biz := uuid.NewString()
	boom := errors.New("db exploded: secret detail")
	cases := []struct {
		name     string
		lookup   fakeLookup
		method   string
		id       string
		user     bool
		want     int
		reached  bool
		audits   int
		noDetail string
	}{
		{"no user", fakeLookup{role: authz.RoleOwner}, "PATCH", biz, false, 401, false, 0, ""},
		{"malformed id", fakeLookup{role: authz.RoleOwner}, "PATCH", "not-a-uuid", true, 404, false, 0, ""},
		{"stranger", fakeLookup{err: authz.ErrNoMembership}, "PATCH", biz, true, 404, false, 0, ""},
		{"lookup failure", fakeLookup{err: boom}, "PATCH", biz, true, 500, false, 0, "secret"},
		{"viewer denied write", fakeLookup{role: authz.RoleViewer}, "PATCH", biz, true, 403, false, 1, ""},
		{"admin allowed", fakeLookup{role: authz.RoleAdmin}, "PATCH", biz, true, 204, true, 0, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			aud := &fakeAuditor{}
			rec, reached := serve(c.lookup, aud, c.method, c.id, c.user)
			if rec.Code != c.want || *reached != c.reached || aud.calls != c.audits {
				t.Fatalf("code=%d reached=%v audits=%d", rec.Code, *reached, aud.calls)
			}
			if c.noDetail != "" && strings.Contains(rec.Body.String(), c.noDetail) {
				t.Fatalf("leaked detail: %s", rec.Body.String())
			}
		})
	}
}

func TestStrangerAndMissingBusinessAreIdentical(t *testing.T) {
	a, _ := serve(fakeLookup{err: authz.ErrNoMembership}, &fakeAuditor{}, "PATCH", uuid.NewString(), true)
	b, _ := serve(fakeLookup{err: authz.ErrNoMembership}, &fakeAuditor{}, "PATCH", "zzz", true)
	norm := func(s string) string { i := strings.Index(s, `"request_id"`); return s[:i] }
	if a.Code != b.Code || norm(a.Body.String()) != norm(b.Body.String()) {
		t.Fatalf("differ: %s vs %s", a.Body, b.Body)
	}
}

func TestFailedDeniedAuditStill403(t *testing.T) {
	aud := &fakeAuditor{err: errors.New("audit down")}
	rec, _ := serve(fakeLookup{role: authz.RoleViewer}, aud, "PATCH", uuid.NewString(), true)
	if rec.Code != 403 || aud.calls != 1 {
		t.Fatalf("code=%d audits=%d", rec.Code, aud.calls)
	}
}
