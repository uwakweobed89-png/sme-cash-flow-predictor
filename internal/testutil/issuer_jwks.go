package testutil

import (
	"encoding/base64"
	"encoding/json"

	"github.com/golang-jwt/jwt/v5"
)

// JWKS returns a JWK Set document publishing the issuer's public key under kid.
func (i *Issuer) JWKS(kid string) []byte {
	pub := i.key.PublicKey
	enc := base64.RawURLEncoding.EncodeToString
	size := (pub.Curve.Params().BitSize + 7) / 8
	doc := map[string]any{"keys": []map[string]string{{
		"kty": "EC", "crv": "P-256", "alg": "ES256", "use": "sig", "kid": kid,
		"x": enc(pub.X.FillBytes(make([]byte, size))),
		"y": enc(pub.Y.FillBytes(make([]byte, size))),
	}}}
	out, err := json.Marshal(doc)
	if err != nil {
		i.t.Fatal(err)
	}
	return out
}

// TokenWithKid signs claims with ES256 and a kid header.
func (i *Issuer) TokenWithKid(claims jwt.MapClaims, kid string) string {
	i.t.Helper()
	tok := jwt.NewWithClaims(jwt.SigningMethodES256, claims)
	tok.Header["kid"] = kid
	signed, err := tok.SignedString(i.key)
	if err != nil {
		i.t.Fatal(err)
	}
	return signed
}
