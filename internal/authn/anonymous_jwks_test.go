package authn_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"

	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/authn"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/testutil"
)

func TestVerifyRejectsAnonymousUsers(t *testing.T) {
	issuer := testutil.NewIssuer(t)
	claims := func(extra map[string]any) jwt.MapClaims {
		c := jwt.MapClaims{
			"sub": uuid.NewString(), "aud": testutil.TestAudience, "iss": testutil.TestIssuer,
			"exp": time.Now().Add(time.Hour).Unix(),
		}
		for k, v := range extra {
			c[k] = v
		}
		return c
	}
	reject := map[string]any{"true": true, "string true": "true", "number": 1, "null-ish object": map[string]any{}}
	for name, v := range reject {
		if _, err := issuer.Verifier().Verify(issuer.TokenWith(claims(map[string]any{"is_anonymous": v}))); err == nil {
			t.Errorf("is_anonymous=%s was accepted", name)
		}
	}
	for name, extra := range map[string]map[string]any{"absent": nil, "false": {"is_anonymous": false}} {
		if _, err := issuer.Verifier().Verify(issuer.TokenWith(claims(extra))); err != nil {
			t.Errorf("is_anonymous %s was rejected: %v", name, err)
		}
	}
}

func jwksServer(t *testing.T, issuer *testutil.Issuer, status int) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/auth/v1/.well-known/jwks.json", func(w http.ResponseWriter, r *http.Request) {
		if status != http.StatusOK {
			http.Error(w, "boom", status)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(issuer.JWKS("good-kid"))
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func TestJWKSVerifier(t *testing.T) {
	issuer := testutil.NewIssuer(t)
	srv := jwksServer(t, issuer, http.StatusOK)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	v, err := authn.NewJWKSVerifier(ctx, srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	claims := func() jwt.MapClaims {
		return jwt.MapClaims{
			"sub": uuid.NewString(), "aud": testutil.TestAudience, "iss": srv.URL + "/auth/v1",
			"exp": time.Now().Add(time.Hour).Unix(),
		}
	}

	if _, err := v.Verify(issuer.TokenWithKid(claims(), "good-kid")); err != nil {
		t.Fatalf("good token rejected: %v", err)
	}
	if _, err := v.Verify(issuer.TokenWithKid(claims(), "unknown-kid")); err == nil {
		t.Error("unknown kid accepted")
	}
	hs := jwt.NewWithClaims(jwt.SigningMethodHS256, claims())
	hs.Header["kid"] = "good-kid"
	signed, err := hs.SignedString([]byte("secret"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := v.Verify(signed); err == nil {
		t.Error("wrong-alg token accepted")
	}
}

func TestJWKSFetchFailureReturnsErrorWithoutSecret(t *testing.T) {
	issuer := testutil.NewIssuer(t)
	srv := jwksServer(t, issuer, http.StatusInternalServerError)
	for _, base := range []string{srv.URL, "http://127.0.0.1:1/s3cr3t-path"} {
		_, err := authn.NewJWKSVerifier(context.Background(), base)
		if err == nil {
			t.Fatalf("%s: expected an error", base)
		}
		if strings.Contains(err.Error(), "s3cr3t") || strings.Contains(err.Error(), "127.0.0.1") {
			t.Errorf("error leaks the url: %v", err)
		}
	}
}
