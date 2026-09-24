# Xestionar obxectivos de predición

Traballa cunha base de desenvolvemento migrada e exporta `DATABASE_URL` no
ambiente, como na [guía local](local-environment.md). As ordes `go run` len o
ambiente do proceso: non cargan `.env` automaticamente. Usa unha procedencia
real fóra das probas; `docs-example` e `walkthrough` son só para unha base
local descartable.

Rexistra unha referencia cunha coordenada WGS 84 e comproba a asociación:

```sh
go run ./cmd/admin forecast target register --source-capability docs-example --source-reference walkthrough --latitude 43 --longitude -8
go run ./cmd/admin forecast target list
```

Repetir `register` coa mesma coordenada é idempotente. Para movela, repite a
orde coa mesma procedencia e outra coordenada; ábrese unha revisión e os datos
anteriores seguen asociados á coordenada antiga:

```sh
go run ./cmd/admin forecast target register --source-capability docs-example --source-reference walkthrough --latitude 43.1 --longitude -8.1
go run ./cmd/admin forecast target list --state all
```

Para deixar de monitorizar temporalmente esa referencia e despois recuperala:

```sh
go run ./cmd/admin forecast target deactivate --source-capability docs-example --source-reference walkthrough
go run ./cmd/admin forecast target list
go run ./cmd/admin forecast target list --state all
go run ./cmd/admin forecast target reactivate --source-capability docs-example --source-reference walkthrough
```

`reactivate` usa a última coordenada rexistrada. Para cambiala de novo, usa
`register`. `deactivate` e `reactivate` son idempotentes; non eliminan o
arquivo. A [referencia da CLI](../reference/cli.md) detalla argumentos e
saídas, e o [ciclo da referencia](../explanation/target-lifecycle.md) explica
o historial.
