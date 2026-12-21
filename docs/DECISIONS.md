# Decisions and why

Add new ones at the bottom. Don't rewrite old ones, supersede them.

| Decision | Why | Cost accepted |
|---|---|---|
| Same stack as ledger | Known patterns to copy, one way to run both | Generate step for templ |
| Single user, account made by command, no signup | One user, smaller attack surface | No multi-user |
| Own database, separate from ledger | Either app can change its schema or be down without breaking the other | No joins across the two |
| Link to ledger clients by id, read over MCP | Ledger stays the owner of client and billing data, behind its own auth | A network call, and a token to manage |
| MCP with bearer token, copied from ledger | Manage the pipeline from Claude Code | claude.ai connectors would need OAuth later |
| MCP cannot delete | A mistake there is hard to undo | Nothing can delete yet, the web app included |
| Timezone from the `TIMEZONE` env var | One user, so no settings screen | A restart to change it |
| A lead with only a contact takes that contact's company | It then shows on the company page | It doesn't follow if the contact changes company |
| Nightly backups to R2 with retention, copied from ledger | Known to restore with the same script | AWS SDK dependency. Failures are only logged, since there is no email |
| Cap failed logins at 50 an hour across all addresses | Stops guessing spread over many addresses | An attack can lock the owner out for up to an hour. A restart clears it |
| PWA caches only an offline page and the stylesheet | Contact data is never stored on the phone | Nothing can be read or added offline |
