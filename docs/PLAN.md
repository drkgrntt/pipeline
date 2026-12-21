# Plan

`pipeline` is a small, single-user CRM for my own freelance and agency work.

## Goal and done

Know who I'm talking to, where each lead stands, and what to follow up on next.

Done means: the app is deployed behind auth, the core screens work on a phone, and backups restore.

## Scope

Likely in (confirm in checkpoint 0): contacts and companies, leads with pipeline stages, follow-up reminders, notes and activity log, simple search.

Out for now: email sync, invoicing (ledger does that), multiple users. Ask before adding any of these.

## Stack

Same as ledger.

- Go, Fiber v2, templ, htmx, plain CSS and JS
- Postgres, `database/sql` with pgx, plain SQL (no ORM)
- goose migrations, embedded, run on startup
- Docker Compose

## Layout

```
cmd/api          server
cmd/createuser   make or reset the one account (no web signup)
internal/database      connection, migrations
internal/auth          sessions, passwords
internal/<domain>      all rules and SQL
internal/server        handlers, middleware
internal/views         templ
web/static             CSS, JS
```

Handlers are thin and write no SQL.

## Ledger link

A company or contact may store a ledger client id. Ledger data is read through its `/mcp` endpoint with a read-only token. Nothing is written to ledger, and its database is never touched.

The app must still work when ledger is unreachable.

## Security

- Every route requires auth except login, health and static files. A test walks the route table and fails on any unprotected route.
- No signup page. Hashed passwords, rate-limited login, `HttpOnly` `Secure` `SameSite=Lax` cookie, origin check on writes.
- The ledger token lives in `.env`.

## Checkpoints

Each ends with build and tests passing, docs updated, a local commit, and a stop for review.

| # | What | Done when |
|---|---|---|
| 0 | Decisions | Open questions in STATUS.md answered, data model written here |
| 1 | Foundation: auth, schema, layout, test harness, Dockerfile, compose, Makefile | Log in locally, route auth test passes |
| 2 | Core screens | Each thing in scope can be added, viewed, edited and found |
| 3 | Deploy and backups, **explicit go-ahead** | Live URL answers, a restore is proven |
