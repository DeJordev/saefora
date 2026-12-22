# Area: forecast

[Galego](../../areas/forecast.md)

This area downloads the 1 km WRF forecast from MeteoSIX for active targets, normalizes it into canonical variables, and keeps it in a longitudinal archive. It also serves ephemeral point queries for any coordinate in Galicia without storing the queried coordinate. Target management, sync, and pruning run from the command line; public evaluations are served through the HTTP API and web app.

## Documents

| Type | Document |
|---|---|
| Tutorial | [First forecast archive](../tutorials/first-forecast-archive.md) |
| Guide | [Targets](../how-to/manage-forecast-targets.md), [sync](../how-to/run-sync.md), [point query and prune](../how-to/point-query-and-prune.md) |
| Guide | [Add a use case](../how-to/add-use-case.md) |
| Reference | [Forecast operations](../reference/cli.md) |
| Reference | [Schema: forecast targets](../reference/schema.md#forecast-targets) |
| Reference | [Schema: forecast archive](../reference/schema.md#forecast-archive) |
| Reference | [Schema: model runs and operations](../reference/schema.md#model-runs-and-operations) |
| Reference | [Schema: point-query cache](../reference/schema.md#point-query-cache) |
| Reference | [CLI](../reference/cli.md), [variables and units](../reference/weather-variables.md), [controlled values](../reference/schema.md#controlled-values) |
| Reference | [Glossary](../reference/glossary.md) |
| Explanation | [Model](../explanation/forecast-model.md), [sync](../explanation/sync-and-promotion.md), [target lifecycle](../explanation/target-lifecycle.md), [point cache](../explanation/point-cache-and-privacy.md), [retention](../explanation/retention.md), [normalization](../explanation/meteosix-normalization.md), [jobs](../explanation/operation-jobs.md) |

## Code

- [`cmd/worker`](../../../cmd/worker) and [`cmd/admin`](../../../cmd/admin): forecast commands.
- [`internal/forecast`](../../../internal/forecast): shared domain types and ports, with each use case in a direct subpackage: [`targets`](../../../internal/forecast/targets), [`ingestion`](../../../internal/forecast/ingestion), [`sync`](../../../internal/forecast/sync), [`reads`](../../../internal/forecast/reads), [`pointquery`](../../../internal/forecast/pointquery), [`operations`](../../../internal/forecast/operations), and [`prune`](../../../internal/forecast/prune).
- Adapters: [`meteosix`](../../../internal/forecast/meteosix) and [`postgres`](../../../internal/forecast/postgres). Command wiring: [`adminapp`](../../../internal/forecast/adminapp) and [`workerapp`](../../../internal/forecast/workerapp).

Back to [documentation](../README.md).
