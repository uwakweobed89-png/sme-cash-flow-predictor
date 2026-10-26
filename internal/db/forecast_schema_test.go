// internal/db/forecast_schema_test.go
package db

import "testing"

func TestMigration00005ForecastTablesAreImmutableAndChecked(t *testing.T) {
	pool, ctx := migratedPool(t)
	biz := seedBusiness(t, pool, ctx)
	// A run is sealed at commit, so the run and its one point (horizon 1) go in together.
	insertRun := func(lower, median, upper int64) error {
		tx, err := pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback(ctx) //nolint:errcheck // rollback after a failed or finished commit is a no-op
		var run string
		if err := tx.QueryRow(ctx, `
			INSERT INTO forecast_runs (business_id, requested_by, model, model_params, as_of, horizon_days, history_days, input_hash, opening_balance_kobo)
			VALUES ($1, gen_random_uuid(), 'm', '', '2026-01-31', 1, 56, repeat('a', 64), 0) RETURNING id`, biz).Scan(&run); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO forecast_points (run_id, business_id, day, net_kobo, balance_lower_kobo, balance_median_kobo, balance_upper_kobo)
			VALUES ($1, $2, '2026-02-01', 0, $3, $4, $5)`, run, biz, lower, median, upper); err != nil {
			return err
		}
		return tx.Commit(ctx)
	}
	if err := insertRun(5, 1, 9); err == nil {
		t.Fatal("a point whose band is out of order must be rejected")
	}
	if err := insertRun(1, 5, 9); err != nil {
		t.Fatal(err)
	}
	for name, stmt := range map[string]string{
		"update run":      `UPDATE forecast_runs SET horizon_days = 31`,
		"delete run":      `DELETE FROM forecast_runs`,
		"truncate run":    `TRUNCATE forecast_runs CASCADE`,
		"update point":    `UPDATE forecast_points SET net_kobo = 1`,
		"delete point":    `DELETE FROM forecast_points`,
		"truncate points": `TRUNCATE forecast_points`,
	} {
		if _, err := pool.Exec(ctx, stmt); err == nil {
			t.Errorf("%s must be rejected", name)
		}
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO forecast_runs (business_id, requested_by, model, model_params, as_of, horizon_days, history_days, input_hash, opening_balance_kobo)
		VALUES ($1, gen_random_uuid(), 'm', '', '2026-01-31', 1, 55, repeat('a', 64), 0)`, biz); err == nil {
		t.Error("a run with under 56 days of history must be rejected")
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO forecast_runs (business_id, requested_by, model, model_params, as_of, horizon_days, history_days, input_hash, opening_balance_kobo)
		VALUES ($1, gen_random_uuid(), 'm', '', '2026-01-31', 1, 56, repeat('a', 64), 0)`, biz); err == nil {
		t.Error("the same inputs must not create a second run")
	}
}
