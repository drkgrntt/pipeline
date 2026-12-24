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
```

`createuser` refuses an email that already has an account unless you pass
`-join` or `-reset`. Without `-role`, the first account in an org becomes its owner,
later ones members, and `-join` leaves an existing role alone.

## Use it from Claude Code

Make a token on the Tokens page (tick "Allow changes" to edit), then:

```
claude mcp add --transport http pipeline http://localhost:8091/mcp --header "Authorization: Bearer YOUR_TOKEN"
```

`make all` builds and tests. Tests start their own Postgres containers.
