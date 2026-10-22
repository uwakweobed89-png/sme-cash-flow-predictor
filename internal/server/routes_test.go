package server

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/business"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/connections"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/db"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/jobs"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/ledger"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/provider"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/provider/fake"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/testdb"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/testutil"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/webhook"
)

type route struct{ method, pattern string }

func walkRoutes(t *testing.T, h http.Handler) []route {
	t.Helper()
	var out []route
	err := chi.Walk(h.(chi.Routes), func(method, pattern string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		out = append(out, route{method, strings.ReplaceAll(strings.ReplaceAll(pattern, "/*", ""), "//", "/")})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func fill(pattern string) string {
	p := strings.ReplaceAll(pattern, "{business_id}", uuid.NewString())
	return strings.ReplaceAll(p, "{user_id}", uuid.NewString())
}

func stripRequestID(body string) string {
	if i := strings.Index(body, `"request_id"`); i >= 0 {
		return body[:i]
	}
	return body
}

// buildAPI returns the real router; extra, if set, runs against it before walking.
func buildAPI(t *testing.T, mutate func(*chi.Mux)) (http.Handler, *testutil.Issuer) {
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
	h := New(Deps{
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), DB: pool,
		Verifier: issuer.Verifier(), Businesses: business.NewService(pool), Ledger: ledger.NewService(pool), Auditor: pool,
		Connections: connections.NewService(pool, jobs.NewQueue(pool), provider.NewRegistry(fake.New([]byte("test-secret-not-real"), nil))),
		Webhooks: &webhook.Deps{
			Registry: provider.NewRegistry(fake.New([]byte("test-secret-not-real"), nil)),
			Queue:    jobs.NewQueue(pool), Pool: pool,
		},
	})
	if mutate != nil {
		mutate(h.(*chi.Mux))
	}
	return h, issuer
}

func serve(h http.Handler, req *http.Request) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func do(h http.Handler, method, path, token string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader("{}"))
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func checkRouteGating(t *testing.T, h http.Handler, issuer *testutil.Issuer) (gated int) {
	t.Helper()
	stranger := issuer.Token(uuid.New())
	for _, rt := range walkRoutes(t, h) {
		if !strings.HasPrefix(rt.pattern, "/api/v1") {
			continue
		}
		label := rt.method + " " + rt.pattern
		if rec := do(h, rt.method, fill(rt.pattern), ""); rec.Code != http.StatusUnauthorized {
			t.Errorf("%s anonymous = %d, want 401", label, rec.Code)
		}
		if !strings.Contains(rt.pattern, "{business_id}") {
			continue
		}
		gated++
		a := do(h, rt.method, fill(rt.pattern), stranger)
		b := do(h, rt.method, fill(rt.pattern), stranger)
		if a.Code != http.StatusNotFound || b.Code != http.StatusNotFound || stripRequestID(a.Body.String()) != stripRequestID(b.Body.String()) {
			t.Errorf("%s stranger = %d %s, want the uniform 404", label, a.Code, a.Body)
		}
		if !strings.Contains(a.Body.String(), `"code":"not_found"`) {
			t.Errorf("%s stranger body %s", label, a.Body)
		}
	}
	return gated
}

func TestEveryBusinessRouteIsAuthenticatedAndAuthorized(t *testing.T) {
	h, issuer := buildAPI(t, nil)
	if got := checkRouteGating(t, h, issuer); got != 15 {
		t.Fatalf("walked %d business_id routes, want 15", got)
	}
}

func TestRouteGatingTestCatchesAnUngatedRoute(t *testing.T) {
	// Mutation proof: an ungated business route must make the enumeration fail.
	h, issuer := buildAPI(t, func(m *chi.Mux) {
		m.Get("/api/v1/leak/{business_id}", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	})
	probe := &testing.T{}
	failed := make(chan bool)
	go func() {
		defer func() { recover(); close(failed) }()
		checkRouteGating(probe, h, issuer)
	}()
	<-failed
	if !probe.Failed() {
		t.Fatal("ungated route was not detected")
	}
}
