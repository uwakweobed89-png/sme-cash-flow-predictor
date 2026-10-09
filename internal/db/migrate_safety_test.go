package db

import (
	"context"
	"net"
	"strings"
	"testing"
	"time"
)

const fakePassword = "s3cr3t-pass-9f2"

func TestMigrateAndValidateNeverEchoDSN(t *testing.T) {
	cases := map[string]string{
		"malformed port":     "postgres://user:" + fakePassword + "@host:notaport/db",
		"connection refused": "postgres://user:" + fakePassword + "@127.0.0.1:1/db?sslmode=disable",
	}
	for name, dsn := range cases {
		t.Run(name, func(t *testing.T) {
			errs := []error{Migrate(context.Background(), dsn), ValidateURL(dsn)}
			if errs[0] == nil {
				t.Fatal("Migrate should fail")
			}
			for _, err := range errs {
				if err != nil && strings.Contains(err.Error(), fakePassword) {
					t.Fatalf("error leaks the password: %v", err)
				}
			}
		})
	}
}

func TestValidateURLAcceptsGoodURL(t *testing.T) {
	if err := ValidateURL("postgres://u:p@host/db?sslmode=require"); err != nil {
		t.Fatal(err)
	}
}

func TestMigrateHonoursTimeout(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	go func() { // accept and never answer, like a database stuck waking up
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			t.Cleanup(func() { _ = c.Close() })
		}
	}()
	old := migrateTimeout
	migrateTimeout = 300 * time.Millisecond
	t.Cleanup(func() { migrateTimeout = old })

	dsn := "postgres://user:" + fakePassword + "@" + ln.Addr().String() + "/db?sslmode=disable"
	start := time.Now()
	err = Migrate(context.Background(), dsn)
	if err == nil {
		t.Fatal("expected a timeout error")
	}
	if elapsed := time.Since(start); elapsed > 5*time.Second {
		t.Fatalf("Migrate took %s, timeout not honoured", elapsed)
	}
	if strings.Contains(err.Error(), fakePassword) {
		t.Fatalf("error leaks the password: %v", err)
	}
}
