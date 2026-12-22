# Resolver problemas frecuentes

[English](../en/how-to/troubleshooting.md)

## Docker non responde ou a base non arranca

En macOS, comproba que Colima está activo e que Docker contesta:

```sh
colima status
docker info
docker compose -f deploy/dev/compose.yaml ps
```

Se o contedor non está levantado, lanza `make dev-db`. Se o porto `55432` está ocupado, mira que proceso o usa antes de parar nada. En Apple Silicon, a imaxe PostGIS emulada tarda algo máis en quedar lista.

## A API responde `unavailable` en readiness

Liveness só confirma que o proceso segue vivo. Readiness require conexión a PostgreSQL e a versión exacta da migración incrustada no binario. Revisa a base e aplica as migracións pendentes:

```sh
docker compose -f deploy/dev/compose.yaml ps
make migrate
```

Se a base está nunha versión posterior á do binario, recompila a API desde a mesma revisión que as migracións. Consulta a [explicación de readiness](../explanation/readiness.md) para ver cada estado.

## O gate detecta saída xerada desactualizada

Edita sempre a fonte do xerador, nunca os ficheiros xerados. Rexenera e revisa o diff antes de repetir o gate:

```sh
make generate
git diff -- api/openapi.yaml db/queries internal/generated web/generated
make check-generated
```

Se non querías cambiar o contrato nin as consultas, revisa que fonte ou versión de ferramenta variou antes de aceptar o diff. A [referencia de Make](../reference/make-and-quality.md) explica que revisa o gate.
