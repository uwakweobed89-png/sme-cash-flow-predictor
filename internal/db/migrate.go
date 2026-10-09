package db

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/uwakweobed89-png/sme-cash-flow-predictor/migrations"
)

// migrateTimeout bounds the whole migration so a database that is still waking up
// (Neon cold start) cannot hang boot forever.
var migrateTimeout = 60 * time.Second

var errMigrateConnect = errors.New("could not connect to the database to run migrations")

// ValidateURL checks the connection string without echoing it. Every code path that
// handles the database URL must go through this parser (or Connect), never wrap a
// driver error that may contain the input.
func ValidateURL(url string) error {
	if _, err := pgx.ParseConfig(url); err != nil {
		return errInvalidURL
	}
	return nil
}

// Migrate applies all pending migrations. Use a direct (non-pooled) connection string.
// Errors raised before the connection is established carry fixed text only.
func Migrate(ctx context.Context, dsn string) error {
	ctx, cancel := context.WithTimeout(ctx, migrateTimeout)
	defer cancel()

	cfg, err := pgx.ParseConfig(dsn)
	if err != nil {
		return errInvalidURL
	}
	sqlDB := stdlib.OpenDB(*cfg)
	defer sqlDB.Close()
	if err := sqlDB.PingContext(ctx); err != nil {
		return errMigrateConnect
	}

	goose.SetBaseFS(migrations.FS)
	if err := goose.SetDialect("postgres"); err != nil {
		return fmt.Errorf("set dialect: %w", err)
	}
	if err := goose.UpContext(ctx, sqlDB, "."); err != nil {
		return fmt.Errorf("apply migrations: %w", err)
	}
	return nil
}
