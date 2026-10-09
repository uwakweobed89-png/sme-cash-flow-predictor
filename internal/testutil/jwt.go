// Package testutil holds helpers shared by tests only.
package testutil

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"

	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/authn"
)

const (
	TestIssuer   = "https://test.supabase.co/auth/v1"
	TestAudience = "authenticated"
)

type Issuer struct {
	t   *testing.T
	key *ecdsa.PrivateKey
}

func NewIssuer(t *testing.T) *Issuer {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return &Issuer{t: t, key: key}
}

func (i *Issuer) Verifier() *authn.Verifier {
	return authn.NewVerifier(func(*jwt.Token) (any, error) { return &i.key.PublicKey, nil }, TestIssuer)
}

func (i *Issuer) Token(sub uuid.UUID) string {
	return i.TokenWith(jwt.MapClaims{
		"sub": sub.String(),
		"aud": TestAudience,
		"iss": TestIssuer,
		"iat": time.Now().Unix(),
		"exp": time.Now().Add(time.Hour).Unix(),
	})
}

func (i *Issuer) TokenWith(claims jwt.MapClaims) string {
	i.t.Helper()
	signed, err := jwt.NewWithClaims(jwt.SigningMethodES256, claims).SignedString(i.key)
	if err != nil {
		i.t.Fatal(err)
	}
	return signed
}

// PublicKey exposes the verification key for algorithm-confusion tests.
func (i *Issuer) PublicKey() *ecdsa.PublicKey { return &i.key.PublicKey }
