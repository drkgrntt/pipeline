# Decisions and why

Add new ones at the bottom. Don't rewrite old ones, supersede them.

| Decision | Why | Cost accepted |
|---|---|---|
| Same stack as ledger | Known patterns to copy, one way to run both | Generate step for templ |
| Single user, account made by command, no signup | One user, smaller attack surface | No multi-user. Superseded 2026-12-24 by the multi-tenant rows below |
| Own database, separate from ledger | Either app can change its schema or be down without breaking the other | No joins across the two |
| Link to ledger clients by id, read over MCP | Ledger stays the owner of client and billing data, behind its own auth | A network call, and a token to manage |
| MCP with bearer token, copied from ledger | Manage the pipeline from Claude Code | claude.ai connectors would need OAuth later |
| MCP cannot delete | A mistake there is hard to undo | Nothing can delete yet, the web app included |
| Web pages use the browser's timezone (a `tz` cookie); `TIMEZONE` is the fallback and what MCP and jobs use | Right dates when travelling, with no settings screen | The first request from a new browser, and MCP, use `TIMEZONE` |
| A lead with only a contact takes that contact's company | It then shows on the company page | It doesn't follow if the contact changes company |
| Nightly backups to R2 with retention, copied from ledger | Known to restore with the same script | AWS SDK dependency. Failures are only logged, since there is no email |
| Cap failed logins at 50 an hour across all addresses | Stops guessing spread over many addresses | An attack can lock the owner out for up to an hour. A restart clears it. Superseded 2026-12-24: 10 an hour per address and account, 100 per account |
| PWA caches only an offline page and the stylesheet | Contact data is never stored on the phone | Nothing can be read or added offline |
| Multi-tenant: every owned table has `org_id`, org carried in the context, explicit `org_id` in every query, enforced by tests | Let other people (a partner, a client) use the app without seeing each other's data. Row-level security can come later | Every new query and table must follow the rules in AGENTS.md. Tests are the guard |
| Many orgs per user, switch from the top bar. Roles `owner` and `member`, equal access to records | The owner works in a personal org and in shared ones (for example with a partner) | Only an owner may change tokens and members. Member management has no screen yet, it is `createuser -join` |
| A session holds its current org; an API token belongs to one org | The org always comes from the server, never from a request | A token cannot be moved between orgs |
| Separate logins in pipeline and ledger | Shared auth is a bigger change and joins the two apps | Two passwords. The org ids in the two apps are not linked |
| `createuser` only creates; `-join` and `-reset` are separate flags | The old command overwrote the one account, which would overwrite anyone's | A reset signs that account out, but leaves the org's API tokens |
| Composite foreign keys `(org_id, parent_id)` | A row cannot point at another org's record even if the code forgets to check | Tables carry a unique `(org_id, id)` index |
| Failed logins: 10 an hour per address and account, 100 per account from anywhere, no cap across accounts | Someone who knows an email cannot lock the owner out from another address, and one flood cannot block every login | An attacker with many addresses can still lock one account out for an hour |
| An org keeps at least one owner (`AddMember` refuses to demote the last); `createuser` makes the first account of an org an owner, and `-join` never changes an existing role unless `-role` is passed | Without an owner nobody can manage the org's tokens | Fixing a mistaken last owner needs a second owner first |
| Members screen: owner-only list, role change, remove. An owner can't remove or demote themselves there; adding people stays `createuser` | Equal access is the default, and the one gate is `RequireOwner`. Invitations and password setting are a product decision not yet made | A removed person's sessions move to another org or end. Nothing removes oneself or deletes an account |
| Tokens record their creator (`created_by_user_id`, NULL = unknown). Removing a member, by screen or `createuser -remove`, revokes the live tokens they made in that org, in the removal transaction. A role change does not. `createuser -remove` shares the screen's service method | A removed person who copied a token would otherwise keep access until someone remembered to revoke it | Tokens made before this have an unknown creator and still need a manual revoke (the remove page says so). Tokens other people made from a removed person's token are not tracked. A removed person's only-org account stays as a login-less orphan |
| Lead aging: idle time is the newest of the lead's own `updated_at` and its newest note or log entry; stale is an open lead idle 14 days or more (`leads.StaleDays`, a constant). Computed in the query, no new column | Nothing to keep in sync, so it can't drift; no migration | Notes on a lead's contact or company don't count. A different threshold is a code change |
| Backup heartbeat: after a successful backup, GET `BACKUP_HEARTBEAT_URL` if set; send nothing on failure | A silent job can't report its own death, so the monitor alarms on a missing ping | Needs an external monitor. A failed ping is only logged, and the URL is never logged |
