# Architecture

[Galego](../../explanation/architecture.md)

Sae Fora is one Go module plus a prerendered Nuxt client. The three binaries (`api`, `worker`, and `admin`) share types and adapters but run differently: `api` serves HTTP, while the other two run a command and exit. Production serves the web client as static files.

```mermaid
flowchart LR
    browser[Static web client] --> api[HTTP API]
    api --> health[Health and readiness]
    api --> routes[Public route reads]
    worker[Worker] --> forecast[Forecast use cases]
    admin[Admin] --> forecast
    admin --> editorial[Route editorial control]
    editorial --> postgres
    editorial --> registry[Target registry]
    registry --> postgres
    forecast --> postgres[(PostgreSQL and PostGIS)]
    forecast --> meteosix[MeteoSIX]
    health --> postgres
    routes --> postgres
```

`internal/forecast` holds the provider-independent types and consumer ports. Direct subpackages (`targets`, `ingestion`, `sync`, `reads`, `pointquery`, `operations`, `prune`) implement the use cases; `meteosix` and `postgres` isolate external effects; `adminapp` and `workerapp` wire them for each command. That keeps business rules testable without HTTP, SQL, or live MeteoSIX calls.

The HTTP contract starts in [`api/openapi.yaml`](../../../api/openapi.yaml), which generates the strict Go server and TypeScript client types. Each capability supplies its own handler and the API mounts them on one shared PostgreSQL pool.

`internal/routecatalog` owns the editorial lifecycle, target staging, and public route reads. It talks to the forecast target registry through its interface instead of writing to forecast tables. The public pointer swaps only once the new revision is staged, and retiring old references is durably retryable (see [route lifecycle](route-lifecycle.md)).

`internal/routeexperience` reads published routes and runs the hiking evaluator against them; neither provider depends on it (see [published route evaluation](route-evaluation.md)).

See the [package map](../reference/packages.md) and [HTTP API reference](../reference/http-api.md).
