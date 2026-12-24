-- +goose Up
-- A row may only point at a row of its own org (tenancy rule 5). The old
-- single-column foreign keys accept any org's id, so each is replaced by one that
-- includes org_id. A NULL reference is still allowed: the key is skipped when its
-- id column is NULL.
ALTER TABLE companies ADD CONSTRAINT companies_org_id_id_key UNIQUE (org_id, id);
ALTER TABLE contacts ADD CONSTRAINT contacts_org_id_id_key UNIQUE (org_id, id);
ALTER TABLE leads ADD CONSTRAINT leads_org_id_id_key UNIQUE (org_id, id);

ALTER TABLE contacts DROP CONSTRAINT contacts_company_id_fkey;
ALTER TABLE contacts ADD CONSTRAINT contacts_company_same_org
    FOREIGN KEY (org_id, company_id) REFERENCES companies (org_id, id);

ALTER TABLE leads DROP CONSTRAINT leads_company_id_fkey, DROP CONSTRAINT leads_contact_id_fkey;
ALTER TABLE leads ADD CONSTRAINT leads_company_same_org
    FOREIGN KEY (org_id, company_id) REFERENCES companies (org_id, id);
ALTER TABLE leads ADD CONSTRAINT leads_contact_same_org
    FOREIGN KEY (org_id, contact_id) REFERENCES contacts (org_id, id);

ALTER TABLE reminders DROP CONSTRAINT reminders_lead_id_fkey,
    DROP CONSTRAINT reminders_contact_id_fkey, DROP CONSTRAINT reminders_company_id_fkey;
ALTER TABLE reminders ADD CONSTRAINT reminders_lead_same_org
    FOREIGN KEY (org_id, lead_id) REFERENCES leads (org_id, id);
ALTER TABLE reminders ADD CONSTRAINT reminders_contact_same_org
    FOREIGN KEY (org_id, contact_id) REFERENCES contacts (org_id, id);
ALTER TABLE reminders ADD CONSTRAINT reminders_company_same_org
    FOREIGN KEY (org_id, company_id) REFERENCES companies (org_id, id);

ALTER TABLE activities DROP CONSTRAINT activities_lead_id_fkey,
    DROP CONSTRAINT activities_contact_id_fkey, DROP CONSTRAINT activities_company_id_fkey;
ALTER TABLE activities ADD CONSTRAINT activities_lead_same_org
    FOREIGN KEY (org_id, lead_id) REFERENCES leads (org_id, id);
ALTER TABLE activities ADD CONSTRAINT activities_contact_same_org
    FOREIGN KEY (org_id, contact_id) REFERENCES contacts (org_id, id);
ALTER TABLE activities ADD CONSTRAINT activities_company_same_org
    FOREIGN KEY (org_id, company_id) REFERENCES companies (org_id, id);

-- +goose Down
ALTER TABLE activities DROP CONSTRAINT activities_lead_same_org,
    DROP CONSTRAINT activities_contact_same_org, DROP CONSTRAINT activities_company_same_org;
ALTER TABLE activities ADD CONSTRAINT activities_lead_id_fkey FOREIGN KEY (lead_id) REFERENCES leads (id),
    ADD CONSTRAINT activities_contact_id_fkey FOREIGN KEY (contact_id) REFERENCES contacts (id),
    ADD CONSTRAINT activities_company_id_fkey FOREIGN KEY (company_id) REFERENCES companies (id);

ALTER TABLE reminders DROP CONSTRAINT reminders_lead_same_org,
    DROP CONSTRAINT reminders_contact_same_org, DROP CONSTRAINT reminders_company_same_org;
ALTER TABLE reminders ADD CONSTRAINT reminders_lead_id_fkey FOREIGN KEY (lead_id) REFERENCES leads (id),
    ADD CONSTRAINT reminders_contact_id_fkey FOREIGN KEY (contact_id) REFERENCES contacts (id),
    ADD CONSTRAINT reminders_company_id_fkey FOREIGN KEY (company_id) REFERENCES companies (id);

ALTER TABLE leads DROP CONSTRAINT leads_company_same_org, DROP CONSTRAINT leads_contact_same_org;
ALTER TABLE leads ADD CONSTRAINT leads_company_id_fkey FOREIGN KEY (company_id) REFERENCES companies (id),
    ADD CONSTRAINT leads_contact_id_fkey FOREIGN KEY (contact_id) REFERENCES contacts (id);

ALTER TABLE contacts DROP CONSTRAINT contacts_company_same_org;
ALTER TABLE contacts ADD CONSTRAINT contacts_company_id_fkey FOREIGN KEY (company_id) REFERENCES companies (id);

ALTER TABLE leads DROP CONSTRAINT leads_org_id_id_key;
ALTER TABLE contacts DROP CONSTRAINT contacts_org_id_id_key;
ALTER TABLE companies DROP CONSTRAINT companies_org_id_id_key;
