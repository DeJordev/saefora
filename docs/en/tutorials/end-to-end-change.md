# An end-to-end change you can undo

[Galego](../../tutorials/end-to-end-change.md)

In this tutorial you add `admin forecast target count` inside a disposable checkout. It counts active references through a migration, an sqlc query, a PostgreSQL adapter, a use case, the CLI, and an integration test, then undoes every change cleanly. The migration index is deliberately temporary: it exists to practice the workflow, not as a real optimization.

Use a clean clone with its own empty database (never reuse a database you need to keep). Follow [local environment setup](../how-to/local-environment.md) for `make bootstrap`, `make dev-db`, `make migrate`, and exporting `DATABASE_URL`. Before changing anything, confirm `git status --short` is empty and the database is at version `28`:

```sh
go tool goose -dir db/migrations postgres "$DATABASE_URL" status
```

## 1. Write the failing test first

Create `tests/integration/tutorial_target_count_test.go`:

```go
//go:build integration

package integration_test

import (
    "strings"
    "testing"
)

func TestTutorialTargetCount(t *testing.T) {
    out, errOut, status := runForecastAdmin("target", "count")
    if status != 0 || !strings.Contains(out, "active targets: 0") {
        t.Fatalf("empty count: status=%d stdout=%q stderr=%q", status, out, errOut)
    }

    _, errOut, status = runForecastAdmin("target", "register",
        "--source-capability", "docs-example",
        "--source-reference", uniqueSourceReference(t),
        "--latitude", "43", "--longitude", "-8")
    if status != 0 {
        t.Fatalf("register: status=%d stderr=%q", status, errOut)
    }

    out, errOut, status = runForecastAdmin("target", "count")
    if status != 0 || !strings.Contains(out, "active targets: 1") {
        t.Fatalf("populated count: status=%d stdout=%q stderr=%q", status, out, errOut)
    }
}
```

Run `make test-integration RUN=TestTutorialTargetCount`. It must **fail** because `count` does not exist yet (that is the red step).

## 2. Add the migration and query

Create `db/migrations/00029_tutorial_active_count.sql`:

```sql
-- +goose Up
CREATE INDEX forecast_target_references_tutorial_count_idx
    ON forecast_target_references (id) WHERE valid_until IS NULL;

-- +goose Down
DROP INDEX forecast_target_references_tutorial_count_idx;
```

Create `db/queries/forecast/tutorial_count.sql`:

```sql
-- name: CountTutorialActiveTargets :one
SELECT count(*) FROM forecast_target_references WHERE valid_until IS NULL;
```

Add that file to `queries` in `sqlc.yaml`, apply the migration to your disposable database, and regenerate:

```sh
make migrate
make generate
git diff -- db/migrations db/queries sqlc.yaml internal/forecast/postgres/generated
```

Verify sqlc generated `CountTutorialActiveTargets` (never edit generated files). The index adds no new table, so [`schema.md`](../reference/schema.md) does not change. In `db/migrations/embed_test.go`, change the expected embedded version from `28` to `29` (including the failure message); it returns to `28` during cleanup.

## 3. Wire adapter and use case

Create `internal/forecast/targetcount/count.go`. The use case takes a narrow consumer-owned port and never imports `pgx` or `sqlc`:

```go
// Package targetcount reports whether any monitored references are active.
package targetcount

import "context"

// Counter reads the number of active forecast target references.
type Counter interface {
    CountActive(ctx context.Context) (int64, error)
}

// Count returns the number of active references from the supplied counter.
func Count(ctx context.Context, counter Counter) (int64, error) {
    return counter.CountActive(ctx)
}
```

Create `internal/forecast/postgres/tutorial_count.go`:

```go
package postgres

import (
    "context"
    "fmt"

    "github.com/DeJordev/saefora/internal/forecast/postgres/generated"
)

// TutorialCounter reads the active-reference count through sqlc.
type TutorialCounter struct { queries *generated.Queries }

// NewTutorialCounter builds a counter over the supplied database connection.
func NewTutorialCounter(db generated.DBTX) *TutorialCounter {
    return &TutorialCounter{queries: generated.New(db)}
}

// CountActive returns the active-reference count.
func (c *TutorialCounter) CountActive(ctx context.Context) (int64, error) {
    count, err := c.queries.CountTutorialActiveTargets(ctx)
    if err != nil { return 0, fmt.Errorf("count active forecast targets: %w", err) }
    return count, nil
}
```

## 4. Expose the admin command

In `dispatchTarget` inside `internal/forecast/adminapp/run.go`, add:

```go
case "count":
    return runTargetCount(ctx, args[1:], stdout, stderr)
```

Create `internal/forecast/adminapp/target_count.go`:

```go
package adminapp

import (
    "context"
    "flag"
    "fmt"
    "io"

    forecastpostgres "github.com/DeJordev/saefora/internal/forecast/postgres"
    "github.com/DeJordev/saefora/internal/forecast/targetcount"
)

func runTargetCount(ctx context.Context, args []string, stdout, stderr io.Writer) int {
    fs := flag.NewFlagSet("forecast target count", flag.ContinueOnError)
    fs.SetOutput(io.Discard)
    if status, handled := parseFlags(fs, args, stdout, stderr, printTargetCountHelp); handled {
        return status
    }
    pool, err := openForecastPool()
    if err != nil {
        fmt.Fprintf(stderr, "error: %v\n", err)
        return exitUsage
    }
    defer pool.Close()
    count, err := targetcount.Count(ctx, forecastpostgres.NewTutorialCounter(pool))
    if err != nil {
        fmt.Fprintln(stderr, "error: count active forecast targets failed")
        return exitFailure
    }
    fmt.Fprintf(stdout, "active targets: %d\n", count)
    return exitSuccess
}
```

In `internal/forecast/adminapp/help.go`, add `count` to `printForecastHelp` and `printTargetHelp`, and add:

```go
func printTargetCountHelp(w io.Writer) {
    fmt.Fprint(w, "Usage: admin forecast target count\n\nCounts active references. Requires DATABASE_URL.\n")
}
```

Update the [CLI reference](../reference/cli.md) temporarily as well (you revert it in the next step).

## 5. Turn green and undo everything

```sh
gofmt -w internal/forecast/targetcount/count.go internal/forecast/postgres/tutorial_count.go internal/forecast/adminapp/run.go internal/forecast/adminapp/target_count.go internal/forecast/adminapp/help.go tests/integration/tutorial_target_count_test.go
make test-integration RUN=TestTutorialTargetCount
go run ./cmd/admin forecast target count
git add sqlc.yaml db/migrations/00029_tutorial_active_count.sql db/migrations/embed_test.go db/queries/forecast/tutorial_count.sql internal/forecast/targetcount/count.go internal/forecast/postgres/tutorial_count.go internal/forecast/postgres/generated/tutorial_count.sql.go internal/forecast/adminapp/run.go internal/forecast/adminapp/target_count.go internal/forecast/adminapp/help.go tests/integration/tutorial_target_count_test.go docs/en/reference/cli.md
make check
```

The test should pass, the command should print `active targets: 1`, and `make check` should succeed. Staging lets the gate inspect the generated file (do not commit). To revert, roll back the migration first (back to version `28`), then restore the files:

```sh
go tool goose -dir db/migrations postgres "$DATABASE_URL" down
go tool goose -dir db/migrations postgres "$DATABASE_URL" status
git restore --staged -- sqlc.yaml db/migrations/00029_tutorial_active_count.sql db/migrations/embed_test.go db/queries/forecast/tutorial_count.sql internal/forecast/targetcount/count.go internal/forecast/postgres/tutorial_count.go internal/forecast/postgres/generated/tutorial_count.sql.go internal/forecast/adminapp/run.go internal/forecast/adminapp/target_count.go internal/forecast/adminapp/help.go tests/integration/tutorial_target_count_test.go docs/en/reference/cli.md
git restore -- sqlc.yaml db/migrations/embed_test.go internal/forecast/adminapp/run.go internal/forecast/adminapp/help.go docs/en/reference/cli.md
git clean -nd -- db/migrations/00029_tutorial_active_count.sql db/queries/forecast/tutorial_count.sql internal/forecast/targetcount/count.go internal/forecast/postgres/tutorial_count.go internal/forecast/postgres/generated/tutorial_count.sql.go internal/forecast/adminapp/target_count.go tests/integration/tutorial_target_count_test.go
```

If the preview lists **only** the files created in this exercise, rerun it with `git clean -fd` instead of `-nd`. Finish with `make generate`, `make check`, and `git status --short` (which should be empty). Never run a broad `git clean` in a checkout holding unrelated work.
