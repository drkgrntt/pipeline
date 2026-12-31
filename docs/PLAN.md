# Plan

`pipeline` is a small multi-tenant CRM for my own freelance and agency work.

## Goal and done

Know who I'm talking to, where each lead stands, and what to follow up on next.

Done means: the app is deployed behind auth, the core screens work on a phone, and backups restore.

## Scope

In: contacts and companies, leads with pipeline stages, follow-up reminders, notes and activity log, simple search, MCP (added 2026-12-20), installable on a phone as a PWA (added 2026-12-20; needs a connection).

Out for now: emailed reminders, data import, editable stages, email sync, invoicing (ledger does that), signup, billing, per-org settings screens. Ask before adding any of these.

## Behavior

- A contact can exist without a company.
- A company or contact can have several leads over time.
- Stages are fixed: new, contacted, qualified, proposal, won, lost.
- A lead has an optional estimated value in integer cents.
- Reminders show in the app only.
- The activity log holds hand-written notes plus automatic stage changes.
- Search covers names, emails, phone numbers (7+ digits) and note text, with plain Postgres matching.
- Data is entered by hand. No import.

## Data model

All tables get `id uuid`, `created_at`, `updated_at`.

| Table | Key columns |
|---|---|
| `users` | email, password_hash |
| `sessions` | user_id, token_hash, previous_token_hash, expires_at |
| `companies` | name, website, phone, ledger_client_id, do_not_contact (+ who and when) |
| `contacts` | company_id (optional), name, email, phone, ledger_client_id, do_not_contact (+ who and when) |
| `leads` | company_id, contact_id (at least one), title, stage, value_cents, source |
| `reminders` | lead_id, contact_id, company_id (all optional), due_on, note, done_at, created_by_user_id, assignee_user_id |
| `activities` | lead_id, contact_id, company_id (at least one), kind (`note`, `stage_change`), body, created_by_user_id |
| `api_tokens` | name, token_hash, can_write, last_used_at, revoked_at |

## Stack

Same as ledger.

- Go, Fiber v2, templ, htmx, plain CSS and JS
- Postgres, `database/sql` with pgx, plain SQL (no ORM)
- goose migrations, embedded, run on startup
- Nightly `pg_dump` to Cloudflare R2, production only ([deploy.md](deploy.md))
- Official Go MCP SDK, streamable HTTP at `/mcp`, bearer token
- Docker Compose, on the same server as ledger
- Address: `pipeline.example.com`

## Layout

```
cmd/api          server
cmd/createorg    make an org and print its id
cmd/createuser   make an account in an org, add one to another org, or reset a password (no web signup)
internal/database      connection, migrations
internal/auth          sessions, passwords
internal/apitokens     bearer tokens for MCP
internal/mcp           tools, calling the domain packages
internal/backup        dump, upload, retention
internal/<domain>      all rules and SQL
internal/server        handlers, middleware
internal/views         templ
web/static             CSS, JS
```

Handlers and MCP tools are thin and write no SQL.

## MCP

So the pipeline can be managed from Claude Code.

- Read: search, list leads and reminders, get one company, contact or lead.
- Write (token needs `can_write`): create and update companies, contacts, leads, notes and reminders.
- No delete.
- Tokens are made and revoked on the Tokens page, and stored hashed. Resetting the account revokes them all.

## Ledger link

Not in the first release. Only the `ledger_client_id` columns are in the first schema.

A company or contact may store a ledger client id. Ledger data is read through its `/mcp` endpoint with a read-only token. Ledger can't fetch a client by id, so page through `search_clients` (with archived) and match. Nothing is written to ledger, and its database is never touched.

The app must still work when ledger is unreachable.

## Security

- Every route requires auth except login, health and static files. `/mcp` requires an API token. A test walks the route table and fails on any unprotected route.
- No signup page. Hashed passwords, login rate-limited per address (IPv6 per /64) and capped at 50 failures an hour overall, `HttpOnly` `Secure` `SameSite=Lax` cookie, origin check on writes.
- The ledger token, once the link is built, lives in `.env`.

## Checkpoints

Each ends with build and tests passing, docs updated, a local commit, and a stop for review.

| # | What | Done when |
|---|---|---|
| 0 | Decisions | Done: behavior and data model above |
| 1 | Foundation: auth, schema, layout, test harness, Dockerfile, compose, Makefile | Log in locally, route auth test passes |
| 2 | Core screens | Each thing in scope can be added, viewed, edited and found |
| 2b | MCP and API tokens | Works from Claude Code |
| 3 | Deploy and backups, **explicit go-ahead** | Live URL answers, a restore is proven |
