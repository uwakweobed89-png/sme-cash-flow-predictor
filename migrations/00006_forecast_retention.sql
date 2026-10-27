-- migrations/00006_forecast_retention.sql
-- +goose Up
-- Retention for forecast runs. Kept apart from 00005 so a database that already ran 00005 gets it too.

-- Prune and the superseded-run lookup both filter by business, so both need an index that starts there.
CREATE INDEX forecast_points_business_run_idx ON forecast_points (business_id, run_id);
CREATE INDEX forecast_runs_horizon_idx ON forecast_runs (business_id, horizon_days, as_of DESC, created_at DESC, id DESC);

-- A run may be pruned once it is more than 30 days old and a newer run exists for the same business and
-- horizon, so the latest run for each horizon is never prunable. This is the only retention rule.
-- +goose StatementBegin
CREATE FUNCTION forecast_run_prunable(run uuid) RETURNS boolean AS $$
    SELECT EXISTS (
        SELECT 1 FROM forecast_runs r
        WHERE r.id = run
          AND r.created_at < now() - interval '30 days'
          AND EXISTS (SELECT 1 FROM forecast_runs n
                      WHERE n.business_id = r.business_id AND n.horizon_days = r.horizon_days
                        AND (n.as_of, n.created_at, n.id) > (r.as_of, r.created_at, r.id)));
$$ LANGUAGE sql STABLE;
-- +goose StatementEnd

-- Rows never change. They may be deleted in two cases only, each enforced here and not in the caller:
-- while purge_forecasts runs for a business that is already soft-deleted (erasure), and while
-- prune_forecasts runs for a run that forecast_run_prunable allows (retention).
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION forecast_guard_change() RETURNS trigger AS $$
DECLARE
    target_run uuid;
BEGIN
    IF TG_OP = 'DELETE' THEN
        IF current_setting('app.forecast_purge', true) = OLD.business_id::text
           AND EXISTS (SELECT 1 FROM businesses WHERE id = OLD.business_id AND deleted_at IS NOT NULL) THEN
            RETURN OLD;
        END IF;
        IF current_setting('app.forecast_prune', true) = OLD.business_id::text THEN
            IF TG_TABLE_NAME = 'forecast_runs' THEN
                target_run := OLD.id;
            ELSE
                target_run := OLD.run_id;
            END IF;
            IF forecast_run_prunable(target_run) THEN
                RETURN OLD;
            END IF;
        END IF;
    END IF;
    RAISE EXCEPTION '% is append-only', TG_TABLE_NAME;
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd

-- prune_forecasts removes the runs of one business that forecast_run_prunable allows, with their points,
-- and returns the number of runs removed. It picks the run ids once, from runs older than 30 days only, so
-- it never scans another business's points. The trigger re-checks every row, so a caller cannot widen it.
-- +goose StatementBegin
CREATE FUNCTION prune_forecasts(target uuid) RETURNS integer AS $$
DECLARE
    doomed uuid[];
    removed integer;
BEGIN
    SELECT array_agg(r.id) INTO doomed FROM forecast_runs r
    WHERE r.business_id = target AND r.created_at < now() - interval '30 days' AND forecast_run_prunable(r.id);
    IF doomed IS NULL THEN
        RETURN 0;
    END IF;
    PERFORM set_config('app.forecast_prune', target::text, true);
    DELETE FROM forecast_points WHERE business_id = target AND run_id = ANY (doomed);
    DELETE FROM forecast_runs WHERE business_id = target AND id = ANY (doomed);
    GET DIAGNOSTICS removed = ROW_COUNT;
    PERFORM set_config('app.forecast_prune', '', true);
    RETURN removed;
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd

-- +goose Down
DROP FUNCTION prune_forecasts(uuid);
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION forecast_guard_change() RETURNS trigger AS $$
BEGIN
    IF TG_OP = 'DELETE'
       AND current_setting('app.forecast_purge', true) = OLD.business_id::text
       AND EXISTS (SELECT 1 FROM businesses WHERE id = OLD.business_id AND deleted_at IS NOT NULL) THEN
        RETURN OLD;
    END IF;
    RAISE EXCEPTION '% is append-only', TG_TABLE_NAME;
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd
DROP FUNCTION forecast_run_prunable(uuid);
DROP INDEX forecast_runs_horizon_idx;
DROP INDEX forecast_points_business_run_idx;
