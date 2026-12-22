# Liveness, readiness, and schema version

[Galego](../../explanation/readiness.md)

`/api/v1/health/live` reports that the HTTP process is answering, even if PostgreSQL is down. `/api/v1/health/ready` checks PostgreSQL and requires the latest applied Goose migration to match the exact version embedded in the binary; a schema that is behind or ahead returns `503`.

Readiness times out after two seconds. Expected dependency failures return a generic response with no URLs, versions, or database details. Both endpoints send `Cache-Control: no-store`.

At startup, the process validates its embedded migrations and creates the pool lazily without pinging PostgreSQL, so liveness stays up during database outages. See the [HTTP API reference](../reference/http-api.md) for exact payloads.

The Service status page checks readiness and the [promoted forecast run](../reference/http-api.md#forecast-archive-status) separately. An old forecast never fails readiness.
