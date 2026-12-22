# Xestionar obxectivos de predición

[English](../en/how-to/manage-forecast-targets.md)

Usa unha base migrada con `DATABASE_URL` exportada (como na [guía local](local-environment.md)); `go run` non carga `.env`. `docs-example` e `walkthrough` son só para probas locais descartables.

Rexistra unha referencia WGS 84 e comproba que queda activa:

```sh
go run ./cmd/admin forecast target register --source-capability docs-example --source-reference walkthrough --latitude 43 --longitude -8
go run ./cmd/admin forecast target list
```

Repetir `register` coa mesma coordenada é idempotente. Se cambias a coordenada, ábrese unha revisión nova e os datos previos seguen ligados á antiga:

```sh
go run ./cmd/admin forecast target register --source-capability docs-example --source-reference walkthrough --latitude 43.1 --longitude -8.1
go run ./cmd/admin forecast target list --state all
```

Para pausar e reactivar a referencia:

```sh
go run ./cmd/admin forecast target deactivate --source-capability docs-example --source-reference walkthrough
go run ./cmd/admin forecast target list
go run ./cmd/admin forecast target list --state all
go run ./cmd/admin forecast target reactivate --source-capability docs-example --source-reference walkthrough
```

`reactivate` retoma a última coordenada rexistrada (usa `register` para cambiala). Ambos comandos son idempotentes e non borran o arquivo. Consulta a [CLI](../reference/cli.md) e o [ciclo da referencia](../explanation/target-lifecycle.md).
