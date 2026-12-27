# Status

Start here. Update at every checkpoint and before stopping.

## Now

**Live** (deployed 2026-12-20). The address is in `docs/PRIVATE.md`.

Phone layout fixes and PWA install deployed 2026-12-20.

## Multi-tenant build (branch `multi-tenant`, not merged, not deployed)

Plan: `docs/multi-tenant-plan.md`. Done on the branch: migrations 00004 to 00007 (orgs, memberships, `org_id`, backfill into one "Personal" org, same-org foreign keys), `internal/orgctx`, every query scoped by org, org-aware sessions and API tokens, org switcher, `createorg` and the new `createuser`, per-account login limits. Tests: schema, SQL lint, cross-tenant routes and MCP, org switching, migration up and down with data.

Members screen (branch `members-screen`, from main, not merged, not deployed, no migration): `/members`, owner only, lists members and lets an owner change a role or remove someone. Removing moves that person's sessions in the org to their oldest other org, or signs them out if they have none, in the same transaction, so access ends on their next request. An owner can't change or remove themselves there; `createuser -join -role` changes your own role. Adding people stays `createuser`. Proved 2026-12-27 on a throwaway Postgres 13 with two orgs at 375, 768 and 1280px: no cross-org leaks found.

Token creator (branch `token-creator`, from `members-screen`, uncommitted, not merged, not deployed): migration 00008 adds `api_tokens.created_by_user_id` (nullable, FK to users, `ON DELETE SET NULL`, index `(org_id, created_by_user_id)`). New tokens record who made them; the Tokens page shows "made by <email>" or "unknown". Removing a member (screen or `createuser -org X -email Y -remove`, one code path in `auth.RemoveMember`) revokes, in the same transaction, the live tokens that person made in that org. Not revoked: tokens with unknown creator (all made before 00008) and the person's tokens in other orgs. A role change revokes nothing. Removing someone from their only org leaves an account that exists but cannot log in (login says it is in no org); accounts are never deleted. The remove page says all this.

Before deploy: the owner decides to merge and deploy; the migration runs on startup against production data, so take a backup first and check the org and membership counts after.

## Needs the user

- [x] Token made and Claude Code connected over MCP.
- [ ] Confirm the choices below.

### Choices to confirm

- Companies, contacts and leads can be archived (hidden from lists, pickers, search, totals and MCP; the page and history stay, with a Restore button; lists have a "Show archived" link) and deleted only when nothing is attached, after a confirm page. Notes and reminders can't be deleted; reminders can only be marked done. MCP can't archive or delete. Archived records' open reminders still show on Home.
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
- [ ] 3 Deploy (live)

## Not verified

- Screens were checked in headless Chromium (320 to 768px), not on real devices.
- PWA: Chromium reports it installable and the offline page works. Not installed on a real phone, and iOS is untested.

## Known limits

- Cloudflare caches CSS and JS for up to 4 hours, so a deploy can look unchanged for a while. The app's stylesheet link is versioned; JS and icons are not.
- Security review 2026-12-20: nothing critical or high. The rate-limit bypass, token reset and
  fasthttp findings are fixed.
- A failed or missed backup is only logged, so check the log now and then.
- Search uses unindexed `ILIKE`, and the company and contact pickers load every row. Fine at this size, not measured.

## Later

- [x] Delete and archive in the web app (branch `archive-and-delete`, 2026-12-21, not merged or deployed;
      migration 00003 adds `archived_at` and runs on startup). Known edges: a lead whose company is
      archived can't pick that company when edited (pickers hide archived records); a lead that has
      ever changed stage has a log entry, so it can only be archived.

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
