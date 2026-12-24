# Deploy

Every step here touches production and needs the user's go-ahead.

## Before

- A DNS record for `pipeline.example.com` pointing at the server.
- A private Cloudflare R2 bucket and an API token limited to it (Object Read & Write).
- Port 8091 free on the server (`ss -ltn`). If not, change `PORT` and `deploy/nginx.conf`.

## 1. Code and env

Clone the repo onto the server (or copy it with a `git bundle`), then `cp .env.example .env`,
`chmod 600 .env` and set:

| Name | Value |
|---|---|
| `APP_ENV` | `production` (backups run only with exactly this) |
| `PORT` | `8091` |
| `APP_BASE_URL` | `https://pipeline.example.com` |
| `TIMEZONE` | such as `America/Chicago` |
| `DB_HOST` `DB_PORT` | `localhost` `5432` |
| `DB_DATABASE` `DB_USERNAME` | `pipeline` |
| `DB_PASSWORD` | letters and digits |
| `R2_ACCOUNT_ID` `R2_ACCESS_KEY_ID` `R2_SECRET_ACCESS_KEY` `R2_BUCKET` | from Cloudflare; the bucket is `pipeline` |

## 2. Set up

`sudo deploy/server-setup.sh you@example.com` makes the database, starts the app, makes the
org and account (first run only) and configures nginx and TLS.

Then in Cloudflare: turn the proxy on, set SSL/TLS to **Full (strict)**, and turn **Email
Address Obfuscation** off (it injects a script the app's security policy blocks).

## 3. Check

- `https://pipeline.example.com/health` answers, and signing in works.
- `docker compose logs web` shows no errors.
- Make a token on the Tokens page and connect Claude Code:
  `claude mcp add --transport http pipeline https://pipeline.example.com/mcp --header "Authorization: Bearer YOUR_TOKEN"`

## 4. Backups and restore test

Backups run nightly at 03:40. Failures are only logged. The next morning:

1. `docker compose logs web | grep -i backup` shows `database backed up`.
2. Download the newest `backups/pipeline-*.dump` from R2.
3. `scripts/restore-test.sh FILE`, compare the row counts, then delete the file.

Kept: every backup for 30 days, one a week to 6 months, one a month to 7 years.

## Update

Pull the new bundle, then `docker compose up -d --build`. Migrations run on start.
