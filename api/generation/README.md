# Generation tools

Go tools are declared with `tool` directives in `go.mod` and run via `go tool`. This keeps their versions in the module's reproducible dependency graph without depending on global installations.

Initial approved versions:

- `oapi-codegen` 2.8.x for the strict server over `net/http`.
- `sqlc` 1.31.x for typed Go code generated from SQL.
- Goose 3.27.x for SQL migrations.
- `@hey-api/openapi-ts` 0.99.0 for the TypeScript client over Fetch.
- TypeScript 5.9.3 to validate the generated output before the Nuxt application exists.

## Contract validation

`make generate` runs `go run ./api/generation/validate api/openapi.yaml` before any
generator. The generators only reject documents they cannot load: `oapi-codegen`
happily generates from a contract missing `info.version` or a required response
`description`. The validation command loads the document with `kin-openapi`,
rejects external references and reports the first specification violation,
exiting non-zero so an invalid contract never reaches generated clients.

## Route evaluation models

`getRouteEvaluation` references every route evaluation schema
(`RouteEvaluationResponse` and its outcome, forecast, point, window and
evidence unions), so oapi-codegen's default pruning of unreferenced schemas
keeps all of them. A schema that no operation references disappears from the
generated Go models; declare it together with the operation that uses it.

`go test ./api/generation/validate/...` validates complete documents of every
outcome against these schemas, rejects unknown members, missing members, null
arrays, wrong cardinalities, enums and formats, and round-trips each outcome
through the generated Go models.

Two schemas sharing an enum value make oapi-codegen prefix both generated
constants with their type names. `ReadyEvaluation.status` therefore names its
constant through the `x-enum-varnames` extension, so the existing `Ready`
health constant keeps its name. Check the generated diff for renamed
constants whenever a new enum repeats an existing value.

The npm dependencies live in this directory so contract generation does not depend on the future web application manifest. The `js-yaml` `override` pins the patched 4.3.1 version against the denial-of-service advisories in earlier versions.

A tool must never be updated with `@latest`. Every version change will review the release notes, the generated diff and the result of `make check`.
