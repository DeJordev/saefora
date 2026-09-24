# Un cambio de extremo a extremo que se pode desfacer

Neste titorial engadirás, só nunha copia descartable, a orde
`admin forecast target count`. Contará as referencias activas pasando por unha
migración, unha consulta sqlc, un adaptador PostgreSQL, un caso de uso e a
CLI. Unha proba de integración demostrará o resultado. Despois desfaráse todo.
O índice da migración é deliberadamente provisional: serve para practicar o
percorrido, non é unha proposta de optimización.

Traballa nun clon limpo cunha base propia e baleira. Non reutilices unha base
que debas conservar: volverás a cero ao final. Segue o [contorno
local](../how-to/local-environment.md) para `make bootstrap`, `make dev-db` e
`make migrate`, e exporta `DATABASE_URL` ao shell. Antes de cambiar nada,
comproba que `git status --short` está baleiro e que a base chegou á versión
11:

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

Executa `make test-integration RUN=TestTutorialTargetCount`. Debe **fallar**
porque `count` aínda non existe. Este fallo é o punto vermello da proba; non
cambies a expectativa para facela pasar.

## 2. Engadir a migración e a consulta

Crea `db/migrations/00012_tutorial_active_count.sql`:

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

Engade ese ficheiro á lista `queries` de `sqlc.yaml`, aplica a migración na
base descartable e xera os tipos:

```sh
make migrate
make generate
git diff -- db/migrations db/queries sqlc.yaml internal/forecast/postgres/generated
```

Revisa que sqlc creou `CountTutorialActiveTargets`. Non edites os ficheiros
xerados. O índice non crea unha táboa nova, así que os diagramas de
[`schema.md`](../reference/schema.md) non precisan outra entidade.
En `db/migrations/embed_test.go`, cambia a expectativa da última versión
incrustada de `11` a `12`, incluída a mensaxe do fallo. Esa proba debe reflectir
a migración que acaba de engadirse e volverá a `11` ao desfacer o exercicio.

## 3. Conectar adaptador e caso de uso

Crea `internal/forecast/targetcount/count.go`. O caso de uso só decide como
presentar un reconto obtido por un porto estreito; non coñece pgx nin sqlc:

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

En `internal/forecast/adminapp/target_count.go`, crea a función. Reutiliza o
lector de configuración e o ciclo de vida do pool existentes:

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

En `internal/forecast/adminapp/help.go`, engade `count` aos listados de
`printForecastHelp` e `printTargetHelp`, e crea:

```go
func printTargetCountHelp(w io.Writer) {
    fmt.Fprint(w, "Usage: admin forecast target count\n\nCounts active references. Requires DATABASE_URL.\n")
}
```

Actualiza tamén a [referencia da CLI](../reference/cli.md) para a nova orde.
Este titorial é descartable, así que esa edición tamén se desfará.

## 5. Pasar a verde e desfacelo

```sh
gofmt -w internal/forecast/targetcount/count.go internal/forecast/postgres/tutorial_count.go internal/forecast/adminapp/run.go internal/forecast/adminapp/target_count.go internal/forecast/adminapp/help.go tests/integration/tutorial_target_count_test.go
make test-integration RUN=TestTutorialTargetCount
go run ./cmd/admin forecast target count
git add sqlc.yaml db/migrations/00012_tutorial_active_count.sql db/migrations/embed_test.go db/queries/forecast/tutorial_count.sql internal/forecast/targetcount/count.go internal/forecast/postgres/tutorial_count.go internal/forecast/postgres/generated/tutorial_count.sql.go internal/forecast/adminapp/run.go internal/forecast/adminapp/target_count.go internal/forecast/adminapp/help.go tests/integration/tutorial_target_count_test.go docs/reference/cli.md
make check
```

A proba debe pasar, a orde debe mostrar `active targets: 1` na base da proba e
`make check` debe quedar verde. Revisa o diff antes de desfacelo. A adición ao
índice permite que o gate vexa o ficheiro xerado como parte do cambio; non
fagas un commit. A migración xa aplicada non desaparece ao restaurar Git:
executa primeiro `Down` na base
descartable, comproba que volve á versión 11 e restaura os ficheiros do
exercicio. Elimina a base descartable co seu propio procedemento de limpeza:

```sh
go tool goose -dir db/migrations postgres "$DATABASE_URL" down
go tool goose -dir db/migrations postgres "$DATABASE_URL" status
git restore --staged -- sqlc.yaml db/migrations/00012_tutorial_active_count.sql db/migrations/embed_test.go db/queries/forecast/tutorial_count.sql internal/forecast/targetcount/count.go internal/forecast/postgres/tutorial_count.go internal/forecast/postgres/generated/tutorial_count.sql.go internal/forecast/adminapp/run.go internal/forecast/adminapp/target_count.go internal/forecast/adminapp/help.go tests/integration/tutorial_target_count_test.go docs/reference/cli.md
git restore -- sqlc.yaml db/migrations/embed_test.go internal/forecast/adminapp/run.go internal/forecast/adminapp/help.go docs/reference/cli.md
git clean -nd -- db/migrations/00012_tutorial_active_count.sql db/queries/forecast/tutorial_count.sql internal/forecast/targetcount/count.go internal/forecast/postgres/tutorial_count.go internal/forecast/postgres/generated/tutorial_count.sql.go internal/forecast/adminapp/target_count.go tests/integration/tutorial_target_count_test.go
```

Se a previsualización enumera **só** os ficheiros creados neste exercicio,
repítea con `git clean -fd` no canto de `-nd`. Executa `make generate` para
confirmar a xeración desde as fontes restauradas, `make check` e
`git status --short`. O último comando debe quedar baleiro. Nunca uses un
`git clean` amplo nunha copia con traballo alleo.
