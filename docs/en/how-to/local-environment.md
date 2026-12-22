# Set up and reset the local environment

[Galego](../../how-to/local-environment.md)

Run these commands from the repository root. You need the Go and Node versions pinned in `go.mod` and `.node-version`, npm, Make, and Docker Compose. On macOS, start Colima before using Docker:

```sh
colima start
docker info
```

The PostGIS image is `linux/amd64`, so Docker emulates it on Apple Silicon. Do not override the image platform to silence the architecture warning. Install dependencies and start the local database:

```sh
make bootstrap
make dev-db
make migrate
export DATABASE_URL='postgres://saefora:development-only@127.0.0.1:55432/saefora?sslmode=disable'
go run ./cmd/admin forecast status
```

`make bootstrap` does not start services. `make dev-db` uses the database defined in [`deploy/dev/compose.yaml`](../../../deploy/dev/compose.yaml). Export `DATABASE_URL` in your shell for `go run` commands, since Make does not export its default. `status` should succeed even before any forecast sync has run.

## Start the API

The API also requires `ROUTE_PUBLICATION_TOKEN_KEY` and `METEOSIX_API_KEY`. Export both in your shell instead of saving them in tracked files: the application does not load `.env`. Use your own MeteoSIX key (the value in [`.env.example`](../../../.env.example) is only a placeholder). Startup never calls MeteoSIX, so it does not verify that the key works.

```sh
export ROUTE_PUBLICATION_TOKEN_KEY="$(openssl rand -base64 32)"
read -rs METEOSIX_API_KEY && export METEOSIX_API_KEY
go run ./cmd/api
```

If either variable is missing or blank, the API exits with status `2` before connecting to the database and logs only the variable name (for example, `METEOSIX_API_KEY is required`). It never prints the value; check only whether it is set:

```sh
test -n "${METEOSIX_API_KEY//[[:space:]]/}" && echo set || echo missing
```

## Upgrade PostGIS on an existing volume

When the pinned image changes, `make dev-db` recreates the container on the same volume, but the database extension stays on the previous version until you update it. Run this once without losing data:

```sh
make dev-db
docker compose -f deploy/dev/compose.yaml exec postgres \
  psql -U saefora -d saefora -c 'ALTER EXTENSION postgis UPDATE'
```

## Reset to an empty volume

This **deletes all data in the local development database**. First confirm there is nothing you need to keep and that you are targeting this repository's Compose project:

```sh
docker compose -f deploy/dev/compose.yaml ps
docker compose -f deploy/dev/compose.yaml down -v
make dev-db
make migrate
```

Never run `down -v` against a shared environment. If the database already exists and only needs new migrations, run `make migrate`. See [environment variables](../reference/environment.md) if you need a different `DATABASE_URL`.
