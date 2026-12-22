# Area: platform

[Galego](../../areas/platform.md)

The platform is the shared foundation under every capability: repository layout, Make commands, the API process and health checks, PostgreSQL/PostGIS with migrations, the Nuxt web client, and quality gates.

## Documents

| Type | Document |
|---|---|
| Tutorial | [End-to-end change](../tutorials/end-to-end-change.md) |
| Guide | [Contributing](../contributing.md): prerequisites, integration tests, and public gate |
| Guide | [Local environment](../how-to/local-environment.md), [tests](../how-to/run-tests.md), [troubleshooting](../how-to/troubleshooting.md) |
| Guide | [Migration and sqlc query](../how-to/add-migration-and-query.md), [OpenAPI contract](../how-to/change-api-contract.md) |
| Reference | [HTTP API contract](../../../api/openapi.yaml) |
| Reference | [Database schema](../reference/schema.md) |
| Reference | [HTTP API](../reference/http-api.md), [environment](../reference/environment.md), [Make and gates](../reference/make-and-quality.md), [packages](../reference/packages.md) |
| Explanation | [Architecture](../explanation/architecture.md), [readiness](../explanation/readiness.md), [public boundary](../explanation/public-boundary.md) |

## Code

- [`cmd/api`](../../../cmd/api): API process.
- [`internal/platform`](../../../internal/platform): configuration, database, HTTP server, and process lifecycle.
- [`internal/health`](../../../internal/health): liveness and readiness checks.
- [`db/migrations`](../../../db/migrations): SQL migrations embedded in the binary.
- [`api`](../../../api): OpenAPI contract and generation config.
- [`web`](../../../web): static web client.
- [`scripts`](../../../scripts): public gate checks.

Back to [documentation](../README.md).
