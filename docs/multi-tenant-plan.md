# Multi-tenant plan

Written 2026-12-22 on branch `multi-tenant`. Read-only survey; no code or
schema was changed. Counts come from the tree. Items marked UNVERIFIED need a
check before building. This app is much smaller than the ledger, so its plan is
shorter; the shared design choices live in the ledger's
`docs/multi-tenant-plan.md` and the two apps should make the same ones.

## Decisions and build status (updated 2026-12-24)

Decided by the owner: build multi-tenant; one `role` column (`owner`, `member`)
from day one; many orgs per user with a switcher in the top bar; separate logins
in pipeline and ledger; the tenancy rules below stay as written.

Built on this branch (not merged, not deployed):

- Migrations `00004` (tables, nullable `org_id`), `00005` (backfill into one
  "Personal" org with every existing user as owner), `00006` (`NOT NULL`,
  indexes), `00007` (composite foreign keys, so a row cannot point at another
  org's record). The plan said one migration; the skill for schema changes asks
  for the backfill to be its own step, and composite keys were pulled forward
  from "a second step" because the tests for them were cheap to write.
- `internal/orgctx` (fails closed), every domain query takes the org from it,
  sessions carry the current org, API tokens belong to one org.
- `createorg`, and `createuser` that only creates (`-join` and `-reset` are
  separate). A password reset signs that account out and leaves the org's API
  tokens; before, it revoked every token.
- Failed logins: 10 an hour per address and account, 100 per account from anywhere, no cap across accounts (was 50 across all).
- The last owner of an org cannot be demoted. Rolling back the migrations is refused once a second org exists.
- Members screen: built on branch `members-screen` (list, change role, remove; adding people stays `createuser`).
- Token creator: built on branch `token-creator` (migration 00008). Removing a member, by screen or `createuser -remove`, revokes the tokens they made in that org.
- Not built: row-level security, per-org settings.

## What is single-tenant today

- Any signed-in user sees every record. `cmd/createuser` makes a user by
  command; there is no signup (`DECISIONS.md`: "No multi-user").
- `api_tokens` (MCP bearer tokens) have only `can_write`, no owner.
- No scheduled job reads business data. `internal/server/jobs` holds only the
  backup (a whole-database dump).
- `companies.ledger_client_id` and `contacts.ledger_client_id` are plain uuids
  with no foreign key. They point at a client in the ledger. With orgs, the
  ledger id belongs to the matching ledger org; keep it unchecked but
  document that the two apps' orgs must line up.

## Tables that need an `org_id`

`companies`, `contacts`, `leads`, `reminders`, `activities`, `api_tokens`, plus
`sessions` (current org). New: `orgs`, `memberships (user_id, org_id, role)`.
`users` stays global. That is 6 owned tables and 46 SQL statements in about
4,200 lines, so this is small.

Constraints and indexes: nothing is unique across data rows today, so no
unique constraint needs changing. Add `org_id` as the first column of the
indexes used by listing queries (open reminders by due date, leads by stage).

## Places that need extra care

- `internal/links` builds `Where()` SQL for notes and reminders. Its doc says
  the zero `Ref` "matches every row". With orgs, a zero ref must still be
  scoped to the current org, and the subselect on `leads` (for a contact's
  leads) needs the org predicate too. This is the single spot where a missed
  filter would leak a whole org's notes.
- Archive and delete (migration `00003`, deployed 2026-12-22): each statement
  that archives, restores or deletes by id needs the org.
- Search and list pages across companies, contacts and leads.
- MCP tools (`internal/mcp`) and token lookup in `internal/server/mcp.go`:
  token carries the org, the middleware puts it in the context.
- Reminders due list on the home page: org-scoped.

## Design (same as the ledger plan)

1. Org in `context.Context`, fail closed when missing.
2. Explicit `org_id` in every query, plus a lint test that scans SQL string
   literals for owned tables.
3. Row-level security later, after explicit predicates are tested (pool and
   table-owner issues, see the ledger plan).
4. Session carries the org; MCP token belongs to one org; no public signup;
   `createuser --org` and a new `createorg` command.
5. Composite foreign keys (`(org_id, company_id)`) as a second step.

## Migration shape (new migration `00004`, reversible)

Create `orgs` and `memberships`; insert one org and a membership for each
existing user; add `org_id` to the six tables, backfill, `SET NOT NULL`, add
foreign keys and indexes; add `sessions.org_id`. Down reverses. Test both
directions on a restored backup and compare row counts.

## Test plan

- `internal/server/security_test.go` already holds auth tests; add a
  cross-tenant file beside it: org A cannot read, change, archive, restore or
  delete org B's company, contact, lead, reminder or note, through both the web
  routes and the MCP tools. Check the row is untouched afterwards.
- Lint test for SQL without `org_id`; schema test that every owned table has a
  non-null `org_id`.
- A test that the zero `links.Ref` stays inside the org.
- Prove each test can fail by deleting one predicate.

## Recommendation

Do the pipeline first if only one is built: it is about a fifth of the ledger's
size and a safe place to prove the pattern. But the same advice applies as for
the ledger: for one partnership, a second copy plus a second `createuser`
login is far cheaper and has no leak risk. Build multi-tenancy only for three
or more orgs or for hosting for other people.

## Open questions for the owner

- Should pipeline and ledger share one org list (one login across both apps)?
  That is a bigger change (shared auth) and is not recommended now.
- Roles: is `owner` and `member` enough?

## Tenancy rules (written 2026-12-22; copy into `AGENTS.md` when the build starts)

Docs do not prevent mistakes, tests do. These rules are enforced by the lint and
schema tests below; if a rule and a test disagree, fix the test only with the
owner's say-so.

1. Every owned table has `org_id uuid NOT NULL`. A new table is either owned
   (add it to the schema test's list) or on the short "global" list
   (`users`, `orgs`, `memberships`). There is no third kind.
2. Every SQL statement touching an owned table filters or inserts `org_id`:
   `SELECT`, `UPDATE`, `DELETE`, joins on both sides, subselects, `COUNT`s, and
   report queries. The only exceptions are named in the lint test: migrations,
   whole-database backup, and the job that lists orgs.
3. The org comes from the session or the API token, through the context. Never
   from a form field, query string, URL, JSON body or header the client sets.
4. Look up by id AND org: `WHERE id = $1 AND org_id = $2`. A miss is a 404,
   never 403, so ids in other orgs look like they do not exist.
5. A child row (line, payment, receipt, note, reminder) takes its org from its
   parent when inserted, and the insert fails if the two differ.
6. `orgctx.From(ctx)` errors when the org is missing. Never default to a
   "first org" or a "current org" global. Fail closed.
7. A new route, MCP tool or job ships with a cross-tenant test in the same
   change: log in as org A, touch org B's record by id, expect 404 or no rows,
   and check B's row is unchanged. Use two orgs in every test fixture.
8. Unique constraints and indexes on owned tables start with `org_id`.
9. Jobs loop over orgs and set the org in the context for each. Nothing reads
   across orgs except backup.
10. Errors, logs and exports never include another org's data or ids.
11. When unsure whether something is per-org, treat it as per-org and ask.
12. Enforced by: the SQL lint test (every owned-table statement mentions
    `org_id`), the schema test (every owned table has `org_id NOT NULL`, no
    unique index lacks it), and the cross-tenant tests. All three run in
    `make test` and CI.
