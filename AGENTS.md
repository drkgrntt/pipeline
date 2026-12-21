# AGENTS.md

A small, single-user CRM for freelance and agency work: contacts, leads, follow-ups, notes.

- Where we are: `docs/STATUS.md` (read first, update before stopping)
- What to build: `docs/PLAN.md`
- Why: `docs/DECISIONS.md`
- Private: `docs/PRIVATE.md` (ignored by git; read if present). Server details and open risks go there, not in tracked files.
- This repo is public. Tracked files use `example.com` placeholders; the real domain lives in `docs/PRIVATE.md`.

## Rules that always apply

- Single user. The one account is created by command. Every route requires auth (`/mcp` takes an API token instead).
- SQL and business rules live in `internal/<domain>`, not in handlers or MCP tools.
- Never commit `.env` or real contact data. Test data is made up.
- Don't add features or dependencies outside the plan without asking.
- Separate database from ledger. Link to ledger clients by id only, read through its MCP endpoint, never a shared database.
