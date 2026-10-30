// internal/config/config.go
package config

import (
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"strconv"
	"strings"
)

type Config struct {
	Env string
	// EnvSet reports whether APP_ENV was provided. Env defaults to development, so anything that must
	// not be enabled by default (the mock provider) checks EnvSet as well.
	EnvSet      bool
	Port        string
	DatabaseURL string
	// MigrateDatabaseURL is used only to run migrations. A pooled endpoint (PgBouncer) breaks
	// migrations with "prepared statement name is already in use", so point this at the direct
	// endpoint when DatabaseURL is pooled. It falls back to DatabaseURL when unset.
	MigrateDatabaseURL string
	SupabaseURL        string
	// TrustProxy makes the rate limiter read the client address from the last
	// X-Forwarded-For entry. Enable only when every request arrives through our own proxy.
	TrustProxy bool
	// FakeProviderSecret is the HMAC secret of the MOCK provider. It is never logged or printed; the
	// mock is registered only outside production and only when this is set.
	FakeProviderSecret string
}

// minFakeSecretBytes keeps a guessable secret from letting anyone forge mock webhooks in a shared staging.
const minFakeSecretBytes = 32

var validEnvs = map[string]bool{"development": true, "staging": true, "production": true}

func Load(getenv func(string) string) (Config, error) {
	rawEnv := clean(getenv("APP_ENV"))
	cfg := Config{
		Env:         valueOr(rawEnv, "development"),
		EnvSet:      rawEnv != "",
		Port:        valueOr(clean(getenv("PORT")), "8080"),
		DatabaseURL: clean(getenv("DATABASE_URL")),
		SupabaseURL: strings.TrimRight(clean(getenv("SUPABASE_URL")), "/"),

		FakeProviderSecret: clean(getenv("FAKE_PROVIDER_WEBHOOK_SECRET")),
	}

	rawMigrate := clean(getenv("MIGRATE_DATABASE_URL"))
	cfg.MigrateDatabaseURL = valueOr(rawMigrate, cfg.DatabaseURL)

	var problems []error
	if rawMigrate != "" && pooledHost(rawMigrate) {
		problems = append(problems, errors.New("MIGRATE_DATABASE_URL must be the direct endpoint, not a pooled one (host contains -pooler)"))
	}
	if raw := clean(getenv("TRUST_PROXY")); raw != "" {
		trust, err := strconv.ParseBool(raw)
		if err != nil {
			problems = append(problems, errors.New("TRUST_PROXY must be a boolean such as true or false"))
		}
		cfg.TrustProxy = trust
	}
	if !validEnvs[cfg.Env] {
		problems = append(problems, fmt.Errorf("APP_ENV must be development, staging or production, got %q", cfg.Env))
	}
	if cfg.FakeProviderSecret != "" && len(cfg.FakeProviderSecret) < minFakeSecretBytes {
		problems = append(problems, fmt.Errorf("FAKE_PROVIDER_WEBHOOK_SECRET must be at least %d bytes", minFakeSecretBytes))
	}
	if cfg.DatabaseURL == "" {
		problems = append(problems, errors.New("DATABASE_URL is required"))
	}
	if cfg.SupabaseURL == "" {
		problems = append(problems, errors.New("SUPABASE_URL is required"))
	} else if !secureURL(cfg.SupabaseURL) {
		problems = append(problems, errors.New("SUPABASE_URL must be an https URL (http is allowed only for localhost and 127.0.0.1) and the host must not end in a dot"))
	}
	return cfg, errors.Join(problems...)
}

const redacted = "config{database_url: [REDACTED]}"

// String and GoString keep the database url out of %v, %+v and %#v output.
func (c Config) String() string   { return redacted }
func (c Config) GoString() string { return redacted }

// LogValue keeps secrets out of logs when a Config is logged as a whole.
func (c Config) LogValue() slog.Value {
	return slog.GroupValue(
		slog.String("env", c.Env),
		slog.String("port", c.Port),
		slog.String("supabase_url", c.SupabaseURL),
		slog.Bool("trust_proxy", c.TrustProxy),
	)
}

func clean(v string) string {
	v = strings.TrimSpace(v)
	if len(v) >= 2 {
		first, last := v[0], v[len(v)-1]
		if (first == '"' || first == '\'') && first == last {
			v = strings.TrimSpace(v[1 : len(v)-1])
		}
	}
	return v
}

func valueOr(v, fallback string) string {
	if v == "" {
		return fallback
	}
	return v
}

// pooledHost reports whether the connection string points at a Neon pooled endpoint. A string that
// does not parse is left to db.ValidateURL, which reports it without echoing the input.
func pooledHost(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	return strings.Contains(u.Hostname(), "-pooler")
}

// secureURL requires https, with plain http allowed only for local development hosts.
func secureURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" {
		return false
	}
	// A trailing dot is a valid DNS name but never matches the token issuer.
	if strings.HasSuffix(u.Hostname(), ".") {
		return false
	}
	switch u.Scheme {
	case "https":
		return true
	case "http":
		return u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1"
	}
	return false
}
