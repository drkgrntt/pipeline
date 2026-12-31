-- +goose Up
-- Who did what, the reminder's assignee, a company's phone and a lead's source.
-- All nullable, so older code still works and older rows stay unknown. Deleting
-- a user keeps their records (SET NULL).
ALTER TABLE activities ADD COLUMN created_by_user_id uuid REFERENCES users (id) ON DELETE SET NULL;
ALTER TABLE reminders ADD COLUMN created_by_user_id uuid REFERENCES users (id) ON DELETE SET NULL,
    ADD COLUMN assignee_user_id uuid REFERENCES users (id) ON DELETE SET NULL;
ALTER TABLE companies ADD COLUMN phone text,
    ADD COLUMN do_not_contact_by_user_id uuid REFERENCES users (id) ON DELETE SET NULL,
    ADD COLUMN do_not_contact_at timestamptz;
ALTER TABLE contacts ADD COLUMN do_not_contact_by_user_id uuid REFERENCES users (id) ON DELETE SET NULL,
    ADD COLUMN do_not_contact_at timestamptz;
ALTER TABLE leads ADD COLUMN source text;

CREATE INDEX activities_created_by_idx ON activities (created_by_user_id) WHERE created_by_user_id IS NOT NULL;
CREATE INDEX reminders_created_by_idx ON reminders (created_by_user_id) WHERE created_by_user_id IS NOT NULL;
CREATE INDEX reminders_assignee_idx ON reminders (assignee_user_id) WHERE assignee_user_id IS NOT NULL;
CREATE INDEX companies_dnc_by_idx ON companies (do_not_contact_by_user_id) WHERE do_not_contact_by_user_id IS NOT NULL;
CREATE INDEX contacts_dnc_by_idx ON contacts (do_not_contact_by_user_id) WHERE do_not_contact_by_user_id IS NOT NULL;

-- +goose Down
-- Dropping a column drops its index.
ALTER TABLE leads DROP COLUMN source;
ALTER TABLE contacts DROP COLUMN do_not_contact_at, DROP COLUMN do_not_contact_by_user_id;
ALTER TABLE companies DROP COLUMN do_not_contact_at, DROP COLUMN do_not_contact_by_user_id, DROP COLUMN phone;
ALTER TABLE reminders DROP COLUMN assignee_user_id, DROP COLUMN created_by_user_id;
ALTER TABLE activities DROP COLUMN created_by_user_id;
