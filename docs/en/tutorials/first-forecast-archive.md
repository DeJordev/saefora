# First forecast archive

[Galego](../../tutorials/first-forecast-archive.md)

In this tutorial you set up a clean checkout of Sae Fora, register a forecast target, and verify your first archive. The first two steps need no API key or network access; syncing and querying a point require your own MeteoSIX key.

Use a disposable local database (`docs-example` and `walkthrough` are learning identifiers, not real catalog references). Run every command from the checkout root. If you already have local data you want to keep, use a separate environment before starting.

## 1. Set up the checkout and database

Install the Go and Node versions pinned in `go.mod` and `.node-version`, npm, Make, and Docker Compose. On macOS with Colima, start `colima start` first.

```sh
git clone <REPOSITORY_URL> saefora-tutorial
cd saefora-tutorial
make bootstrap
make dev-db
make migrate
export DATABASE_URL='postgres://saefora:development-only@127.0.0.1:55432/saefora?sslmode=disable'
go run ./cmd/admin forecast status
```

`make migrate` applies the migrations, and `status` should print `last_completed: none` on a fresh database. Export `DATABASE_URL` in your shell because Make does not pass its default to `go run`. If any prerequisite fails, see [local environment setup](../how-to/local-environment.md).

## 2. Register a target without a key

```sh
go run ./cmd/admin forecast target register --source-capability docs-example --source-reference walkthrough --latitude 43 --longitude -8
go run ./cmd/admin forecast target list
```

The list should show `docs-example/walkthrough` active at the requested coordinate. You now have a stored reference, but no weather data yet (registration never calls MeteoSIX). This is the **offline stopping point** until you obtain a key.

## 3. Get a key and sync

Request a personal key from the [official MeteoSIX page](https://www.meteogalicia.gal/web/modelos-numericos/meteosix), also linked from the [Xunta open-data catalog](https://abertos.xunta.gal/catalogo/medio-abiente/-/dataset/0274/predicion-meteoroloxica-oceanografica). Keep it out of the repository, tracked `.env` files, and shared logs. Export it as `METEOSIX_API_KEY` without printing its value, then check only that it is set:

```sh
test -n "$(printenv METEOSIX_API_KEY)"
go run ./cmd/worker forecast sync
go run ./cmd/admin forecast status
```

`sync` writes a JSON summary to `stderr` with `outcome`, `targets`, `succeeded`, `failed`, and `promoted`. `status` shows the job under `last_completed` and, if a run was promoted, its `promoted` pointer. A `partial` outcome keeps explicit missing values (do not treat it as a complete forecast). On `failed`, check the [sync guide](../how-to/run-sync.md) before retrying.

## 4. Query a point

Pick a WGS 84 coordinate you are allowed to query (do not commit it to docs or history). Export `POINT_LATITUDE` and `POINT_LONGITUDE`, then run:

```sh
test -n "${POINT_LATITUDE:-}" && test -n "${POINT_LONGITUDE:-}"
go run ./cmd/admin forecast point --latitude "$POINT_LATITUDE" --longitude "$POINT_LONGITUDE"
```

`stdout` reports `outcome`, model, grid, run, horizon, and cell center, plus available values, absences, and solar data. `cache_filled` stores a new generation, `cache_hit` reuses it, and `uncached_*` returns data without saving a complete generation. See the [point query guide](../how-to/point-query-and-prune.md) for every outcome.

When you finish, `git status --short` should still be empty: the sample data lives only in the local database. To wipe it, follow [reset to an empty volume](../how-to/local-environment.md#reset-to-an-empty-volume), which deletes the entire development volume.
