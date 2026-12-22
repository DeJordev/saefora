# Add a migration and sqlc query

[Galego](../../how-to/add-migration-and-query.md)

Start from the repository root with a migrated local database and `DATABASE_URL` exported as shown in the [environment reference](../reference/environment.md). Check the latest applied version before creating the next file:

```sh
go tool goose -dir db/migrations postgres "$DATABASE_URL" status
```

Create `db/migrations/<version>_<name>.sql` with a new numeric version plus `-- +goose Up` and `-- +goose Down` sections. Shared migrations are append-only: never edit an earlier file. Make `Down` revert the change when safe; if the transformation drops data, agree on the migration and recovery strategy first.

Write the SQL query under `db/queries/` inside the owning capability folder. For forecasts, use `db/queries/forecast/`; if you add a new file, list it under `queries` in [`sqlc.yaml`](../../../sqlc.yaml). Use sqlc parameters (such as `sqlc.arg(name)`) and a header like `-- name: QueryName :one` or the matching cardinality. Check existing queries to follow the same conventions.

If the migration adds a table, update the diagrams in both [`docs/reference/schema.md`](../../reference/schema.md) and [`docs/en/reference/schema.md`](../reference/schema.md). Then apply and regenerate:

```sh
make migrate
make generate
git diff -- db/migrations db/queries sqlc.yaml internal/forecast/postgres/generated docs/reference/schema.md docs/en/reference/schema.md
```

Review the generated diff and never edit `internal/forecast/postgres/generated` by hand. Wire the query into the capability adapter, add an integration test covering the result (and rollback when safe), and run the test and full gate:

```sh
make test-integration RUN='TestForecastRead(Current|Exact)'
make check
```

Replace the example pattern with your test name. `make check` verifies that generation is reproducible and that both the Galician and English schema diagrams match the tables created by migrations (the migration files remain the exact source for columns).
