# Run and read a forecast sync

[Galego](../../how-to/run-sync.md)

Requires a migrated database with `DATABASE_URL`, at least one active target, and `METEOSIX_API_KEY` in the environment (never in tracked files).

```sh
go run ./cmd/admin forecast target list
go run ./cmd/worker forecast sync
go run ./cmd/admin forecast status
```

`sync` attempts every active target and prints a JSON summary to stderr (`outcome`, `promoted`, `targets`, `succeeded`, `failed`, `absences`, `retries`, `gaps`, plus `failure_category` on global failure). `status` prints stored job results and `observed`/`promoted` pointers per model and grid.

- `complete`: all attempts finished with no failures or absences.
- `partial`: localized failure or absence occurred (may still promote; gaps never mean bad weather).
- `failed`: global failure; incomplete run is not promoted.
- `canceled`: pass was interrupted.
- `no_targets`: no active targets; no run fetched.

In `status`, `last_completed` is the latest terminal job, `last_successful` is the latest `complete` or `partial` job, and `unfinished` marks an open job. `archive_gaps` counts gaps without guessing causes. On failure, keep the stderr summary and check `status` before retrying. See [sync and promotion](../explanation/sync-and-promotion.md).

Back to [how-to guides](README.md).
