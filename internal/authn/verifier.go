// Package authn verifies Supabase access tokens.
package authn

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/MicahParks/keyfunc/v3"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

const (
	audience   = "authenticated"
	clockSkew  = 10 * time.Second
	jwksSuffix = "/auth/v1/.well-known/jwks.json"
	issuerPath = "/auth/v1"
)

// allowedMethods is pinned here, never read from the token header. The project
// publishes one ES256 (P-256) key; HS256, RS256 and none are all rejected.
var allowedMethods = []string{"ES256"}

// ErrInvalidToken is the only error Verify returns. It carries no token or
// claim data, so callers can log or return it safely.
var ErrInvalidToken = errors.New("invalid token")

type Verifier struct {
	keyfunc jwt.Keyfunc
	issuer  string
}

func NewVerifier(kf jwt.Keyfunc, issuer string) *Verifier {
	return &Verifier{keyfunc: kf, issuer: issuer}
}

// NewJWKSVerifier trusts the signing keys published by the Supabase project.
// The JWKS refresh goroutine stops when ctx is cancelled.
func NewJWKSVerifier(ctx context.Context, supabaseURL string) (*Verifier, error) {
	base := strings.TrimRight(supabaseURL, "/")
	k, err := keyfunc.NewDefaultCtx(ctx, []string{base + jwksSuffix})
	if err != nil {
		return nil, fmt.Errorf("load jwks: %w", err)
	}
	return NewVerifier(k.Keyfunc, base+issuerPath), nil
}

// Verify returns the user id (the token subject) of a valid Supabase access
// token. Every failure returns ErrInvalidToken with no detail.
func (v *Verifier) Verify(raw string) (uuid.UUID, error) {
	if raw == "" {
		return uuid.Nil, ErrInvalidToken
	}
	token, err := jwt.Parse(raw, v.keyfunc,
		jwt.WithValidMethods(allowedMethods),
		jwt.WithAudience(audience),
		jwt.WithIssuer(v.issuer),
		jwt.WithExpirationRequired(),
		jwt.WithLeeway(clockSkew),
	)
	if err != nil || !token.Valid {
		return uuid.Nil, ErrInvalidToken
	}
	subject, err := token.Claims.GetSubject()
	if err != nil || subject == "" {
		return uuid.Nil, ErrInvalidToken
	}
	id, err := uuid.Parse(subject)
	if err != nil || id == uuid.Nil {
		return uuid.Nil, ErrInvalidToken
	}
	return id, nil
}
