-- +goose Up
ALTER TABLE companies ADD COLUMN do_not_contact boolean NOT NULL DEFAULT false;
ALTER TABLE contacts ADD COLUMN do_not_contact boolean NOT NULL DEFAULT false;

-- +goose Down
ALTER TABLE contacts DROP COLUMN do_not_contact;
ALTER TABLE companies DROP COLUMN do_not_contact;
