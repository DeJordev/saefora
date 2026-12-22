# Manage forecast targets

[Galego](../../how-to/manage-forecast-targets.md)

Run against a migrated database with `DATABASE_URL` exported ([local environment](local-environment.md); `go run` never loads `.env`). Use `docs-example` and `walkthrough` only on disposable local databases.

Register a WGS 84 target reference and confirm it is active:

```sh
go run ./cmd/admin forecast target register --source-capability docs-example --source-reference walkthrough --latitude 43 --longitude -8
go run ./cmd/admin forecast target list
```

Repeating `register` with the same coordinate is idempotent. Changing the coordinate opens a new revision while archived rows remain tied to the previous coordinate:

```sh
go run ./cmd/admin forecast target register --source-capability docs-example --source-reference walkthrough --latitude 43.1 --longitude -8.1
go run ./cmd/admin forecast target list --state all
```

Pause and reactivate a reference:

```sh
go run ./cmd/admin forecast target deactivate --source-capability docs-example --source-reference walkthrough
go run ./cmd/admin forecast target list
go run ./cmd/admin forecast target list --state all
go run ./cmd/admin forecast target reactivate --source-capability docs-example --source-reference walkthrough
```

`reactivate` reuses the last registered coordinate (use `register` to move it). Both commands are idempotent and preserve archived data. See the [CLI reference](../reference/cli.md) and [target reference lifecycle](../explanation/target-lifecycle.md).

Back to [how-to guides](README.md).
