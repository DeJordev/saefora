# Engadir unha migración e unha consulta sqlc

Comeza na raíz do repositorio cunha base de desenvolvemento propia e migrada.
Define `DATABASE_URL` coa URL desa base, como indica a
[referencia do ambiente](../reference/environment.md).
Comproba a última versión antes de crear o ficheiro seguinte:

```sh
go tool goose -dir db/migrations postgres "$DATABASE_URL" status
```

Engade un ficheiro `db/migrations/<versión>_<nome>.sql` cunha versión numérica
nova, `-- +goose Up` e `-- +goose Down`. As migracións xa compartidas son
append-only: non edites unha anterior. Fai que `Down` desfaga o cambio cando
sexa seguro; se a transformación perde datos, resolve primeiro a estratexia
de migración e recuperación.

Escribe a consulta SQL no ficheiro da capacidade baixo `db/queries/`. Para a
predición, usa `db/queries/forecast/`; se creas un ficheiro novo, engádeo á
lista `queries` de [`sqlc.yaml`](../../sqlc.yaml). Usa parámetros de sqlc,
como `sqlc.arg(nome)`, e un encabezado `-- name: NomeDaConsulta :one` ou o
tipo de resultado que corresponda. Revisa os exemplos existentes antes de
escoller a forma da consulta.

Actualiza os diagramas de [`schema.md`](../reference/schema.md) se a migración
engade unha táboa. A continuación, aplica e rexenera desde as fontes:

```sh
make migrate
make generate
git diff -- db/migrations db/queries sqlc.yaml internal/forecast/postgres/generated docs/reference/schema.md
```

Revisa o diff xerado; non edites `internal/forecast/postgres/generated` á man.
Conecta a consulta desde o adaptador da capacidade e engade unha proba de
integración que verifique o resultado e o rollback cando sexa seguro. Executa
o patrón desa proba coa base local e remata co gate:

```sh
make test-integration RUN='TestForecastRead(Current|Exact)'
make check
```

Substitúe o patrón de exemplo polo nome da túa proba cando exista. O gate
comproba que a xeración é estable e que as táboas dos diagramas coinciden coas
migracións; as columnas seguen tendo a migración como fonte exacta.
