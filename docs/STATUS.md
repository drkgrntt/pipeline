# Status

Start here. Update at every checkpoint and before stopping.

## Now

Repo and docs only. No app code yet. No git remote.

## Needs the user

Open questions for checkpoint 0. Each has a recommendation.

- [ ] **Scope:** is the list in PLAN.md right? Recommended: yes, as written.
- [ ] **Records:** can a contact exist without a company? Recommended: yes.
- [ ] **Leads:** can one company or contact have several leads over time? Recommended: yes.
- [ ] **Stages:** which ones, and are they editable in the app? Recommended: fixed for now: new, contacted, qualified, proposal, won, lost.
- [ ] **Lead value:** track an estimated amount? Recommended: yes, optional, in integer cents.
- [ ] **Reminders:** shown in the app only, or also emailed? Recommended: in the app first.
- [ ] **Activity log:** hand-written entries only, or also automatic ones? Recommended: notes by hand, plus automatic stage changes.
- [ ] **Search:** which fields? Recommended: names, emails and note text, with plain Postgres matching.
- [ ] **Existing data:** anything to import? Recommended: no, enter by hand.
- [ ] **Ledger link:** ledger's MCP can search clients but can't fetch one by id. Recommended: page through `search_clients` (with archived) and match the id, so ledger needs no change.
- [ ] **Ledger link timing:** first release or later? Recommended: later, but keep the id column in the schema.
- [ ] **Hosting:** where, and what address? Recommended: same server as ledger, `pipeline.example.com`.
- [ ] **Name:** keep `pipeline`? Recommended: yes.

## Checkpoints

- [ ] 0 Decisions
- [ ] 1 Foundation
- [ ] 2 Core screens
- [ ] 3 Deploy

## Log

- 2026-12-20: repo and docs set up.
