# Área: predición

A área de predición descarga a predición WRF de 1 km de MeteoSIX para os
obxectivos de predición activos, normalízaa en variables canónicas e
consérvaa nun arquivo lonxitudinal. Tamén responde consultas puntuais efémeras
para calquera coordenada, sen gardar a coordenada consultada. Hoxe só se opera
desde a liña de comandos.

## Documentos

| Tipo | Documento |
|---|---|
| Titorial | [Primeiro arquivo de predicións](../tutorials/first-forecast-archive.md) |
| Guía | [Obxectivos](../how-to/manage-forecast-targets.md), [sincronización](../how-to/run-sync.md), [consulta puntual e poda](../how-to/point-query-and-prune.md) |
| Guía | [Engadir un caso de uso](../how-to/add-use-case.md) |
| Referencia | [Operacións de predición](../reference/cli.md) |
| Referencia | [Esquema: obxectivos de predición](../reference/schema.md#obxectivos-de-predición) |
| Referencia | [Esquema: arquivo de predicións](../reference/schema.md#arquivo-de-predicións) |
| Referencia | [Esquema: execucións e operacións](../reference/schema.md#execucións-e-operacións) |
| Referencia | [Esquema: caché de consultas puntuais](../reference/schema.md#caché-de-consultas-puntuais) |
| Referencia | [CLI](../reference/cli.md), [variables e unidades](../reference/weather-variables.md), [valores controlados](../reference/schema.md#valores-controlados) |
| Referencia | [Glosario](../reference/glossary.md) |
| Explicación | [Modelo](../explanation/forecast-model.md), [sincronización](../explanation/sync-and-promotion.md), [referencias](../explanation/target-lifecycle.md), [caché puntual](../explanation/point-cache-and-privacy.md), [retención](../explanation/retention.md), [normalización](../explanation/meteosix-normalization.md), [traballos](../explanation/operation-jobs.md) |

## Código

- [`cmd/worker`](../../cmd/worker) e [`cmd/admin`](../../cmd/admin): comandos
  de predición.
- [`internal/forecast`](../../internal/forecast): tipos de dominio e portos
  compartidos. Cada caso de uso é un subpaquete directo:
  [`targets`](../../internal/forecast/targets),
  [`ingestion`](../../internal/forecast/ingestion),
  [`sync`](../../internal/forecast/sync),
  [`reads`](../../internal/forecast/reads),
  [`pointquery`](../../internal/forecast/pointquery),
  [`operations`](../../internal/forecast/operations) e
  [`prune`](../../internal/forecast/prune).
- Adaptadores: [`meteosix`](../../internal/forecast/meteosix) e
  [`postgres`](../../internal/forecast/postgres). Composición dos comandos:
  [`adminapp`](../../internal/forecast/adminapp) e
  [`workerapp`](../../internal/forecast/workerapp).

Volver á [documentación](../README.md).
