# Troubleshoot common issues

[Galego](../../how-to/troubleshooting.md)

## Docker does not respond or the database stays unhealthy

On macOS, confirm Colima is running and Docker answers:

```sh
colima status
docker info
docker compose -f deploy/dev/compose.yaml ps
```

If the container is stopped, run `make dev-db`. If port `55432` is already taken, identify the process before stopping anything. On Apple Silicon, the emulated PostGIS image takes longer to become ready.

## The API returns `unavailable` on readiness

Liveness only confirms the process is running. Readiness requires PostgreSQL access and the exact migration version embedded in the binary. Check the database and apply pending migrations:

```sh
docker compose -f deploy/dev/compose.yaml ps
make migrate
```

If the database is ahead of the binary, rebuild the API from the same revision as the migrations. See the [readiness explanation](../explanation/readiness.md) for details on each state.

## The gate reports drifted generated output

Always edit the generator source, never the generated files. Regenerate and inspect the diff before rerunning the gate:

```sh
make generate
git diff -- api/openapi.yaml db/queries internal/generated web/generated
make check-generated
```

If you did not intend to change the contract or queries, find out which source or tool version changed before keeping the diff. The [Make reference](../reference/make-and-quality.md) explains what the gate checks.
