# Change the OpenAPI contract

[Galego](../../how-to/change-api-contract.md)

Every public API change starts in [`api/openapi.yaml`](../../../api/openapi.yaml), which defines the full contract: health, forecast status, routes, route evaluation, location evaluations, geographic name search and resolution, and historical observations. Before editing, decide the response shape, error cases, and caching behavior. Breaking changes require an explicit decision.

1. Add or edit the path, operation, and schemas in `api/openapi.yaml`. Keep `operationId`, descriptions, and response definitions complete, with no external references.
2. Regenerate the strict Go server and the TypeScript client with the pinned toolchain.
3. Implement the handler, update the client consumer, and adjust contract tests and the [HTTP reference](../reference/http-api.md) in the same change.

```sh
make generate
git diff -- api/openapi.yaml internal/generated web/generated
make check-generated
make check
```

`make generate` validates the contract before writing outputs. Review the diff of both generated outputs and never edit them by hand. `make check` verifies tests, types, and the static build. If the change uses persistence, also run the [integration tests](run-tests.md) against a migrated database.
