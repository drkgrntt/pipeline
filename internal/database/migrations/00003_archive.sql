-- +goose Up
ALTER TABLE companies ADD COLUMN archived_at timestamptz;
ALTER TABLE contacts ADD COLUMN archived_at timestamptz;
ALTER TABLE leads ADD COLUMN archived_at timestamptz;

-- +goose Down
ALTER TABLE leads DROP COLUMN archived_at;
ALTER TABLE contacts DROP COLUMN archived_at;
ALTER TABLE companies DROP COLUMN archived_at;
