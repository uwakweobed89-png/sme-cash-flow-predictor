-- migrations/00005_forecast_runs.sql
-- +goose Up
CREATE TABLE forecast_runs (
    id                   uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    business_id          uuid NOT NULL REFERENCES businesses (id),
    requested_by         uuid NOT NULL,
    model                text NOT NULL CHECK (char_length(model) BETWEEN 1 AND 60),
    as_of                date NOT NULL,
    horizon_days         integer NOT NULL CHECK (horizon_days BETWEEN 1 AND 90),
    history_days         integer NOT NULL CHECK (history_days >= 56),
    input_hash           text NOT NULL CHECK (input_hash ~ '^[0-9a-f]{64}$'),
    opening_balance_kobo bigint NOT NULL,
    created_at           timestamptz NOT NULL DEFAULT now(),
    UNIQUE (id, business_id),
    UNIQUE (business_id, model, horizon_days, input_hash, opening_balance_kobo)
);
CREATE INDEX forecast_runs_latest_idx ON forecast_runs (business_id, created_at DESC);

CREATE TABLE forecast_points (
    run_id               uuid NOT NULL,
    business_id          uuid NOT NULL,
    day                  date NOT NULL,
    net_kobo             bigint NOT NULL,
    balance_lower_kobo   bigint NOT NULL,
    balance_median_kobo  bigint NOT NULL,
    balance_upper_kobo   bigint NOT NULL,
    PRIMARY KEY (run_id, day),
    FOREIGN KEY (run_id, business_id) REFERENCES forecast_runs (id, business_id),
    CHECK (balance_lower_kobo <= balance_median_kobo AND balance_median_kobo <= balance_upper_kobo)
);

-- Runs and points are immutable snapshots: a forecast is never edited after the fact.
-- +goose StatementBegin
CREATE FUNCTION forecast_immutable() RETURNS trigger AS $$
BEGIN
    RAISE EXCEPTION '% is append-only', TG_TABLE_NAME;
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd

CREATE TRIGGER forecast_runs_no_change BEFORE UPDATE OR DELETE ON forecast_runs
    FOR EACH ROW EXECUTE FUNCTION forecast_immutable();
CREATE TRIGGER forecast_runs_no_truncate BEFORE TRUNCATE ON forecast_runs
    FOR EACH STATEMENT EXECUTE FUNCTION forecast_immutable();
CREATE TRIGGER forecast_points_no_change BEFORE UPDATE OR DELETE ON forecast_points
    FOR EACH ROW EXECUTE FUNCTION forecast_immutable();
CREATE TRIGGER forecast_points_no_truncate BEFORE TRUNCATE ON forecast_points
    FOR EACH STATEMENT EXECUTE FUNCTION forecast_immutable();

-- A run is sealed at commit: every point lies on a day after as_of and within horizon_days, the primary
-- key allows one point per day, and a deferred check demands exactly horizon_days points. Together they
-- leave no way to add, drop or move a point once the run exists.
-- +goose StatementBegin
CREATE FUNCTION forecast_point_in_range() RETURNS trigger AS $$
DECLARE
    run forecast_runs%ROWTYPE;
BEGIN
    SELECT * INTO run FROM forecast_runs WHERE id = NEW.run_id;
    IF NEW.day <= run.as_of OR NEW.day > run.as_of + run.horizon_days THEN
        RAISE EXCEPTION 'forecast point day % is outside the run horizon', NEW.day;
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd

CREATE TRIGGER forecast_points_in_range BEFORE INSERT ON forecast_points
    FOR EACH ROW EXECUTE FUNCTION forecast_point_in_range();

-- +goose StatementBegin
CREATE FUNCTION forecast_run_complete() RETURNS trigger AS $$
BEGIN
    IF (SELECT count(*) FROM forecast_points WHERE run_id = NEW.id) <> NEW.horizon_days THEN
        RAISE EXCEPTION 'forecast run % must have exactly % points', NEW.id, NEW.horizon_days;
    END IF;
    RETURN NULL;
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd

CREATE CONSTRAINT TRIGGER forecast_runs_complete AFTER INSERT ON forecast_runs
    DEFERRABLE INITIALLY DEFERRED
    FOR EACH ROW EXECUTE FUNCTION forecast_run_complete();

-- +goose Down
DROP TABLE forecast_points;
DROP TABLE forecast_runs;
DROP FUNCTION forecast_immutable();
DROP FUNCTION forecast_point_in_range();
DROP FUNCTION forecast_run_complete();
