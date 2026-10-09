-- +goose Up
CREATE TABLE businesses (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    name        text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 120),
    currency    char(3) NOT NULL DEFAULT 'NGN' CHECK (currency = 'NGN'),
    created_by  uuid NOT NULL,
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now(),
    deleted_at  timestamptz
);

CREATE TABLE memberships (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id     uuid NOT NULL,
    business_id uuid NOT NULL REFERENCES businesses (id),
    role        text NOT NULL CHECK (role IN ('owner', 'admin', 'accountant', 'viewer')),
    created_at  timestamptz NOT NULL DEFAULT now(),
    UNIQUE (user_id, business_id)
);
CREATE INDEX memberships_business_idx ON memberships (business_id);

CREATE TABLE audit_events (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    business_id  uuid,
    user_id      uuid,
    entity_type  text NOT NULL,
    entity_id    text,
    action       text NOT NULL,
    result       text NOT NULL CHECK (result IN ('allowed', 'denied')),
    before_state jsonb,
    after_state  jsonb,
    request_id   text NOT NULL,
    created_at   timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX audit_events_business_idx ON audit_events (business_id, created_at DESC);

-- +goose StatementBegin
CREATE FUNCTION audit_events_immutable() RETURNS trigger AS $$
BEGIN
    RAISE EXCEPTION 'audit_events is append-only';
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd

CREATE TRIGGER audit_events_no_row_change
    BEFORE UPDATE OR DELETE ON audit_events
    FOR EACH ROW EXECUTE FUNCTION audit_events_immutable();

CREATE TRIGGER audit_events_no_truncate
    BEFORE TRUNCATE ON audit_events
    FOR EACH STATEMENT EXECUTE FUNCTION audit_events_immutable();

-- +goose Down
DROP TRIGGER audit_events_no_truncate ON audit_events;
DROP TRIGGER audit_events_no_row_change ON audit_events;
DROP FUNCTION audit_events_immutable();
DROP TABLE audit_events;
DROP TABLE memberships;
DROP TABLE businesses;
