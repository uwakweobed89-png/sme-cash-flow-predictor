package authz_test

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/authn"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/authz"
)

// maskedError mimics business.internalError: fixed Error() text, real cause behind Unwrap.
type maskedError struct{ cause error }

func (e *maskedError) Error() string { return "internal error" }
func (e *maskedError) Unwrap() error { return e.cause }

type failingLookup struct{ err error }

func (f failingLookup) RoleFor(context.Context, uuid.UUID, uuid.UUID) (authz.Role, error) {
	return "", f.err
}

func TestLookupFailureLogsTheWrappedCause(t *testing.T) {
	var logs bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&logs, nil))
	r := chi.NewRouter()
	r.Route("/b/{business_id}", func(r chi.Router) {
		r.With(authz.Require(failingLookup{&maskedError{testErr("connection refused by pool")}}, &fakeAuditor{}, logger, authz.EditBusinessSettings)).
			Patch("/", func(http.ResponseWriter, *http.Request) {})
	})
	req := httptest.NewRequest(http.MethodPatch, "/b/"+uuid.NewString()+"/", strings.NewReader(""))
	req = req.WithContext(authn.WithUserID(req.Context(), uuid.New()))
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("code=%d", rec.Code)
	}
	if !strings.Contains(logs.String(), "connection refused by pool") {
		t.Fatalf("cause missing from log: %s", logs.String())
	}
	if strings.Contains(rec.Body.String(), "connection refused") {
		t.Fatalf("cause leaked to client: %s", rec.Body.String())
	}
}

type testErr string

func (e testErr) Error() string { return string(e) }
