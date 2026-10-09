package business_test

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
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/authn"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/business"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/httpx"
)

// disconnectingAuditor cancels the request context just before the denied write, like a
// client that hangs up, then writes to the real table with whatever context it was given.
type disconnectingAuditor struct {
	pool   *pgxpool.Pool
	cancel context.CancelFunc
}

func (d *disconnectingAuditor) Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	d.cancel()
	return d.pool.Exec(ctx, sql, args...)
}

func TestHandlerDeniedAuditSurvivesClientDisconnect(t *testing.T) {
	svc, pool := newServiceWithPool(t)
	owner, admin := uuid.New(), uuid.New()
	aud := &disconnectingAuditor{pool: pool}
	r := chi.NewRouter()
	r.Use(httpx.RequestID)
	r.Route("/businesses", func(r chi.Router) {
		r.Use(func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				id, _ := uuid.Parse(req.Header.Get("X-Test-User"))
				ctx, c := context.WithCancel(req.Context())
				aud.cancel = c
				next.ServeHTTP(w, req.WithContext(authn.WithUserID(ctx, id)))
			})
		})
		business.Routes(svc, svc, aud, slog.New(slog.NewTextHandler(io.Discard, nil)))(r)
	})
	rec := call(r, owner, "POST", "/businesses/", `{"name":"Acme"}`)
	expect(t, "create", rec, 201)
	base := "/businesses/" + dataID(t, rec)
	expect(t, "add admin", call(r, owner, "POST", base+"/members", `{"user_id":"`+admin.String()+`","role":"admin"}`), 201)
	expect(t, "admin adds owner", call(r, admin, "POST", base+"/members", `{"user_id":"`+uuid.NewString()+`","role":"owner"}`), 403)
	if n := auditCount(t, pool, `result='denied'`); n != 1 {
		t.Fatalf("denied rows = %d, want exactly 1", n)
	}
}

func TestRoutesPanicsWithoutAuditor(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("Routes must fail at wiring time when the auditor is nil")
		}
	}()
	business.Routes(business.NewService(nil), nil, nil, nil)
}

func TestControlCharactersInNameAreValidationErrors(t *testing.T) {
	api, _ := newAPI(t)
	owner := uuid.New()
	for _, body := range []string{`{"name":"a\u0000b"}`, `{"name":"tab\there"}`, `{"name":"bell\u0007"}`, `{"name":"new\nline"}`} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest("POST", "/businesses/", strings.NewReader(body))
		req.Header.Set("X-Test-User", owner.String())
		api.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnprocessableEntity {
			t.Errorf("%s: got %d want 422 body=%s", body, rec.Code, rec.Body)
		}
	}
	expect(t, "plain name still fine", call(api, owner, "POST", "/businesses/", `{"name":"Café Ünï"}`), 201)
}
