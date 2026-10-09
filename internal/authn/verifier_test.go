package authn_test

import (
	"crypto/x509"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"

	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/authn"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/testutil"
)

func TestVerifyAcceptsValidToken(t *testing.T) {
	issuer := testutil.NewIssuer(t)
	want := uuid.New()
	got, err := issuer.Verifier().Verify(issuer.Token(want))
	if err != nil || got != want {
		t.Fatalf("got %v, %v; want %v", got, err, want)
	}
}

func TestVerifyRejectsBadTokens(t *testing.T) {
	issuer := testutil.NewIssuer(t)
	verifier := issuer.Verifier()
	now := time.Now()
	valid := func() jwt.MapClaims {
		return jwt.MapClaims{
			"sub": uuid.NewString(), "aud": testutil.TestAudience, "iss": testutil.TestIssuer,
			"iat": now.Unix(), "exp": now.Add(time.Hour).Unix(),
		}
	}

	mutate := func(f func(jwt.MapClaims)) string {
		c := valid()
		f(c)
		return issuer.TokenWith(c)
	}

	cases := map[string]string{
		"expired":        mutate(func(c jwt.MapClaims) { c["exp"] = now.Add(-time.Hour).Unix() }),
		"missing exp":    mutate(func(c jwt.MapClaims) { delete(c, "exp") }),
		"wrong audience": mutate(func(c jwt.MapClaims) { c["aud"] = "anon" }),
		"wrong issuer":   mutate(func(c jwt.MapClaims) { c["iss"] = "https://evil.example/auth/v1" }),
		"sub not uuid":   mutate(func(c jwt.MapClaims) { c["sub"] = "admin" }),
		"missing sub":    mutate(func(c jwt.MapClaims) { delete(c, "sub") }),
		"garbage":        "not.a.jwt",
		"empty":          "",
	}

	// alg none
	noneTok, err := jwt.NewWithClaims(jwt.SigningMethodNone, valid()).SignedString(jwt.UnsafeAllowNoneSignatureType)
	if err != nil {
		t.Fatal(err)
	}
	cases["alg none"] = noneTok

	// algorithm confusion: HS256 signed using the public key bytes as the secret
	pubBytes, err := x509.MarshalPKIXPublicKey(issuer.PublicKey())
	if err != nil {
		t.Fatal(err)
	}
	hsTok, err := jwt.NewWithClaims(jwt.SigningMethodHS256, valid()).SignedString(pubBytes)
	if err != nil {
		t.Fatal(err)
	}
	cases["hs256 confusion"] = hsTok

	for name, raw := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := verifier.Verify(raw); err == nil {
				t.Fatalf("%s token was accepted", name)
			}
		})
	}
}

func TestVerifyRejectsTokenSignedByAnotherKey(t *testing.T) {
	attacker := testutil.NewIssuer(t)
	victim := testutil.NewIssuer(t)
	if _, err := victim.Verifier().Verify(attacker.Token(uuid.New())); err == nil {
		t.Fatal("token signed by a different key was accepted")
	}
}

func TestVerifyErrorsDoNotEchoTokenOrClaims(t *testing.T) {
	issuer := testutil.NewIssuer(t)
	marker := "leak-marker-" + uuid.NewString()
	raw := issuer.TokenWith(jwt.MapClaims{
		"sub": marker, "aud": marker, "iss": marker,
		"exp": time.Now().Add(time.Hour).Unix(),
	})
	for _, input := range []string{raw, raw + "x", marker} {
		_, err := issuer.Verifier().Verify(input)
		if err == nil {
			t.Fatal("expected rejection")
		}
		if !errors.Is(err, authn.ErrInvalidToken) {
			t.Fatalf("error is not ErrInvalidToken: %v", err)
		}
		if strings.Contains(err.Error(), marker) || strings.Contains(err.Error(), input) {
			t.Fatalf("error leaks token or claims: %v", err)
		}
	}
}

func TestVerifyRejectsRS256Token(t *testing.T) {
	// The brief allows RS256 for asymmetric projects; this project publishes
	// ES256 only, so the pin is ES256 alone. An RS256 token must not pass even
	// if a key function were to hand back a usable key.
	issuer := testutil.NewIssuer(t)
	tok := jwt.NewWithClaims(jwt.SigningMethodRS256, jwt.MapClaims{
		"sub": uuid.NewString(), "aud": testutil.TestAudience, "iss": testutil.TestIssuer,
		"exp": time.Now().Add(time.Hour).Unix(),
	})
	signed, err := tok.SignedString(mustRSAKey(t))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := issuer.Verifier().Verify(signed); err == nil {
		t.Fatal("RS256 token was accepted")
	}
}

// A vulnerable keyfunc that returns whatever key matches the header alg would
// accept an HS256 token signed with the public key bytes. The pinned method
// list must reject it before the key is ever used.
func TestVerifyPinsAlgorithmEvenWithPermissiveKeyfunc(t *testing.T) {
	issuer := testutil.NewIssuer(t)
	pubBytes, err := x509.MarshalPKIXPublicKey(issuer.PublicKey())
	if err != nil {
		t.Fatal(err)
	}
	permissive := authn.NewVerifier(func(tok *jwt.Token) (any, error) {
		if _, ok := tok.Method.(*jwt.SigningMethodHMAC); ok {
			return pubBytes, nil
		}
		return issuer.PublicKey(), nil
	}, testutil.TestIssuer)
	hsTok, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"sub": uuid.NewString(), "aud": testutil.TestAudience, "iss": testutil.TestIssuer,
		"exp": time.Now().Add(time.Hour).Unix(),
	}).SignedString(pubBytes)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := permissive.Verify(hsTok); err == nil {
		t.Fatal("HS256 token accepted by permissive keyfunc")
	}
}
