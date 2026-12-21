# Decisions and why

Add new ones at the bottom. Don't rewrite old ones, supersede them.

| Decision | Why | Cost accepted |
|---|---|---|
| Same stack as ledger | Known patterns to copy, one way to run both | Generate step for templ |
| Single user, account made by command, no signup | One user, smaller attack surface | No multi-user |
| Own database, separate from ledger | Either app can change its schema or be down without breaking the other | No joins across the two |
| Link to ledger clients by id, read over MCP | Ledger stays the owner of client and billing data, behind its own auth | A network call, and a token to manage |
