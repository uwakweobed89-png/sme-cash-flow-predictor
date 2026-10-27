-- migrations/00007_alerts_reserve_demo.sql
-- +goose Up
-- The cash the owner wants to keep untouched, in kobo. Alerts compare the forecast band to this.
ALTER TABLE businesses
    ADD COLUMN operating_reserve_kobo bigint NOT NULL DEFAULT 0 CHECK (operating_reserve_kobo BETWEEN 0 AND 10000000000000),
    ADD COLUMN is_demo boolean NOT NULL DEFAULT false;

-- A user owns at most one live demo business, so seeding the demo twice cannot duplicate it.
CREATE UNIQUE INDEX businesses_one_demo_per_user_idx ON businesses (created_by) WHERE is_demo AND deleted_at IS NULL;

CREATE TABLE alerts (
    id               uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    business_id      uuid NOT NULL REFERENCES businesses (id),
    -- No foreign key on forecast_run_id: prune_forecasts deletes old runs and an alert must outlive them.
    forecast_run_id  uuid NOT NULL,
    kind             text NOT NULL CHECK (kind IN ('low_balance')),
    severity         text NOT NULL CHECK (severity IN ('warning', 'critical')),
    status           text NOT NULL CHECK (status IN ('open', 'acknowledged', 'resolved')),
    first_breach_day date NOT NULL,
    reserve_kobo     bigint NOT NULL,
    lower_kobo       bigint NOT NULL,
    median_kobo      bigint NOT NULL,
    acknowledged_by  uuid,
    acknowledged_at  timestamptz,
    resolved_at      timestamptz,
    created_at       timestamptz NOT NULL DEFAULT now(),
    updated_at       timestamptz NOT NULL DEFAULT now(),
    UNIQUE (id, business_id)
);

-- At most one unresolved alert per business and kind; resolving one lets the next breach raise a new alert.
CREATE UNIQUE INDEX alerts_one_active_idx ON alerts (business_id, kind) WHERE status <> 'resolved';
CREATE INDEX alerts_business_created_idx ON alerts (business_id, created_at DESC, id DESC);

-- +goose Down
DROP INDEX alerts_business_created_idx;
DROP INDEX alerts_one_active_idx;
DROP TABLE alerts;
DROP INDEX businesses_one_demo_per_user_idx;
ALTER TABLE businesses DROP COLUMN is_demo, DROP COLUMN operating_reserve_kobo;
