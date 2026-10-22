-- migrations/00004_jobs_provider.sql
-- +goose Up
CREATE TABLE jobs (
    id               uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    type             text NOT NULL CHECK (char_length(type) BETWEEN 1 AND 60),
    payload          jsonb NOT NULL,
    status           text NOT NULL DEFAULT 'queued'
        CHECK (status IN ('queued', 'running', 'done', 'failed', 'dead')),
    attempts         integer NOT NULL DEFAULT 0 CHECK (attempts >= 0),
    max_attempts     integer NOT NULL CHECK (max_attempts >= 1),
    idempotency_key  text NOT NULL UNIQUE CHECK (char_length(idempotency_key) BETWEEN 1 AND 200),
    run_at           timestamptz NOT NULL DEFAULT now(),
    locked_by        text,
    locked_at        timestamptz,
    lease_expires_at timestamptz,
    last_error       text,
    created_at       timestamptz NOT NULL DEFAULT now(),
    updated_at       timestamptz NOT NULL DEFAULT now(),
    completed_at     timestamptz
);
CREATE INDEX jobs_claim_idx ON jobs (run_at) WHERE status = 'queued';
CREATE INDEX jobs_lease_idx ON jobs (lease_expires_at) WHERE status = 'running';

CREATE TABLE provider_connections (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    business_id  uuid NOT NULL,
    account_id   uuid NOT NULL,
    provider     text NOT NULL CHECK (provider ~ '^[a-z][a-z0-9_]{1,31}$'),
    external_ref text NOT NULL CHECK (char_length(external_ref) BETWEEN 1 AND 200),
    cursor       text NOT NULL DEFAULT '' CHECK (char_length(cursor) <= 500),
    status       text NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'disabled')),
    created_by   uuid NOT NULL,
    created_at   timestamptz NOT NULL DEFAULT now(),
    updated_at   timestamptz NOT NULL DEFAULT now(),
    deleted_at   timestamptz,
    FOREIGN KEY (account_id, business_id) REFERENCES financial_accounts (id, business_id),
    UNIQUE (id, business_id)
);
CREATE INDEX provider_connections_business_idx ON provider_connections (business_id) WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX provider_connections_ref_idx
    ON provider_connections (business_id, provider, external_ref) WHERE deleted_at IS NULL;

ALTER TABLE transactions DROP CONSTRAINT transactions_source_check;
ALTER TABLE transactions ADD CONSTRAINT transactions_source_check CHECK (source IN ('csv', 'provider'));

-- +goose Down
-- Dev only: restoring the narrower source check fails if provider rows exist.
ALTER TABLE transactions DROP CONSTRAINT transactions_source_check;
ALTER TABLE transactions ADD CONSTRAINT transactions_source_check CHECK (source IN ('csv'));
DROP TABLE provider_connections;
DROP TABLE jobs;
