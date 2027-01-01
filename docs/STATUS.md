# Status

Start here. Update at every checkpoint and before stopping.

## Now

**Live** (first deployed 2026-12-20; multi-tenant, members screen and token creator since merged and deployed). The address is in `docs/PRIVATE.md`.

Phone layout fixes and PWA install deployed 2026-12-20.

## Multi-tenant (merged to `main`, deployed)

Plan and history: `docs/multi-tenant-plan.md`. Migrations 00004 to 00008: orgs, memberships, `org_id` on every owned table, backfill into one "Personal" org, same-org foreign keys, and `api_tokens.created_by_user_id`. Every query is scoped by org; sessions and API tokens carry the org; the org switcher is in the top bar; `createorg` and `createuser` make orgs and accounts. Tests: schema, SQL lint, cross-tenant routes and MCP, org switching, migration up and down with data.

- **Members screen** (`/members`, owner only): lists members, changes a role, removes someone. Removing moves that person's sessions in the org to their oldest other org, or signs them out, in the same transaction. An owner can't change or remove themselves there; `createuser -join -role` changes your own role. Adding people stays `createuser`. Proved 2026-12-27 on a throwaway Postgres at 375, 768 and 1280px: no cross-org leaks found.
- **Token creator**: new tokens record who made them; the Tokens page shows "made by <email>" or "unknown". Removing a member (screen or `createuser -org X -email Y -remove`, one code path in `auth.RemoveMember`) revokes the live tokens that person made in that org. Not revoked: tokens with unknown creator (all made before 00008) and the person's tokens in other orgs. A role change revokes nothing. Removing someone from their only org leaves an account that cannot log in; accounts are never deleted.
- **Request access** (merged and deployed 2026-12-30, no migration): public `/request-access` form that posts to the external forms service named by `ACCESS_FORM_URL`. Off (404, no login link) until that is set. Tests: `internal/server/request_access_test.go`.
- **Feedback link** (merged and deployed 2026-12-30, no migration): `GET /feedback` sends a signed-in user to the desk app with their email sealed in a short-lived token. Hidden and 404 unless `DESK_URL`, `DESK_PROJECT_ID` and `DESK_SECRET` are all set, and always for the demo account. Tests: `internal/server/feedback_test.go`.
- **UX pass and browser timezone** (branch `ux-pass`, not merged, not deployed, no migration): new reminders default to today; editing a reminder returns to the list it was opened from; searching keeps list filters; editing keeps a link to an archived record. Web pages use the browser's timezone (`tz` cookie set by `app.js`), with `TIMEZONE` as the fallback and for MCP. Tests: `internal/server/ux_test.go`, `timezone_test.go`.
- **Lead aging** (branch `lead-aging`, from `main`, not merged, not deployed, no migration): see below.

## OAuth sign-in for MCP connectors (not committed, not deployed, migration 00013)

Claude and ChatGPT can connect by signing in, through appkit's `oauth` package. Needs appkit v0.9.0 in `go.mod`, which is not tagged yet, so it does not build without a `go.work` until then. Not tried with a real Claude or ChatGPT client.

## Safe to call, who did it, phone and source (not committed, not deployed, migration 00010)

- Search matches phone digits (7+), for contacts and companies. A stale edit form no longer changes a do-not-contact mark. Marked records can't be deleted.
- Notes, stage changes, reminders and marks record who did it (MCP: the token's creator, if still a member). Reminders have an assignee. Names show only in orgs with two or more members.
- Companies have a phone, leads a source. The demo account can't change its password; the demo seed adds a second, login-less member.
- `scripts/demo-seed.sql` needs migration 00010: deploy the app before the next reset runs from an updated checkout.

## Organization section (2026-12-31, not committed, not deployed, no migration)

Settings has an owner-only Organization section: rename the org (`POST /settings/organization`, org from the session, demo org refused) and the Members link (`/members`).

## Do not contact (branch `do-not-contact`, not merged, not deployed, migration 00009)

- A `do_not_contact` box on company and contact forms, default off. Marked in lists, search and record pages, on leads and on reminders. A contact's or lead's warning also covers the contact's company.
- MCP returns it, and create and update can set it but never clear it; clearing is web only. MCP can still edit or move other fields, including which company or contact a lead points to.
- Tests: `internal/server/donotcontact_test.go`.

## Lead aging and backup heartbeat (branch `lead-aging`)

- Every lead shows **days since last activity**: the newest of its last note (made or edited), stage change or edit. Open leads idle `leads.StaleDays` (14, a constant in `internal/leads`) or more get a red "Stale: idle N days" marker; won and lost leads show nothing.
- `/leads` has an **All leads / Stale (14+ days)** switch and a **longest idle first** sort. Stale lists open leads only, longest idle first. Both keep the search and stage filter. Archived view has neither.
- MCP `list_leads` takes `stale: true` (same rule) and `limit` (up to 50). Every lead from the read tools carries `days_idle` and, when stale, `stale: true`. Still org-scoped; the cross-tenant test covers the stale list.
- Idle time is computed in the query (`GREATEST(leads.updated_at, newest activity)`, using `activities_lead_id_idx`); no migration. Notes on the lead's contact or company don't count.
- **Backup heartbeat**: set `BACKUP_HEARTBEAT_URL` (optional, see `docs/deploy.md`) and the app sends one GET to it after each successful nightly backup. A failed backup sends nothing and logs an error, so a push monitor that expects a ping every day raises the alarm. Unset means nothing is sent. The URL is never logged.
- Query timings on 5,000 leads, 5,000 contacts, 5,000 companies and 20,000 notes (throwaway Postgres 17, one org): leads list 11 ms, stale list 36 ms, lead search 21 ms, note search 20 ms, each picker query 8 ms. No index added.

## Needs the user

- [x] Token made and Claude Code connected over MCP.
- [ ] Confirm the choices below.
- [ ] Decide whether to merge `lead-aging`. Set `BACKUP_HEARTBEAT_URL` in production `.env` when a push monitor exists (optional).

### Choices to confirm

- Companies, contacts and leads can be archived (hidden from lists, pickers, search, totals and MCP, except that a search still finds archived records marked do not contact; the page and history stay, with a Restore button; lists have a "Show archived" link) and deleted only when nothing is attached, after a confirm page. Notes and reminders can't be deleted; reminders can only be marked done. MCP can't archive or delete. Archived records' open reminders still show on Home.
- Automatic stage-change entries can't be edited.
- A company or contact page shows the notes and reminders of everything under it.
- A lead with only a contact takes that contact's company, and keeps it if the contact moves.
- Stages can move in any direction.
- Home shows overdue reminders and the next 7 days.
- Lists stop at 500 (50 per list over MCP) and say there is more.

## Checkpoints

- [x] 0 Decisions
- [x] 1 Foundation
- [x] 2 Core screens
- [x] 2b MCP (used from Claude Code against the live app)
- [x] 3 Deploy (live)

## Not verified

- Screens were checked in headless Chromium (320 to 768px), not on real devices.
- PWA: Chromium reports it installable and the offline page works. Not installed on a real phone, and iOS is untested.

## Known limits

- Cloudflare caches CSS and JS for up to 4 hours, so a deploy can look unchanged for a while. The app's stylesheet link is versioned; JS and icons are not.
- Security review 2026-12-20: nothing critical or high. The rate-limit bypass, token reset and
  fasthttp findings are fixed.
- A failed backup is logged as an error. Without `BACKUP_HEARTBEAT_URL` nothing else notices a failed or missed one, so check the log now and then or set the heartbeat.
- Search uses unindexed `ILIKE`, and the company and contact pickers load every row. Measured at 5,000 of each: queries take 8 to 36 ms, but the new-lead page is about 800 KB of HTML because both pickers list every record. Fine now; the pickers are the first thing to change if lists grow past a few thousand.

## Later

- [x] Delete and archive in the web app (merged and deployed; migration 00003). Known edges: a lead
      whose company is archived can't pick that company when edited (pickers hide archived records);
      a lead that has ever changed stage has a log entry, so it can only be archived.

## Log

- 2026-12-20: repo and docs set up.
- 2026-12-20: took the recommended default on every open question.
- 2026-12-20: built auth, schema, core screens, MCP and API tokens.
- 2026-12-20: added backups, restore test and deploy files.
- 2026-12-20: deployed. Signed-out requests are redirected and `/mcp` refuses them.
- 2026-12-20: fixed the review findings (rate limits, tokens on reset, fasthttp) and redeployed.
- 2026-12-20: fixed the phone menu, overflow and tap targets; added PWA install.
- 2026-12-20: added a hamburger menu for screens under 640px.
- 2026-12-27: built the members screen and ran the first `prove` pass over the multi-tenant build (not merged or deployed).
- 2026-12-29: built lead aging (idle days, stale filter and sort, MCP `stale` and `limit`) and the optional backup heartbeat on branch `lead-aging`; measured search and picker queries at 5,000 rows.
