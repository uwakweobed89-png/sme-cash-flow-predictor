// internal/alerts/handlers_test.go
package alerts_test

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

	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/alerts"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/authn"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/authz"
)

type fixedRole struct{ role authz.Role }

func (f fixedRole) RoleFor(context.Context, uuid.UUID, uuid.UUID) (authz.Role, error) {
	return f.role, nil
}

type recordingAudit struct{ calls [][]any }

func (r *recordingAudit) Exec(_ context.Context, _ string, args ...any) (pgconn.CommandTag, error) {
	r.calls = append(r.calls, args)
	return pgconn.CommandTag{}, nil
}

// The service is nil on purpose: a request that gets past the authz middleware reaches the handler and
// panics on it. So a 403 here proves the middleware refuses the viewer, independent of the service check.
func TestMiddlewareRefusesAViewerAckBeforeTheServiceIsReached(t *testing.T) {
	user, biz := uuid.New(), uuid.New()
	auditor := &recordingAudit{}
	router := chi.NewRouter()
	router.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(w, r.WithContext(authn.WithUserID(r.Context(), user)))
		})
	})
	router.Route("/businesses/{business_id}", alerts.Routes(nil, fixedRole{authz.RoleViewer}, auditor,
		slog.New(slog.NewTextHandler(io.Discard, nil))))

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest("POST", "/businesses/"+biz.String()+"/alerts/"+uuid.NewString()+"/ack", strings.NewReader(`{}`)))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("viewer ack = %d %s, want 403 from the middleware", rec.Code, rec.Body.String())
	}
	if len(auditor.calls) != 1 {
		t.Fatalf("%d audit writes, want exactly 1", len(auditor.calls))
	}
	// Exec args: business_id, user_id, entity_type, entity_id, action, result.
	args := auditor.calls[0]
	if args[2] != "business" || args[3] != biz.String() || args[4] != string(authz.AcknowledgeAlert) || args[5] != "denied" {
		t.Fatalf("denied audit row: %v, want entity business/%s, acknowledge_alert, denied", args, biz)
	}
}

func TestListSummaryMentionsAlreadyBelowWhenBreachIsTheFirstDay(t *testing.T) {
	e := newEnv(t)
	below := make([]band, 30)
	for i := range below {
		below[i] = band{lower: reserve / 2, median: reserve * 2}
	}
	e.evaluate(t, e.seedRun(t, "2026-10-31", 30, below))

	got, err := e.svc.List(e.ctx, e.biz, []string{alerts.StatusOpen})
	if err != nil || len(got) != 1 {
		t.Fatalf("list = %+v, %v", got, err)
	}
	want := "Your balance could fall below your reserve on 1 Nov 2026. It is already below your reserve."
	if got[0].Summary != want {
		t.Fatalf("summary %q, want %q", got[0].Summary, want)
	}
}

func TestListSummaryFallsBackToDateOnlyWhenPointsWerePruned(t *testing.T) {
	e := newEnv(t)
	// forecast_points is append-only, so a pruned run is modelled by an alert whose run id has no points.
	if _, err := e.pool.Exec(e.ctx, `
		INSERT INTO alerts (business_id, forecast_run_id, kind, severity, status, first_breach_day, reserve_kobo, lower_kobo, median_kobo)
		VALUES ($1, gen_random_uuid(), 'low_balance', 'warning', 'open', '2026-11-11', $2, $3, $4)`, e.biz, reserve, reserve/2, reserve*2); err != nil {
		t.Fatal(err)
	}

	got, err := e.svc.List(e.ctx, e.biz, []string{alerts.StatusOpen})
	if err != nil || len(got) != 1 {
		t.Fatalf("list = %+v, %v", got, err)
	}
	if want := "Your balance could fall below your reserve on 11 Nov 2026."; got[0].Summary != want {
		t.Fatalf("summary %q, want %q", got[0].Summary, want)
	}
}

func TestListIsNewestFirstAndCappedAt100(t *testing.T) {
	e := newEnv(t)
	if _, err := e.pool.Exec(e.ctx, `
		INSERT INTO alerts (business_id, forecast_run_id, kind, severity, status, first_breach_day, reserve_kobo, lower_kobo, median_kobo, resolved_at, created_at)
		SELECT $1, gen_random_uuid(), 'low_balance', 'warning', 'resolved', '2026-11-11', 1, 1, 1, now(), now() - make_interval(mins => g)
		FROM generate_series(1, 105) AS g`, e.biz); err != nil {
		t.Fatal(err)
	}
	got, err := e.svc.List(e.ctx, e.biz, []string{alerts.StatusResolved})
	if err != nil || len(got) != 100 {
		t.Fatalf("list returned %d rows, err %v, want 100", len(got), err)
	}
	for i := 1; i < len(got); i++ {
		if got[i].CreatedAt.After(got[i-1].CreatedAt) {
			t.Fatalf("row %d is newer than row %d", i, i-1)
		}
	}
}
