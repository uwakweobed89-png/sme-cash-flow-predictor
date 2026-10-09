package db

import (
	"context"
	"strings"
	"testing"

	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/testdb"
)

func TestConnectAndPing(t *testing.T) {
	dsn := testdb.Start(t)
	pool, err := Connect(context.Background(), dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	var one int
	if err := pool.QueryRow(context.Background(), "SELECT 1").Scan(&one); err != nil || one != 1 {
		t.Fatalf("select 1 failed: %v (got %d)", err, one)
	}
}

func TestConnectFailsFastOnBadURL(t *testing.T) {
	if _, err := Connect(context.Background(), "not a url"); err == nil {
		t.Fatal("expected an error for an invalid url")
	}
}

func TestConnectParseErrorDoesNotEchoPassword(t *testing.T) {
	// Invalid percent escape in the password makes ParseConfig fail.
	url := "postgres://user:FAKEPW%zz-secret@host/db"
	_, err := Connect(context.Background(), url)
	if err == nil {
		t.Fatal("expected an error")
	}
	if strings.Contains(err.Error(), "FAKEPW") || strings.Contains(err.Error(), "secret") {
		t.Fatalf("error leaks the password: %v", err)
	}
}
