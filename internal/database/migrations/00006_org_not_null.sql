-- +goose Up
-- Step 3 of 3: org_id is required from now on, and the indexes the list and
-- reminder queries use lead with it. The app that ships with this migration
-- always writes org_id; an older build would fail on insert, so the migration
-- and the new build go out together (migrations run on startup).
ALTER TABLE companies ALTER COLUMN org_id SET NOT NULL;
ALTER TABLE contacts ALTER COLUMN org_id SET NOT NULL;
ALTER TABLE leads ALTER COLUMN org_id SET NOT NULL;
ALTER TABLE reminders ALTER COLUMN org_id SET NOT NULL;
ALTER TABLE activities ALTER COLUMN org_id SET NOT NULL;
ALTER TABLE api_tokens ALTER COLUMN org_id SET NOT NULL;
ALTER TABLE sessions ALTER COLUMN org_id SET NOT NULL;

CREATE INDEX companies_org_id_idx ON companies (org_id);
CREATE INDEX contacts_org_id_idx ON contacts (org_id);
CREATE INDEX leads_org_stage_idx ON leads (org_id, stage);
CREATE INDEX activities_org_id_idx ON activities (org_id);
CREATE INDEX api_tokens_org_id_idx ON api_tokens (org_id);
CREATE INDEX sessions_org_id_idx ON sessions (org_id);
DROP INDEX reminders_open_due_idx;
CREATE INDEX reminders_open_due_idx ON reminders (org_id, due_on) WHERE done_at IS NULL;

-- +goose Down
-- Going back merges every org's rows into one dataset and drops the orgs. That
-- is only safe while there is one org, so refuse otherwise.
-- +goose StatementBegin
DO $$
BEGIN
    IF to_regclass('orgs') IS NOT NULL AND (SELECT count(*) FROM orgs) > 1 THEN
        RAISE EXCEPTION 'cannot roll back: % orgs exist and their data would be merged', (SELECT count(*) FROM orgs);
    END IF;
END $$;
-- +goose StatementEnd

DROP INDEX reminders_open_due_idx;
CREATE INDEX reminders_open_due_idx ON reminders (due_on) WHERE done_at IS NULL;
DROP INDEX sessions_org_id_idx, api_tokens_org_id_idx, activities_org_id_idx,
    leads_org_stage_idx, contacts_org_id_idx, companies_org_id_idx;
ALTER TABLE sessions ALTER COLUMN org_id DROP NOT NULL;
ALTER TABLE api_tokens ALTER COLUMN org_id DROP NOT NULL;
ALTER TABLE activities ALTER COLUMN org_id DROP NOT NULL;
ALTER TABLE reminders ALTER COLUMN org_id DROP NOT NULL;
ALTER TABLE leads ALTER COLUMN org_id DROP NOT NULL;
ALTER TABLE contacts ALTER COLUMN org_id DROP NOT NULL;
ALTER TABLE companies ALTER COLUMN org_id DROP NOT NULL;
