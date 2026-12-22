# Engadir unha migración e unha consulta sqlc

[English](../en/how-to/add-migration-and-query.md)

Parte da raíz do repositorio cunha base local migrada e `DATABASE_URL` exportada segundo a [referencia de ambiente](../reference/environment.md). Comproba a última versión aplicada antes de crear o ficheiro seguinte:

```sh
go tool goose -dir db/migrations postgres "$DATABASE_URL" status
```

Crea `db/migrations/<versión>_<nome>.sql` cun número novo e seccións `-- +goose Up` e `-- +goose Down`. As migracións compartidas son só de engadido: non edites unha existente. Fai que `Down` desfaga o cambio se é seguro; se implica perda de datos, define antes a estratexia de migración e recuperación.

Escribe a consulta en `db/queries/`, dentro da carpeta da capacidade. Para predición, usa `db/queries/forecast/`; se creas un ficheiro novo, engádeo a `queries` en [`sqlc.yaml`](../../sqlc.yaml). Usa parámetros de sqlc (como `sqlc.arg(nome)`) e un encabezado `-- name: NomeDaConsulta :one` ou o tipo de retorno axeitado. Mira os ficheiros existentes para seguir o mesmo estilo.

Se a migración engade unha táboa, actualiza os diagramas tanto en [`docs/reference/schema.md`](../reference/schema.md) como en [`docs/en/reference/schema.md`](../en/reference/schema.md). Despois aplica e rexenera:

```sh
make migrate
make generate
git diff -- db/migrations db/queries sqlc.yaml internal/forecast/postgres/generated docs/reference/schema.md docs/en/reference/schema.md
```

Revisa o diff xerado e non edites `internal/forecast/postgres/generated` á man. Conecta a consulta desde o adaptador da capacidade, engade unha proba de integración que verifique o resultado (e o rollback se é seguro), e executa a proba e o gate:

```sh
make test-integration RUN='TestForecastRead(Current|Exact)'
make check
```

Substitúe o patrón de exemplo polo nome da túa proba. `make check` verifica que a xeración é reproducible e que os diagramas de esquema en galego e inglés coinciden coas táboas das migracións (as migracións seguen sendo a fonte exacta das columnas).
