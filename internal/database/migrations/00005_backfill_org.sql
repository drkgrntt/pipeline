-- +goose Up
-- Step 2 of 3: put everything that exists today into one org, and make every
-- existing user an owner of it. A database with no users and no data (a new
-- install, a test) gets no org; createorg makes one.
-- +goose StatementBegin
DO $$
DECLARE
    first_org uuid;
BEGIN
    IF EXISTS (SELECT 1 FROM users)
       OR EXISTS (SELECT 1 FROM companies)
       OR EXISTS (SELECT 1 FROM contacts)
       OR EXISTS (SELECT 1 FROM leads)
       OR EXISTS (SELECT 1 FROM api_tokens)
       OR EXISTS (SELECT 1 FROM reminders)
       OR EXISTS (SELECT 1 FROM activities)
       OR EXISTS (SELECT 1 FROM sessions) THEN
        INSERT INTO orgs (name) VALUES ('Personal') RETURNING id INTO first_org;
        INSERT INTO memberships (user_id, org_id, role)
            SELECT id, first_org, 'owner' FROM users;
        UPDATE companies SET org_id = first_org;
        UPDATE contacts SET org_id = first_org;
        UPDATE leads SET org_id = first_org;
        UPDATE reminders SET org_id = first_org;
        UPDATE activities SET org_id = first_org;
        UPDATE api_tokens SET org_id = first_org;
        UPDATE sessions SET org_id = first_org;
    END IF;
END $$;
-- +goose StatementEnd

-- +goose Down
-- Undoing the backfill is dropping the columns in 00004; only the rows made
-- here need to go, and they go with their tables.
SELECT 1;
