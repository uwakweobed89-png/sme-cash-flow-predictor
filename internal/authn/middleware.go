package authn

import (
	"context"
	"log/slog"
	"net/http"
	"strings"

	"github.com/google/uuid"

	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/httpx"
)

// Fixed reason classes for the server-side log. The client always gets the
// same generic 401 envelope regardless of class.
const (
	reasonMissingHeader   = "missing_header"
	reasonMalformedHeader = "malformed_header"
	reasonInvalidToken    = "invalid_token"
)

const (
	bearerPrefix = "Bearer "
	maxTokenLen  = 8192
)

type TokenVerifier interface {
	Verify(raw string) (uuid.UUID, error)
}

type userKey struct{}

func WithUserID(ctx context.Context, id uuid.UUID) context.Context {
	return context.WithValue(ctx, userKey{}, id)
}

func UserIDFrom(ctx context.Context) (uuid.UUID, bool) {
	id, ok := ctx.Value(userKey{}).(uuid.UUID)
	return id, ok
}

func Middleware(v TokenVerifier, logger *slog.Logger) func(http.Handler) http.Handler {
	if logger == nil {
		logger = slog.Default()
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			raw, reason := bearerToken(r)
			if reason != "" {
				deny(w, r, logger, reason)
				return
			}
			id, err := v.Verify(raw)
			if err != nil {
				deny(w, r, logger, reasonInvalidToken)
				return
			}
			next.ServeHTTP(w, r.WithContext(WithUserID(r.Context(), id)))
		})
	}
}

// bearerToken accepts exactly one Authorization header of the form
// "Bearer <token>" with a single space and no whitespace in the token.
// Anything else returns a reason class and an empty token.
func bearerToken(r *http.Request) (string, string) {
	values := r.Header.Values("Authorization")
	switch len(values) {
	case 0:
		return "", reasonMissingHeader
	case 1:
	default:
		return "", reasonMalformedHeader
	}
	h := values[0]
	if h == "" {
		return "", reasonMissingHeader
	}
	if !strings.HasPrefix(h, bearerPrefix) {
		return "", reasonMalformedHeader
	}
	token := h[len(bearerPrefix):]
	if token == "" || len(token) > maxTokenLen || strings.ContainsAny(token, " \t\r\n") {
		return "", reasonMalformedHeader
	}
	return token, ""
}

func deny(w http.ResponseWriter, r *http.Request, logger *slog.Logger, reason string) {
	logger.Warn("auth rejected",
		"request_id", httpx.RequestIDFrom(r.Context()),
		"reason", reason,
	)
	httpx.WriteError(w, r, http.StatusUnauthorized, "unauthorized", "Sign in to continue.")
}
