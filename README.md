# pipeline

A small, single-user CRM for freelance and agency work. See `docs/`.

## Run it locally

Needs Go 1.26, Docker and `templ` (`go install github.com/a-h/templ/cmd/templ@v0.3.977`).

```
cp .env.example .env          # then set DB_PASSWORD and TIMEZONE
make docker-run               # local Postgres on port 5433
org=$(go run ./cmd/createorg -name "Personal")     # prints the org's id
go run ./cmd/createuser -email you@example.com -org "$org" -role owner
make run                      # http://localhost:8091
```

There is no signup. Everything belongs to an org, and a person can be in several
(the menu in the top bar switches between them):

```
go run ./cmd/createorg -name "Me and Jake"                  # prints the id
go run ./cmd/createuser -email jake@example.com -org <id>   # new account, asks for a password
go run ./cmd/createuser -email you@example.com -org <id> -join   # existing account joins
go run ./cmd/createuser -email jake@example.com -reset      # new password; signs that account out
go run ./cmd/createuser -email jake@example.com -org <id> -remove   # take them out of that org
```

`createuser` refuses an email that already has an account unless you pass
`-join` or `-reset`. Without `-role`, the first account in an org becomes its owner,
later ones members, and `-join` leaves an existing role alone.

`-remove` does what Remove on the Members screen (under Settings) does (same code): their sessions in
that org move to another org or end, and the API tokens they made in that org are
revoked. It asks for no password, refuses the org's last owner, errors if the
account isn't in the org, and can't be combined with `-reset`, `-join` or `-role`.
It never deletes the account: if that was their only org, the account still exists
but can't log in until you `-join` it to an org again. Tokens made before creators
were recorded show "made by unknown" and are never revoked this way; revoke them
on the Tokens page (under Settings).

## Use it from Claude Code

To connect Claude or ChatGPT, add a custom connector with your organization's own address, shown under Settings: `https://<your host>/mcp/o/<org id>`. Each organization has its own, so you can add one connector per organization; name each after it. It sends you to the app to log in and approve it; tick "Allow changes" there to let it write. Only an org owner can connect one, and it reaches that organization only. The plain `/mcp` address still works; there the organization is picked on the consent page. Connected apps are listed, and disconnected, under Settings. This needs HTTPS and `APP_BASE_URL` set to the public address.

Make a token on the Tokens page under Settings (tick "Allow changes" to edit), then:

```
claude mcp add --transport http pipeline http://localhost:8091/mcp --header "Authorization: Bearer YOUR_TOKEN"
```

`make all` builds and tests. Tests start their own Postgres containers. CI also runs `govulncheck ./...`.
