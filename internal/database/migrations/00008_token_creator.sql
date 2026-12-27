-- +goose Up
-- Who made each API token, so removing a member can revoke what they made.
-- Nullable: tokens made before this have no known creator and stay NULL, and a
-- deleted account leaves its tokens in place (SET NULL), not revoked. The index
-- starts with org_id (tenancy rule 8) and serves the revoke-on-removal update.
ALTER TABLE api_tokens ADD COLUMN created_by_user_id uuid REFERENCES users (id) ON DELETE SET NULL;
CREATE INDEX api_tokens_org_creator_idx ON api_tokens (org_id, created_by_user_id);

-- +goose Down
DROP INDEX api_tokens_org_creator_idx;
ALTER TABLE api_tokens DROP COLUMN created_by_user_id;
