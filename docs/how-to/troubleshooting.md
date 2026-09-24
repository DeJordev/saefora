# Resolver problemas frecuentes

## Docker non responde ou a base non queda lista

En macOS, comproba que Colima está iniciado e que Docker responde:

```sh
colima status
docker info
docker compose -f deploy/dev/compose.yaml ps
```

Se o contedor non está levantado, executa `make dev-db`. Se o porto `55432`
está ocupado, identifica o proceso antes de cambiar ou parar nada. A imaxe
PostGIS emulada pode tardar máis en arrancar en Apple Silicon.

## A API responde `unavailable` en readiness

Liveness só confirma que o proceso está vivo. Readiness require acceso a
PostgreSQL e a versión exacta de migración incrustada no binario. Comproba a
base e aplica as migracións locais:

```sh
docker compose -f deploy/dev/compose.yaml ps
make migrate
```

Se a base está por diante do binario, recompila a API desde a mesma revisión
que as migracións. A [explicación de readiness](../explanation/readiness.md)
detalla os estados.

## O gate detecta saída xerada diferente

Edita a fonte do xerador, nunca os ficheiros xerados. Rexenera e revisa o diff
antes de volver executar o gate:

```sh
make generate
git diff -- api/openapi.yaml db/queries internal/generated web/generated
make check-generated
```

Se non pretendías cambiar o contrato ou as consultas, identifica a fonte ou a
versión da ferramenta que cambiou antes de conservar esa saída. A
[referencia de Make](../reference/make-and-quality.md) describe o gate.
