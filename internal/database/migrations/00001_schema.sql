-- +goose Up
CREATE TABLE users (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    email text NOT NULL,
    password_hash text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX users_email_key ON users (lower(email));

CREATE TABLE sessions (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    token_hash text NOT NULL UNIQUE,
    previous_token_hash text,
    previous_valid_until timestamptz,
    rotated_at timestamptz NOT NULL,
    expires_at timestamptz NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX sessions_previous_token_hash_idx ON sessions (previous_token_hash);

CREATE TABLE companies (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    name text NOT NULL CHECK (name <> ''),
    website text NOT NULL DEFAULT '',
    ledger_client_id uuid,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE contacts (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id uuid REFERENCES companies (id),
    name text NOT NULL CHECK (name <> ''),
    email text NOT NULL DEFAULT '',
    phone text NOT NULL DEFAULT '',
    ledger_client_id uuid,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX contacts_company_id_idx ON contacts (company_id);

CREATE TABLE leads (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id uuid REFERENCES companies (id),
    contact_id uuid REFERENCES contacts (id),
    title text NOT NULL CHECK (title <> ''),
    stage text NOT NULL DEFAULT 'new'
        CHECK (stage IN ('new', 'contacted', 'qualified', 'proposal', 'won', 'lost')),
    value_cents bigint CHECK (value_cents >= 0),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CHECK (company_id IS NOT NULL OR contact_id IS NOT NULL)
);
CREATE INDEX leads_company_id_idx ON leads (company_id);
CREATE INDEX leads_contact_id_idx ON leads (contact_id);

CREATE TABLE reminders (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    lead_id uuid REFERENCES leads (id),
    contact_id uuid REFERENCES contacts (id),
    company_id uuid REFERENCES companies (id),
    due_on date NOT NULL,
    note text NOT NULL CHECK (note <> ''),
    done_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX reminders_open_due_idx ON reminders (due_on) WHERE done_at IS NULL;
CREATE INDEX reminders_lead_id_idx ON reminders (lead_id);
CREATE INDEX reminders_contact_id_idx ON reminders (contact_id);
CREATE INDEX reminders_company_id_idx ON reminders (company_id);

CREATE TABLE activities (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    lead_id uuid REFERENCES leads (id),
    contact_id uuid REFERENCES contacts (id),
    company_id uuid REFERENCES companies (id),
    kind text NOT NULL CHECK (kind IN ('note', 'stage_change')),
    body text NOT NULL CHECK (body <> ''),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CHECK (num_nonnulls(lead_id, contact_id, company_id) >= 1)
);
CREATE INDEX activities_lead_id_idx ON activities (lead_id);
CREATE INDEX activities_contact_id_idx ON activities (contact_id);
CREATE INDEX activities_company_id_idx ON activities (company_id);

-- +goose Down
DROP TABLE activities, reminders, leads, contacts, companies, sessions, users;
