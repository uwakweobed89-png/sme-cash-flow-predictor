// internal/config/config_test.go
package config

import (
	"fmt"
	"log/slog"
	"strings"
	"testing"
)

func envFrom(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

func TestLoadDefaultsAndRequired(t *testing.T) {
	cfg, err := Load(envFrom(map[string]string{
		"DATABASE_URL": "postgres://u:p@host/db",
		"SUPABASE_URL": "https://abc.supabase.co",
	}))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.Env != "development" || cfg.Port != "8080" {
		t.Fatalf("defaults wrong: %+v", cfg)
	}
}

func TestLoadTrustProxy(t *testing.T) {
	cases := map[string]bool{"": false, "false": false, "0": false, "1": true, "TRUE": true, "true": true, `"true"`: true}
	for value, want := range cases {
		cfg, err := Load(envFrom(map[string]string{
			"DATABASE_URL": "postgres://u:p@host/db",
			"SUPABASE_URL": "https://abc.supabase.co",
			"TRUST_PROXY":  value,
		}))
		if err != nil {
			t.Fatalf("TRUST_PROXY=%q: %v", value, err)
		}
		if cfg.TrustProxy != want {
			t.Errorf("TRUST_PROXY=%q: got %v want %v", value, cfg.TrustProxy, want)
		}
	}
}

func TestLoadRejectsJunkTrustProxy(t *testing.T) {
	for _, value := range []string{"yes", "on", "tru", "enabled"} {
		_, err := Load(envFrom(map[string]string{
			"DATABASE_URL": "postgres://u:p@host/db",
			"SUPABASE_URL": "https://abc.supabase.co",
			"TRUST_PROXY":  value,
		}))
		if err == nil || !strings.Contains(err.Error(), "TRUST_PROXY") {
			t.Errorf("TRUST_PROXY=%q: error %v should name the variable", value, err)
		}
	}
}

func TestLoadRequiresHTTPSSupabaseURL(t *testing.T) {
	ok := []string{"https://abc.supabase.co", "http://localhost:54321", "http://127.0.0.1:9999", "https://localhost"}
	bad := []string{"http://abc.supabase.co", "ftp://abc.supabase.co", "abc.supabase.co", "http://localhost.evil.com", "http://127.0.0.1.evil.com", "https://", "http://user@localhost.evil.com"}
	load := func(u string) error {
		_, err := Load(envFrom(map[string]string{"DATABASE_URL": "postgres://u:p@host/db", "SUPABASE_URL": u}))
		return err
	}
	for _, u := range ok {
		if err := load(u); err != nil {
			t.Errorf("%s should be accepted: %v", u, err)
		}
	}
	for _, u := range bad {
		err := load(u)
		if err == nil || !strings.Contains(err.Error(), "SUPABASE_URL") {
			t.Errorf("%s should be rejected naming SUPABASE_URL, got %v", u, err)
		}
	}
}

func TestLoadNamesEveryMissingVariable(t *testing.T) {
	_, err := Load(envFrom(map[string]string{}))
	if err == nil {
		t.Fatal("expected an error")
	}
	for _, name := range []string{"DATABASE_URL", "SUPABASE_URL"} {
		if !strings.Contains(err.Error(), name) {
			t.Errorf("error %q should name %s", err, name)
		}
	}
}

func TestLoadTrimsWhitespaceQuotesAndTrailingSlash(t *testing.T) {
	cfg, err := Load(envFrom(map[string]string{
		"DATABASE_URL": `  "postgres://u:p@host/db"  `,
		"SUPABASE_URL": `'https://abc.supabase.co/'`,
	}))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.DatabaseURL != "postgres://u:p@host/db" {
		t.Errorf("DatabaseURL not cleaned: %q", cfg.DatabaseURL)
	}
	if cfg.SupabaseURL != "https://abc.supabase.co" {
		t.Errorf("SupabaseURL not cleaned: %q", cfg.SupabaseURL)
	}
}

func TestMigrateDatabaseURLFallsBackToDatabaseURL(t *testing.T) {
	cfg, err := Load(envFrom(map[string]string{
		"DATABASE_URL": "postgres://u:p@pooled-host/db",
		"SUPABASE_URL": "https://abc.supabase.co",
	}))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.MigrateDatabaseURL != cfg.DatabaseURL {
		t.Errorf("MigrateDatabaseURL = %q, want the DatabaseURL fallback", cfg.MigrateDatabaseURL)
	}
}

func TestMigrateDatabaseURLIsSeparateAndCleaned(t *testing.T) {
	cfg, err := Load(envFrom(map[string]string{
		"DATABASE_URL":         "postgres://u:p@pooled-host/db",
		"MIGRATE_DATABASE_URL": ` "postgres://u:p@direct-host/db" `,
		"SUPABASE_URL":         "https://abc.supabase.co",
	}))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.MigrateDatabaseURL != "postgres://u:p@direct-host/db" {
		t.Errorf("MigrateDatabaseURL = %q, want the cleaned direct url", cfg.MigrateDatabaseURL)
	}
	if cfg.DatabaseURL != "postgres://u:p@pooled-host/db" {
		t.Errorf("DatabaseURL changed: %q", cfg.DatabaseURL)
	}
}

func TestMigrateDatabaseURLNeverPrinted(t *testing.T) {
	cfg := Config{Env: "development", Port: "8080", MigrateDatabaseURL: "postgres://u:supersecret@host/db", SupabaseURL: "https://abc.supabase.co"}
	for _, got := range []string{
		fmt.Sprintf("%v", cfg), fmt.Sprintf("%+v", cfg), fmt.Sprintf("%#v", cfg),
		slog.GroupValue(cfg.LogValue().Group()...).String(),
	} {
		if strings.Contains(got, "supersecret") || strings.Contains(got, "postgres://") {
			t.Fatalf("output leaks the migrate database url: %s", got)
		}
	}
}

func TestLoadRejectsPooledMigrateDatabaseURL(t *testing.T) {
	_, err := Load(envFrom(map[string]string{
		"DATABASE_URL":         "postgres://u:p@ep-abc-pooler.eu.aws.neon.tech/db",
		"MIGRATE_DATABASE_URL": "postgres://u:supersecret@ep-abc-pooler.eu.aws.neon.tech/db",
		"SUPABASE_URL":         "https://abc.supabase.co",
	}))
	if err == nil || !strings.Contains(err.Error(), "MIGRATE_DATABASE_URL") {
		t.Fatalf("expected a MIGRATE_DATABASE_URL error, got %v", err)
	}
	if strings.Contains(err.Error(), "supersecret") || strings.Contains(err.Error(), "postgres://") {
		t.Fatalf("error leaks the url: %v", err)
	}
}

func TestLoadAllowsPooledDatabaseURLWithDirectMigrateURL(t *testing.T) {
	_, err := Load(envFrom(map[string]string{
		"DATABASE_URL":         "postgres://u:p@ep-abc-pooler.eu.aws.neon.tech/db",
		"MIGRATE_DATABASE_URL": "postgres://u:p@ep-abc.eu.aws.neon.tech/db",
		"SUPABASE_URL":         "https://abc.supabase.co",
	}))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

// A trailing dot is a valid DNS name, so the key fetch works, but the token issuer never matches it
// and every real token is rejected. Seen on the first Render deploy; refuse it at boot instead.
func TestLoadRejectsSupabaseHostWithTrailingDot(t *testing.T) {
	for _, raw := range []string{"https://abc.supabase.co.", "https://abc.supabase.co./", "https://abc.supabase.co.:443"} {
		_, err := Load(envFrom(map[string]string{
			"DATABASE_URL": "postgres://u:p@host/db",
			"SUPABASE_URL": raw,
		}))
		if err == nil || !strings.Contains(err.Error(), "SUPABASE_URL") {
			t.Errorf("%q: expected a SUPABASE_URL error, got %v", raw, err)
		}
	}
}

func TestLoadRejectsUnknownEnv(t *testing.T) {
	_, err := Load(envFrom(map[string]string{
		"APP_ENV":      "prod",
		"DATABASE_URL": "postgres://u:p@host/db",
		"SUPABASE_URL": "https://abc.supabase.co",
	}))
	if err == nil || !strings.Contains(err.Error(), "APP_ENV") {
		t.Fatalf("expected APP_ENV error, got %v", err)
	}
}

func TestLogValueNeverContainsSecrets(t *testing.T) {
	cfg := Config{Env: "development", Port: "8080", DatabaseURL: "postgres://u:supersecret@host/db", SupabaseURL: "https://abc.supabase.co"}
	got := slog.GroupValue(cfg.LogValue().Group()...).String()
	if strings.Contains(got, "supersecret") || strings.Contains(got, "postgres://") {
		t.Fatalf("log value leaks the database url: %s", got)
	}
}

func TestConfigFormattingNeverContainsDatabaseURL(t *testing.T) {
	cfg := Config{Env: "development", Port: "8080", DatabaseURL: "postgres://u:supersecret@host/db", SupabaseURL: "https://abc.supabase.co"}
	for _, got := range []string{
		fmt.Sprintf("%v", cfg), fmt.Sprintf("%+v", cfg), fmt.Sprintf("%#v", cfg),
		fmt.Sprintf("%v", &cfg), fmt.Sprintf("%+v", &cfg), fmt.Sprintf("%#v", &cfg),
	} {
		if strings.Contains(got, "supersecret") || strings.Contains(got, "postgres://") {
			t.Fatalf("formatting leaks the database url: %s", got)
		}
	}
}

func TestFakeProviderSecretIsLoadedButNeverPrinted(t *testing.T) {
	const secret = "fake-secret-value-0123456789-abcdefghij"
	cfg, err := Load(envFrom(map[string]string{
		"DATABASE_URL":                 "postgres://u:p@host/db",
		"SUPABASE_URL":                 "https://abc.supabase.co",
		"FAKE_PROVIDER_WEBHOOK_SECRET": secret,
	}))
	if err != nil || cfg.FakeProviderSecret != secret {
		t.Fatalf("secret not loaded: %v %+v", err, cfg.FakeProviderSecret)
	}
	var logs strings.Builder
	slog.New(slog.NewTextHandler(&logs, nil)).Info("starting", "config", cfg)
	for _, printed := range []string{fmt.Sprintf("%v", cfg), fmt.Sprintf("%+v", cfg), fmt.Sprintf("%#v", cfg), logs.String()} {
		if strings.Contains(printed, secret) {
			t.Fatalf("secret printed: %s", printed)
		}
	}
}

func TestEnvSetReportsWhetherAppEnvWasProvided(t *testing.T) {
	base := map[string]string{"DATABASE_URL": "postgres://u:p@host/db", "SUPABASE_URL": "https://abc.supabase.co"}
	cfg, err := Load(envFrom(base))
	if err != nil || cfg.EnvSet || cfg.Env != "development" {
		t.Fatalf("unset: %v %+v", err, cfg.EnvSet)
	}
	base["APP_ENV"] = "staging"
	cfg, err = Load(envFrom(base))
	if err != nil || !cfg.EnvSet || cfg.Env != "staging" {
		t.Fatalf("set: %v %+v", err, cfg.EnvSet)
	}
}

func TestShortFakeProviderSecretIsRejectedWithoutEchoingIt(t *testing.T) {
	const secret = "short-secret"
	_, err := Load(envFrom(map[string]string{
		"DATABASE_URL":                 "postgres://u:p@host/db",
		"SUPABASE_URL":                 "https://abc.supabase.co",
		"FAKE_PROVIDER_WEBHOOK_SECRET": secret,
	}))
	if err == nil || !strings.Contains(err.Error(), "FAKE_PROVIDER_WEBHOOK_SECRET") || strings.Contains(err.Error(), secret) {
		t.Fatalf("a short secret must be rejected by name only: %v", err)
	}
}
