# Make targets and quality gates

[Galego](../../reference/make-and-quality.md)

The [`Makefile`](../../../Makefile) is the single source of truth; run `make help` for the current list. The targets you will use most often are:

| Target | What it does |
|---|---|
| `bootstrap` | Downloads pinned Go tools (including Caddy), npm dependencies, and the test Chromium binary. |
| `dev-db`, `migrate` | Starts local PostgreSQL/PostGIS and applies migrations. |
| `generate` | Validates OpenAPI and regenerates Go code, the TypeScript client, and sqlc queries. |
| `test`, `test-integration` | Runs unit and script tests; integration tests run against the local DB one package at a time. |
| `lint`, `build` | Checks formatting, analysis, and types, then builds Go binaries and prerenders the web client. |
| `check` | Runs generation drift, public boundary, docs, lint, tests, and builds. |
| `check-generated`, `check-boundary`, `check-docs` | Individual checks included in `check`. |
| `dev` | Reserved stub: reports that concurrent local startup is not wired yet. |

Set `INSTALL_TEST_BROWSER=0` to skip downloading Chromium during bootstrap. `RUN` filters integration tests with `go test -run`, and `GO_TEST_FLAGS` passes extra flags to Go unit tests in `make test`. `make migrate` refuses non-loopback hosts unless you explicitly pass `ALLOW_REMOTE_MIGRATE=1`.

CI runs `make check` on every pull request and push to `main` with read-only permissions. Integration tests and live provider checks are separate commands.

Back to the [reference index](README.md).
