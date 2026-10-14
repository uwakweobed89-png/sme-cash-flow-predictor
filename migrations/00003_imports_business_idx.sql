-- migrations/00003_imports_business_idx.sql
-- +goose Up
CREATE INDEX imports_business_idx ON imports (business_id, created_at DESC);

-- +goose Down
DROP INDEX imports_business_idx;
