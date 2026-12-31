-- Gives the demo account a fresh set of made-up data, dated around today.
-- Safe to run as often as you like: it only deletes rows belonging to the demo
-- account, and it runs in one transaction. scripts/demo-reset.sh runs it.

BEGIN;

INSERT INTO orgs (id, name) VALUES ('de300000-0000-4000-8000-000000000001', 'Demo')
    ON CONFLICT (id) DO NOTHING;
INSERT INTO users (id, email, password_hash)
    VALUES ('de300000-0000-4000-8000-000000000002', 'demo@example.com', '!')
    ON CONFLICT (id) DO NOTHING;
INSERT INTO memberships (user_id, org_id, role)
    VALUES ('de300000-0000-4000-8000-000000000002', 'de300000-0000-4000-8000-000000000001', 'member')
    ON CONFLICT (user_id, org_id) DO UPDATE SET role = 'member';
-- A second made-up person, so the demo shows who did what. Nobody can log in as
-- them: '!' is not a password hash.
INSERT INTO users (id, email, password_hash)
    VALUES ('de300000-0000-4000-8000-000000000003', 'alex@example.com', '!')
    ON CONFLICT (id) DO NOTHING;
INSERT INTO memberships (user_id, org_id, role)
    VALUES ('de300000-0000-4000-8000-000000000003', 'de300000-0000-4000-8000-000000000001', 'member')
    ON CONFLICT (user_id, org_id) DO UPDATE SET role = 'member';

CREATE TEMP TABLE demo ON COMMIT DROP AS
    SELECT 'de300000-0000-4000-8000-000000000001'::uuid AS org,
           'de300000-0000-4000-8000-000000000002'::uuid AS usr,
           'de300000-0000-4000-8000-000000000003'::uuid AS mate;

DELETE FROM activities WHERE org_id = (SELECT org FROM demo);
DELETE FROM reminders  WHERE org_id = (SELECT org FROM demo);
DELETE FROM leads      WHERE org_id = (SELECT org FROM demo);
DELETE FROM contacts   WHERE org_id = (SELECT org FROM demo);
DELETE FROM companies  WHERE org_id = (SELECT org FROM demo);
DELETE FROM api_tokens WHERE org_id = (SELECT org FROM demo);

INSERT INTO companies (org_id, name, website, phone, do_not_contact, do_not_contact_by_user_id, do_not_contact_at)
SELECT demo.org, v.name, v.website, v.phone, v.dnc,
       CASE WHEN v.dnc THEN demo.mate END, CASE WHEN v.dnc THEN now() - interval '12 days' END
FROM demo, (VALUES
    ('Harbor & Pine Bakery',     'https://example.com/harborpine', '555-0201', false),
    ('Copperline Dental',        'https://example.com/copperline', '555-0202', false),
    ('Fieldstone Landscaping',   'https://example.com/fieldstone', '555-0203', false),
    ('Meadowlark Music School',  'https://example.com/meadowlark', '',         false),
    ('Juniper Freight',          '',                               '555-0205', false),
    ('Oakridge Animal Clinic',   'https://example.com/oakridge',   '',         false),
    ('Lumen Photography',        '',                               '555-0207', true)
) v(name, website, phone, dnc);

INSERT INTO contacts (org_id, company_id, name, email, phone, do_not_contact)
SELECT c.org_id, c.id, v.name, v.email, v.phone, c.do_not_contact FROM (VALUES
    ('Harbor & Pine Bakery',    'Nora Bell',   'nora@example.com',   '555-0101'),
    ('Copperline Dental',       'Dana Ortiz',  'dana@example.com',   '555-0102'),
    ('Fieldstone Landscaping',  'Marcus Hale', 'marcus@example.com', '555-0103'),
    ('Meadowlark Music School', 'Priya Raman', 'priya@example.com',  ''),
    ('Juniper Freight',         'Theo Marsh',  'theo@example.com',   '555-0105'),
    ('Oakridge Animal Clinic',  'Sam Rivera',  'sam@example.com',    '555-0106'),
    ('Lumen Photography',       'Lee Tran',    'lee@example.com',    '')
) v(company, name, email, phone)
JOIN companies c ON c.name = v.company AND c.org_id = (SELECT org FROM demo);

INSERT INTO leads (org_id, company_id, contact_id, title, stage, value_cents, source, created_at, updated_at)
SELECT c.org_id, c.company_id, c.id, v.title, v.stage, v.dollars * 100, v.source,
       now() - (v.age + 10) * interval '1 day', now() - v.age * interval '1 day'
FROM (VALUES
    ('Nora Bell',   'Online ordering for pickup',     'proposal',  4800,  2, 'referral'),
    ('Dana Ortiz',  'Appointment reminder texts',     'qualified', 3200,  4, 'ad: SAL'),
    ('Marcus Hale', 'Quote request form and website', 'contacted', 2600, 19, 'website'),
    ('Priya Raman', 'Lesson scheduling',              'new',       5400,  1, 'referral'),
    ('Theo Marsh',  'Driver check-in app',            'qualified', 9500, 27, 'cold call'),
    ('Sam Rivera',  'Website refresh',                'won',       3000,  8, 'ad: SAL'),
    ('Nora Bell',   'Holiday order page',             'won',       1200, 45, 'referral'),
    ('Lee Tran',    'Client photo gallery',           'lost',      1800, 30, 'website'),
    ('Sam Rivera',  'Patient intake forms',           'new',       2200,  0, '')
) v(contact, title, stage, dollars, age, source)
JOIN contacts c ON c.name = v.contact AND c.org_id = (SELECT org FROM demo);

INSERT INTO reminders (org_id, lead_id, due_on, note, done_at, created_by_user_id, assignee_user_id)
SELECT l.org_id, l.id, CURRENT_DATE + v.days, v.note, CASE WHEN v.done THEN now() - interval '3 days' END,
       (SELECT usr FROM demo), CASE WHEN v.mine THEN (SELECT usr FROM demo) ELSE (SELECT mate FROM demo) END
FROM (VALUES
    ('Quote request form and website', -5, 'Follow up on the sample pages', false, true),
    ('Online ordering for pickup',      0, 'Call Nora about the proposal',  false, true),
    ('Appointment reminder texts',      2, 'Send two pricing options',      false, false),
    ('Lesson scheduling',               6, 'Set up a discovery call',       false, false),
    ('Website refresh',                -3, 'Send the first invoice',        true, true)
) v(lead, days, note, done, mine)
JOIN leads l ON l.title = v.lead AND l.org_id = (SELECT org FROM demo);

INSERT INTO activities (org_id, lead_id, kind, body, created_at, created_by_user_id)
SELECT l.org_id, l.id, v.kind, v.body, now() - v.age * interval '1 day',
       CASE WHEN v.age < 5 THEN (SELECT usr FROM demo) ELSE (SELECT mate FROM demo) END
FROM (VALUES
    ('Online ordering for pickup',     'note',         'Friday pickups are the pain point. Orders come in by phone and get lost.', 9),
    ('Online ordering for pickup',     'stage_change', 'Qualified to Proposal', 2),
    ('Appointment reminder texts',     'note',         'About eight no-shows a week. Wants texts the day before.', 4),
    ('Quote request form and website', 'note',         'Sent three sample pages.', 19),
    ('Driver check-in app',            'note',         'Waiting on their operations lead.', 27),
    ('Website refresh',                'stage_change', 'Proposal to Won', 8)
) v(lead, kind, body, age)
JOIN leads l ON l.title = v.lead AND l.org_id = (SELECT org FROM demo);

COMMIT;
