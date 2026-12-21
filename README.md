# pipeline

A small, single-user CRM for freelance and agency work. See `docs/`.

## Run it locally

Needs Go 1.26, Docker and `templ` (`go install github.com/a-h/templ/cmd/templ@v0.3.977`).

```
cp .env.example .env          # then set DB_PASSWORD and TIMEZONE
make docker-run               # local Postgres on port 5433
go run ./cmd/createuser -email you@example.com
make run                      # http://localhost:8091
```

## Use it from Claude Code

Make a token on the Tokens page (tick "Allow changes" to edit), then:

```
claude mcp add --transport http pipeline http://localhost:8091/mcp --header "Authorization: Bearer YOUR_TOKEN"
```

`make all` builds and tests. Tests start their own Postgres containers.
