# Área: plataforma

A plataforma é a base común sobre a que se constrúe cada capacidade: o
repositorio, os comandos de Make, o proceso da API coas súas comprobacións de
saúde, a base de datos PostgreSQL con PostGIS e as súas migracións, o cliente
web Nuxt e os gates de calidade.

## Documentos

| Tipo | Documento |
|---|---|
| Titorial | [Cambio de extremo a extremo](../tutorials/end-to-end-change.md) |
| Guía | [Como contribuír](../contributing.md): requisitos, probas de integración e gate público |
| Guía | [Contorno local](../how-to/local-environment.md), [probas](../how-to/run-tests.md), [diagnóstico](../how-to/troubleshooting.md) |
| Guía | [Migración e consulta sqlc](../how-to/add-migration-and-query.md), [contrato OpenAPI](../how-to/change-api-contract.md) |
| Referencia | [Contrato da API HTTP](../../api/openapi.yaml) |
| Referencia | [Esquema da base de datos](../reference/schema.md) |
| Referencia | [API HTTP](../reference/http-api.md), [ambiente](../reference/environment.md), [Make e gates](../reference/make-and-quality.md), [paquetes](../reference/packages.md) |
| Explicación | [Arquitectura](../explanation/architecture.md), [dispoñibilidade](../explanation/readiness.md), [límite público](../explanation/public-boundary.md) |

## Código

- [`cmd/api`](../../cmd/api): proceso da API.
- [`internal/platform`](../../internal/platform): configuración, base de datos,
  servidor HTTP e ciclo de vida do proceso.
- [`internal/health`](../../internal/health): comprobacións de vida e
  dispoñibilidade.
- [`db/migrations`](../../db/migrations): migracións SQL incrustadas no binario.
- [`api`](../../api): contrato OpenAPI e a súa xeración.
- [`web`](../../web): cliente web estático.
- [`scripts`](../../scripts): comprobacións do gate público.

Volver á [documentación](../README.md).
