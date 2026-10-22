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

func TestFakeProviderIsOnlyRegisteredOutsideProductionWithASecret(t *testing.T) {
	cases := []struct {
		env, secret string
		want        bool
	}{
		{"development", "s", true},
		{"staging", "s", true},
		{"production", "s", false},
		{"development", "", false},
		{"staging", "", false},
	}
	for _, c := range cases {
		reg := newRegistry(config.Config{Env: c.env, FakeProviderSecret: c.secret})
		if _, got := reg.Get("fake"); got != c.want {
			t.Errorf("env=%q secret set=%v: registered=%v, want %v", c.env, c.secret != "", got, c.want)
		}
	}
}
