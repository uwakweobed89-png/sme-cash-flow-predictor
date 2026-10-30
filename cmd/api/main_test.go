package main

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/config"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/db"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/testdb"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/testutil"
)

const fakePassword = "s3cr3t-pass-9f2"

func jwksURL(t *testing.T) string {
	t.Helper()
	issuer := testutil.NewIssuer(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write(issuer.JWKS("k"))
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

// The real startup path must never surface the database password, in the returned
// error or in anything logged, for a malformed URL or an unreachable database.
func TestRunNeverLeaksDatabasePassword(t *testing.T) {
	supabase := jwksURL(t)
	cases := map[string]string{
		"malformed url":  "postgres://user:" + fakePassword + "@host:notaport/db",
		"unreachable db": "postgres://user:" + fakePassword + "@127.0.0.1:1/db?sslmode=disable",
	}
	for name, dsn := range cases {
		t.Run(name, func(t *testing.T) {
			var logs bytes.Buffer
			logger := slog.New(slog.NewJSONHandler(&logs, nil))
			env := map[string]string{"DATABASE_URL": dsn, "SUPABASE_URL": supabase, "PORT": "0"}
			err := run(context.Background(), logger, func(k string) string { return env[k] })
			if err == nil {
				t.Fatal("run should fail")
			}
			logger.Error("api stopped", "error", err.Error())
			if strings.Contains(err.Error(), fakePassword) || strings.Contains(logs.String(), fakePassword) {
				t.Fatalf("password leaked: err=%v logs=%s", err, logs.String())
			}
		})
	}
}

// Migrations must run on MIGRATE_DATABASE_URL, not DATABASE_URL: the pooled endpoint breaks them.
// DATABASE_URL points at a closed port, so run fails at the connect step only if the migration
// step already succeeded on the other URL.
func TestRunMigratesOnMigrateDatabaseURL(t *testing.T) {
	migrateDSN := testdb.Start(t)
	env := map[string]string{
		"DATABASE_URL":         "postgres://user:pw@127.0.0.1:1/db?sslmode=disable",
		"MIGRATE_DATABASE_URL": migrateDSN,
		"SUPABASE_URL":         jwksURL(t),
		"PORT":                 "0",
	}
	logger := slog.New(slog.NewJSONHandler(&bytes.Buffer{}, nil))
	err := run(context.Background(), logger, func(k string) string { return env[k] })
	if err == nil || !strings.Contains(err.Error(), "connect to database") {
		t.Fatalf("want a connect failure after migrations ran on the migrate url, got %v", err)
	}

	pool, poolErr := db.Connect(context.Background(), migrateDSN)
	if poolErr != nil {
		t.Fatal(poolErr)
	}
	defer pool.Close()
	var count int
	if err := pool.QueryRow(context.Background(), "SELECT count(*) FROM goose_db_version").Scan(&count); err != nil || count == 0 {
		t.Fatalf("migrations did not run on the migrate url: count=%d err=%v", count, err)
	}
}

func TestFakeProviderIsOnlyRegisteredOutsideProductionWithASecret(t *testing.T) {
	cases := []struct {
		env, secret string
		envSet      bool
		want        bool
	}{
		{"development", "s", true, true},
		{"staging", "s", true, true},
		{"production", "s", true, false},
		{"development", "", true, false},
		{"staging", "", true, false},
		{"development", "s", false, false}, // APP_ENV unset defaults to development but must not enable the mock
	}
	for _, c := range cases {
		reg := newRegistry(config.Config{Env: c.env, EnvSet: c.envSet, FakeProviderSecret: c.secret})
		if _, got := reg.Get("fake"); got != c.want {
			t.Errorf("env=%q set=%v secret set=%v: registered=%v, want %v", c.env, c.envSet, c.secret != "", got, c.want)
		}
	}
}
