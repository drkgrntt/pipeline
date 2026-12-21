# Status

Start here. Update at every checkpoint and before stopping.

## Now

**Live at https://pipeline.example.com** (deployed 2026-12-20). No git remote.

Phone layout fixes and PWA install deployed 2026-12-20.

## Needs the user

- [x] Token made and Claude Code connected over MCP.
- [ ] Confirm the choices below.

### Choices to confirm

- Nothing can be deleted. Reminders can only be marked done.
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

- [ ] Delete and archive in the web app, so empty or stale records can be cleared (first case: an
      empty company). Archive hides a record from lists and pickers but keeps its history. Delete only
      when nothing is attached (no contacts, leads, notes or reminders), with a confirm step. No delete
      tool in MCP. Add tests for auth, unknown id and deleting a record that has something attached.

## Log

- 2026-12-20: repo and docs set up.
- 2026-12-20: took the recommended default on every open question.
- 2026-12-20: built auth, schema, core screens, MCP and API tokens.
- 2026-12-20: added backups, restore test and deploy files.
- 2026-12-20: deployed. Signed-out requests are redirected and `/mcp` refuses them.
- 2026-12-20: fixed the review findings (rate limits, tokens on reset, fasthttp) and redeployed.
- 2026-12-20: fixed the phone menu, overflow and tap targets; added PWA install.
- 2026-12-20: added a hamburger menu for screens under 640px.
