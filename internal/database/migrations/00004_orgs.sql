-- +goose Up
-- Step 1 of 3 for multi-tenancy: new tables and nullable org_id columns.
-- Additive only, so nothing that runs today can break on it.
CREATE TABLE orgs (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    name text NOT NULL CHECK (name <> ''),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE memberships (
    user_id uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    org_id uuid NOT NULL REFERENCES orgs (id) ON DELETE CASCADE,
    role text NOT NULL CHECK (role IN ('owner', 'member')),
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, org_id)
);
CREATE INDEX memberships_org_id_idx ON memberships (org_id);

ALTER TABLE companies ADD COLUMN org_id uuid REFERENCES orgs (id);
ALTER TABLE contacts ADD COLUMN org_id uuid REFERENCES orgs (id);
ALTER TABLE leads ADD COLUMN org_id uuid REFERENCES orgs (id);
ALTER TABLE reminders ADD COLUMN org_id uuid REFERENCES orgs (id);
ALTER TABLE activities ADD COLUMN org_id uuid REFERENCES orgs (id);
ALTER TABLE api_tokens ADD COLUMN org_id uuid REFERENCES orgs (id);
-- For a session, the org it is currently working in.
ALTER TABLE sessions ADD COLUMN org_id uuid REFERENCES orgs (id) ON DELETE CASCADE;

-- +goose Down
ALTER TABLE sessions DROP COLUMN org_id;
ALTER TABLE api_tokens DROP COLUMN org_id;
ALTER TABLE activities DROP COLUMN org_id;
ALTER TABLE reminders DROP COLUMN org_id;
ALTER TABLE leads DROP COLUMN org_id;
ALTER TABLE contacts DROP COLUMN org_id;
ALTER TABLE companies DROP COLUMN org_id;
DROP TABLE memberships;
DROP TABLE orgs;
