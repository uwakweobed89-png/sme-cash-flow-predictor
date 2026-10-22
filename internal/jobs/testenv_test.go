// internal/jobs/testenv_test.go
package jobs_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/db"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/jobs"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/testdb"
)

type env struct {
	pool *pgxpool.Pool
	q    *jobs.Queue
	ctx  context.Context
	now  time.Time
}

// newEnv returns a migrated database and a queue whose clock only moves when the test advances it.
func newEnv(t *testing.T) *env {
	t.Helper()
	dsn := testdb.Start(t)
	ctx := context.Background()
	if err := db.Migrate(ctx, dsn); err != nil {
		t.Fatal(err)
	}
	pool, err := db.Connect(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	e := &env{pool: pool, ctx: ctx, now: time.Now().UTC().Truncate(time.Microsecond)}
	e.q = jobs.NewQueue(pool).WithClock(func() time.Time { return e.now })
	return e
}

func (e *env) enqueue(t *testing.T, key string, maxAttempts int) (id uuid.UUID, created bool) {
	t.Helper()
	err := db.WithTx(e.ctx, e.pool, func(tx pgx.Tx) error {
		var err error
		id, created, err = e.q.Enqueue(e.ctx, tx, "sync_provider", []byte(`{"k":"`+key+`"}`), key, maxAttempts)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return id, created
}

func (e *env) row(t *testing.T, id uuid.UUID) (status string, attempts int, lastError *string, runAt time.Time) {
	t.Helper()
	if err := e.pool.QueryRow(e.ctx, `SELECT status, attempts, last_error, run_at FROM jobs WHERE id = $1`, id).
		Scan(&status, &attempts, &lastError, &runAt); err != nil {
		t.Fatal(err)
	}
	return
}
