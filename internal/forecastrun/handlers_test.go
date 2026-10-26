// internal/forecastrun/handlers_test.go
package forecastrun_test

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
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/forecastrun"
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
// panics on it. So a 403 here proves the middleware layer itself refuses the viewer, independent of the
// role re-check inside the service.
func TestMiddlewareRefusesAViewerBeforeTheServiceIsReached(t *testing.T) {
	user, biz := uuid.New(), uuid.New()
	auditor := &recordingAudit{}
	router := chi.NewRouter()
	router.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(w, r.WithContext(authn.WithUserID(r.Context(), user)))
		})
	})
	router.Route("/businesses/{business_id}", forecastrun.Routes(nil, fixedRole{authz.RoleViewer}, auditor,
		slog.New(slog.NewTextHandler(io.Discard, nil)), nil))

	post := httptest.NewRecorder()
	router.ServeHTTP(post, httptest.NewRequest("POST", "/businesses/"+biz.String()+"/forecasts", strings.NewReader(`{"horizon_days":30}`)))
	if post.Code != http.StatusForbidden {
		t.Fatalf("viewer POST = %d %s, want 403 from the middleware", post.Code, post.Body.String())
	}
	if len(auditor.calls) != 1 {
		t.Fatalf("%d audit writes, want exactly 1", len(auditor.calls))
	}
	// Exec args: business_id, user_id, entity_type, entity_id, action, result.
	args := auditor.calls[0]
	if args[2] != "business" || args[3] != biz.String() || args[4] != string(authz.RunForecast) || args[5] != "denied" {
		t.Fatalf("denied audit row: %v, want entity business/%s, run_forecast, denied", args, biz)
	}
}
