# Un cambio de extremo a extremo que se pode desfacer

[English](../en/tutorials/end-to-end-change.md)

Neste titorial engadirás, só nunha copia descartable, a orde `admin forecast target count`. Conta as referencias activas pasando por unha migración, unha consulta sqlc, un adaptador PostgreSQL, un caso de uso, a CLI e unha proba de integración. Ao final desfás todo. O índice da migración é provisional: serve só para practicar o percorrido, non é unha optimización real.

Traballa nun clon limpo cunha base propia e baleira (non reutilices unha base que debas conservar). Prepara o contorno seguindo a [guía local](../how-to/local-environment.md) (`make bootstrap`, `make dev-db`, `make migrate` e `DATABASE_URL` exportada). Antes de tocar nada, comproba que `git status --short` está baleiro e que a base está na versión `28`:

```sh
go tool goose -dir db/migrations postgres "$DATABASE_URL" status
```

## 1. Escribir a proba antes do código

Crea `tests/integration/tutorial_target_count_test.go`:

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

Executa `make test-integration RUN=TestTutorialTargetCount`. Debe **fallar** porque `count` aínda non existe (ese é o punto vermello da proba).

## 2. Engadir a migración e a consulta

Crea `db/migrations/00029_tutorial_active_count.sql`:

```sql
-- +goose Up
CREATE INDEX forecast_target_references_tutorial_count_idx
    ON forecast_target_references (id) WHERE valid_until IS NULL;

-- +goose Down
DROP INDEX forecast_target_references_tutorial_count_idx;
```

Crea `db/queries/forecast/tutorial_count.sql`:

```sql
-- name: CountTutorialActiveTargets :one
SELECT count(*) FROM forecast_target_references WHERE valid_until IS NULL;
```

Engade ese ficheiro á lista `queries` de `sqlc.yaml`, aplica a migración na base descartable e rexenera:

```sh
make migrate
make generate
git diff -- db/migrations db/queries sqlc.yaml internal/forecast/postgres/generated
```

Comproba que sqlc xerou `CountTutorialActiveTargets` (non edites ficheiros xerados). Este índice non crea táboas novas, así que [`schema.md`](../reference/schema.md) non cambia. En `db/migrations/embed_test.go`, actualiza a versión esperada de `28` a `29` (e a mensaxe de erro); volverá a `28` ao desfacer.

## 3. Conectar adaptador e caso de uso

Crea `internal/forecast/targetcount/count.go`. O caso de uso recibe un porto estreito e non coñece `pgx` nin `sqlc`:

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

Crea `internal/forecast/postgres/tutorial_count.go`:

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

## 4. Expoñer a orde administrativa

No `switch` de `dispatchTarget` en `internal/forecast/adminapp/run.go`, engade:

```go
case "count":
    return runTargetCount(ctx, args[1:], stdout, stderr)
```

Crea `internal/forecast/adminapp/target_count.go`:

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

En `internal/forecast/adminapp/help.go`, engade `count` a `printForecastHelp` e `printTargetHelp`, e define:

```go
func printTargetCountHelp(w io.Writer) {
    fmt.Fprint(w, "Usage: admin forecast target count\n\nCounts active references. Requires DATABASE_URL.\n")
}
```

Actualiza tamén a [referencia da CLI](../reference/cli.md) temporalmente (desfarase no paso seguinte).

## 5. Pasar a verde e desfacer todo

```sh
gofmt -w internal/forecast/targetcount/count.go internal/forecast/postgres/tutorial_count.go internal/forecast/adminapp/run.go internal/forecast/adminapp/target_count.go internal/forecast/adminapp/help.go tests/integration/tutorial_target_count_test.go
make test-integration RUN=TestTutorialTargetCount
go run ./cmd/admin forecast target count
git add sqlc.yaml db/migrations/00029_tutorial_active_count.sql db/migrations/embed_test.go db/queries/forecast/tutorial_count.sql internal/forecast/targetcount/count.go internal/forecast/postgres/tutorial_count.go internal/forecast/postgres/generated/tutorial_count.sql.go internal/forecast/adminapp/run.go internal/forecast/adminapp/target_count.go internal/forecast/adminapp/help.go tests/integration/tutorial_target_count_test.go docs/reference/cli.md
make check
```

A proba debe pasar, a orde debe mostrar `active targets: 1` e `make check` debe quedar en verde. Engadir ao índice fai que o gate vexa o código xerado (non fagas commit). Para volver atrás, baixa primeiro a migración na base descartable (ata a versión `28`) e logo restaura os ficheiros:

```sh
go tool goose -dir db/migrations postgres "$DATABASE_URL" down
go tool goose -dir db/migrations postgres "$DATABASE_URL" status
git restore --staged -- sqlc.yaml db/migrations/00029_tutorial_active_count.sql db/migrations/embed_test.go db/queries/forecast/tutorial_count.sql internal/forecast/targetcount/count.go internal/forecast/postgres/tutorial_count.go internal/forecast/postgres/generated/tutorial_count.sql.go internal/forecast/adminapp/run.go internal/forecast/adminapp/target_count.go internal/forecast/adminapp/help.go tests/integration/tutorial_target_count_test.go docs/reference/cli.md
git restore -- sqlc.yaml db/migrations/embed_test.go internal/forecast/adminapp/run.go internal/forecast/adminapp/help.go docs/reference/cli.md
git clean -nd -- db/migrations/00029_tutorial_active_count.sql db/queries/forecast/tutorial_count.sql internal/forecast/targetcount/count.go internal/forecast/postgres/tutorial_count.go internal/forecast/postgres/generated/tutorial_count.sql.go internal/forecast/adminapp/target_count.go tests/integration/tutorial_target_count_test.go
```

Se a vista previa lista **só** os ficheiros creados neste exercicio, repítea con `git clean -fd` en vez de `-nd`. Executa `make generate`, `make check` e `git status --short` (debe saír baleiro). Non uses un `git clean` amplo nunha copia con traballo alleo.
