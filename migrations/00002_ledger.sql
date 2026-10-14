-- migrations/00002_ledger.sql
-- +goose Up
CREATE TABLE financial_accounts (
    id                   uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    business_id          uuid NOT NULL REFERENCES businesses (id),
    name                 text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 80),
    kind                 text NOT NULL CHECK (kind IN ('bank', 'cash', 'wallet')),
    currency             char(3) NOT NULL DEFAULT 'NGN' CHECK (currency = 'NGN'),
    opening_balance_kobo bigint NOT NULL DEFAULT 0
        CHECK (opening_balance_kobo BETWEEN -10000000000000 AND 10000000000000),
    created_by           uuid NOT NULL,
    created_at           timestamptz NOT NULL DEFAULT now(),
    updated_at           timestamptz NOT NULL DEFAULT now(),
    deleted_at           timestamptz,
    UNIQUE (id, business_id)
);
CREATE UNIQUE INDEX financial_accounts_name_idx
    ON financial_accounts (business_id, lower(name)) WHERE deleted_at IS NULL;

CREATE TABLE imports (
    id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    business_id    uuid NOT NULL,
    account_id     uuid NOT NULL,
    uploaded_by    uuid NOT NULL,
    file_sha256    text NOT NULL CHECK (file_sha256 ~ '^[0-9a-f]{64}$'),
    byte_size      integer NOT NULL CHECK (byte_size >= 0),
    rows_total     integer NOT NULL DEFAULT 0 CHECK (rows_total >= 0),
    rows_inserted  integer NOT NULL DEFAULT 0 CHECK (rows_inserted >= 0),
    rows_duplicate integer NOT NULL DEFAULT 0 CHECK (rows_duplicate >= 0),
    created_at     timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (account_id, business_id) REFERENCES financial_accounts (id, business_id),
    UNIQUE (id, business_id)
);
CREATE INDEX imports_account_idx ON imports (account_id, created_at DESC);

CREATE TABLE transactions (
    id                  uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    business_id         uuid NOT NULL,
    account_id          uuid NOT NULL,
    source              text NOT NULL CHECK (source IN ('csv')),
    external_id         text NOT NULL CHECK (char_length(external_id) BETWEEN 1 AND 200),
    posted_on           date NOT NULL CHECK (posted_on >= DATE '2000-01-01'),
    amount_kobo         bigint NOT NULL
        CHECK (amount_kobo <> 0 AND amount_kobo BETWEEN -10000000000000 AND 10000000000000),
    currency            char(3) NOT NULL DEFAULT 'NGN' CHECK (currency = 'NGN'),
    narration           text NOT NULL CHECK (char_length(narration) <= 500),
    category            text NOT NULL CHECK (char_length(category) BETWEEN 1 AND 40),
    category_rule       text NOT NULL CHECK (char_length(category_rule) BETWEEN 1 AND 60),
    categorizer_version integer NOT NULL CHECK (categorizer_version >= 1),
    import_id           uuid,
    created_at          timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (account_id, business_id) REFERENCES financial_accounts (id, business_id),
    FOREIGN KEY (import_id, business_id) REFERENCES imports (id, business_id),
    UNIQUE (account_id, source, external_id)
);
CREATE INDEX transactions_listing_idx ON transactions (business_id, posted_on DESC, id DESC);
CREATE INDEX transactions_account_idx ON transactions (account_id);

-- +goose Down
DROP TABLE transactions;
DROP TABLE imports;
DROP TABLE financial_accounts;
