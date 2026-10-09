package server

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/business"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/testutil"
)

func TestAPIRequiresBearerToken(t *testing.T) {
	issuer := testutil.NewIssuer(t)
	h := New(Deps{
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), DB: fakePinger{},
		Verifier: issuer.Verifier(), Businesses: business.NewService(nil), Auditor: nopAuditor{},
	})
	for _, path := range []string{"/api/v1/me", "/api/v1/businesses/", "/api/v1/businesses/" + uuid.NewString() + "/members"} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("%s without token = %d", path, rec.Code)
		}
	}
	id := uuid.New()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/me", nil)
	req.Header.Set("Authorization", "Bearer "+issuer.Token(id))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), id.String()) {
		t.Fatalf("me = %d %s", rec.Code, rec.Body)
	}
}

func TestAPIAbsentWithoutDeps(t *testing.T) {
	rec := httptest.NewRecorder()
	newTestServer(fakePinger{}).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/me", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("got %d", rec.Code)
	}
}
