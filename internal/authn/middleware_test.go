package authn_test

import (
	"bytes"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/authn"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/httpx"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/testutil"
)

const testUser = "22222222-2222-2222-2222-222222222222"

// run wires RequestID + Middleware, sends req, and reports whether the
// protected handler ran and which user it saw.
func run(t *testing.T, issuer *testutil.Issuer, req *http.Request) (rec *httptest.ResponseRecorder, called bool, seen uuid.UUID) {
	t.Helper()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	return runWith(t, authn.TokenVerifier(issuer.Verifier()), logger, req)
}

func runWith(t *testing.T, v authn.TokenVerifier, logger *slog.Logger, req *http.Request) (rec *httptest.ResponseRecorder, called bool, seen uuid.UUID) {
	t.Helper()
	h := httpx.RequestID(authn.Middleware(v, logger)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		seen, _ = authn.UserIDFrom(r.Context())
		w.WriteHeader(http.StatusNoContent)
	})))
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec, called, seen
}

func newReq(headers ...string) *http.Request {
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	for _, v := range headers {
		req.Header.Add("Authorization", v)
	}
	return req
}

func TestMiddlewarePassesUserIDToHandler(t *testing.T) {
	issuer := testutil.NewIssuer(t)
	rec, called, seen := run(t, issuer, newReq("Bearer "+issuer.Token(uuid.MustParse(testUser))))
	if rec.Code != http.StatusNoContent || !called || seen.String() != testUser {
		t.Fatalf("code=%d called=%v seen=%s", rec.Code, called, seen)
	}
}

func TestMiddlewareRejectsWithGenericEnvelope(t *testing.T) {
	issuer := testutil.NewIssuer(t)
	good := issuer.Token(uuid.MustParse(testUser))
	cases := map[string][]string{
		"no header":        nil,
		"empty value":      {""},
		"wrong scheme":     {"Basic abc"},
		"bearer no token":  {"Bearer "},
		"bearer only":      {"Bearer"},
		"garbage":          {"Bearer not.a.jwt"},
		"lowercase scheme": {"bearer " + good},
		"extra spaces":     {"Bearer  " + good},
		"trailing space":   {"Bearer " + good + " "},
		"token and extra":  {"Bearer " + good + " more"},
		"tab separator":    {"Bearer\t" + good},
		"two headers":      {"Bearer " + good, "Bearer " + good},
		"good plus bad":    {"Bearer " + good, "Bearer junk"},
		"scheme glued":     {"Bearer" + good},
	}
	for name, headers := range cases {
		t.Run(name, func(t *testing.T) {
			rec, called, _ := run(t, issuer, newReq(headers...))
			if rec.Code != http.StatusUnauthorized || called {
				t.Fatalf("code=%d called=%v", rec.Code, called)
			}
			body := rec.Body.String()
			lower := strings.ToLower(body)
			if !strings.Contains(body, `"unauthorized"`) || strings.Contains(lower, "jwt") || strings.Contains(lower, "signature") || strings.Contains(lower, "expired") {
				t.Fatalf("body should be generic: %s", body)
			}
		})
	}
}

// countingVerifier records calls so tests can prove Verify was skipped.
type countingVerifier struct{ calls int }

func (c *countingVerifier) Verify(string) (uuid.UUID, error) {
	c.calls++
	return uuid.Nil, errors.New("rejected")
}

func TestMiddlewareRejectsOversizedTokenBeforeVerify(t *testing.T) {
	v := &countingVerifier{}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	req := newReq("Bearer " + strings.Repeat("a", 8193))
	rec, called, _ := runWith(t, v, logger, req)
	if rec.Code != http.StatusUnauthorized || called || v.calls != 0 {
		t.Fatalf("code=%d called=%v verifyCalls=%d", rec.Code, called, v.calls)
	}
	if !strings.Contains(rec.Body.String(), `"unauthorized"`) {
		t.Fatalf("expected envelope: %s", rec.Body.String())
	}
}

func TestMiddlewareLogsReasonClassNeverTheToken(t *testing.T) {
	var logs bytes.Buffer
	// Default (Info) level: the rejection line must be emitted at Warn or above.
	logger := slog.New(slog.NewTextHandler(&logs, nil))

	issuer := testutil.NewIssuer(t)
	secret := "SECRETMARKER.payload.sig"
	rec, _, _ := runWith(t, issuer.Verifier(), logger, newReq("Bearer "+secret))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("code = %d", rec.Code)
	}
	if strings.Contains(rec.Body.String(), "SECRETMARKER") || strings.Contains(logs.String(), "SECRETMARKER") {
		t.Fatalf("token leaked; body=%s logs=%s", rec.Body.String(), logs.String())
	}
	reqID := rec.Header().Get("X-Request-ID")
	if !strings.Contains(logs.String(), "invalid_token") || !strings.Contains(logs.String(), reqID) {
		t.Fatalf("expected reason class and request id in log: %s", logs.String())
	}

	for header, reason := range map[string]string{"": "missing_header", "Basic abc": "malformed_header"} {
		logs.Reset()
		req := newReq()
		if header != "" {
			req = newReq(header)
		}
		runWith(t, issuer.Verifier(), logger, req)
		if !strings.Contains(logs.String(), reason) {
			t.Fatalf("want %s in log: %s", reason, logs.String())
		}
	}
}

func TestMiddlewareNilLoggerDoesNotPanic(t *testing.T) {
	issuer := testutil.NewIssuer(t)
	rec, called, _ := runWith(t, issuer.Verifier(), nil, newReq("Bearer not.a.jwt"))
	if rec.Code != http.StatusUnauthorized || called || !strings.Contains(rec.Body.String(), `"unauthorized"`) {
		t.Fatalf("code=%d called=%v body=%s", rec.Code, called, rec.Body.String())
	}
}
