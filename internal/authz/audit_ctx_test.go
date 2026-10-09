package authz_test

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

	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/authn"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/authz"
)

// cancelingLookup simulates a client disconnect right after the role is resolved.
type cancelingLookup struct{ cancel context.CancelFunc }

func (c cancelingLookup) RoleFor(context.Context, uuid.UUID, uuid.UUID) (authz.Role, error) {
	c.cancel()
	return authz.RoleViewer, nil
}

type ctxCheckingAuditor struct {
	written    int
	ctxWasDead bool
}

func (a *ctxCheckingAuditor) Exec(ctx context.Context, _ string, _ ...any) (pgconn.CommandTag, error) {
	if ctx.Err() != nil {
		a.ctxWasDead = true
		return pgconn.CommandTag{}, ctx.Err()
	}
	if _, hasDeadline := ctx.Deadline(); !hasDeadline {
		a.ctxWasDead = true // an unbounded write could hang a request goroutine
		return pgconn.CommandTag{}, context.DeadlineExceeded
	}
	a.written++
	return pgconn.CommandTag{}, nil
}

func TestDeniedAuditSurvivesClientDisconnect(t *testing.T) {
	aud := &ctxCheckingAuditor{}
	reqCtx, cancel := context.WithCancel(context.Background())
	defer cancel()
	r := chi.NewRouter()
	r.Route("/b/{business_id}", func(r chi.Router) {
		mw := authz.Require(cancelingLookup{cancel}, aud, slog.New(slog.NewTextHandler(io.Discard, nil)), authz.EditBusinessSettings)
		r.With(mw).Patch("/", func(http.ResponseWriter, *http.Request) {})
	})
	req := httptest.NewRequest("PATCH", "/b/"+uuid.NewString()+"/", strings.NewReader("")).WithContext(reqCtx)
	req = req.WithContext(authn.WithUserID(req.Context(), uuid.New()))
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d", rec.Code)
	}
	if aud.ctxWasDead || aud.written != 1 {
		t.Fatalf("denied row must be written once with a live, bounded context: dead=%v written=%d", aud.ctxWasDead, aud.written)
	}
}

func TestRequirePanicsWithoutAuditor(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("Require must fail at wiring time when the auditor is nil")
		}
	}()
	authz.Require(fakeLookup{}, nil, nil, authz.EditBusinessSettings)
}
