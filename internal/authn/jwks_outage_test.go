package authn_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"

	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/authn"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/testutil"
)

// After the first successful fetch, a JWKS outage must not stop tokens signed by
// an already cached key, and an unknown key must still be rejected.
func TestJWKSVerifierKeepsServingCachedKeysDuringOutage(t *testing.T) {
	issuer := testutil.NewIssuer(t)
	var down atomic.Bool
	mux := http.NewServeMux()
	mux.HandleFunc("/auth/v1/.well-known/jwks.json", func(w http.ResponseWriter, r *http.Request) {
		if down.Load() {
			http.Error(w, "outage", http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(issuer.JWKS("good-kid"))
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	v, err := authn.NewJWKSVerifier(ctx, srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	token := func(kid string) string {
		return issuer.TokenWithKid(jwt.MapClaims{
			"sub": uuid.NewString(), "aud": testutil.TestAudience, "iss": srv.URL + "/auth/v1",
			"exp": time.Now().Add(time.Hour).Unix(),
		}, kid)
	}

	down.Store(true)

	if _, err := v.Verify(token("unknown-kid")); err == nil {
		t.Error("unknown kid accepted during outage")
	}
	if _, err := v.Verify(token("good-kid")); err != nil {
		t.Errorf("cached key stopped working during outage: %v", err)
	}
}
