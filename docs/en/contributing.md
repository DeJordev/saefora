# Contributing

[Galego / Castellano](../contributing.md)

Sae Fora runs in production and we accept small, verifiable changes that belong to an approved task.

## Prerequisites

Local development requires a Compose-compatible container runtime such as Colima or Docker Desktop.

The PostGIS image is published only for `linux/amd64`. On Apple Silicon Macs it runs under emulation; that is expected and matches production.

`make bootstrap` installs the locked web dependencies and Playwright's pinned Chromium without starting any services. Whenever Playwright is upgraded, run `make bootstrap` again to download the matching browser binary.

`make check` never opens a browser. If you are not running end-to-end browser tests, skip the Chromium download with `INSTALL_TEST_BROWSER=0 make bootstrap` (CI does the same).

`make test` passes extra flags to Go unit tests via `GO_TEST_FLAGS`. CI runs with `GO_TEST_FLAGS=-race` to catch data races; do the same locally when changing concurrent code.

To run the integration suite from an empty database volume:

```sh
docker compose -f deploy/dev/compose.yaml down -v
make dev-db
make migrate
make test-integration
```

To run only a subset, pass a `go test -run` pattern in `RUN`, for example `make test-integration RUN='TestForecastRead(Current|Exact)'`. The target still supplies `DATABASE_URL` and the fixed flags, running packages one at a time because they share the same database.

### Forecast operations

The CLI commands, flags, outputs, and exit codes are documented in the [CLI reference](reference/cli.md) and the [forecast sync guide](how-to/run-sync.md).

## Public quality gate

GitHub Actions runs the public gate on every pull request and every push to `main`. It only holds `contents: read`: no secrets, environments, deploy permissions, or SSH access.

`make check` verifies generated output, the public boundary, documentation, lint checks, tests, and builds. `make check-generated` regenerates contract and query code and checks that tracked files did not move. `make check-boundary` verifies that no tracked filename matches the private exclusions in `.gitignore` and no tracked content exposes credentials or private planning markers. `make check-docs` checks relative Markdown links, anchors, and schema diagrams.

`make lint` checks Go formatting and `vet`, frontend lint and types, and (via `make lint-go`) Go size and complexity limits using the `golangci-lint` pinned in `tools/golangci-lint/go.mod`: 300 lines per file, 40 lines per function excluding comments, and cyclomatic complexity of 10. Generated code is excluded, and `_test.go` files are only checked for complexity. Every `//nolint` directive must name the analyzer and explain why in the comment.

## Before proposing a change

1. Check that your diff contains no credentials, private provider responses, or personal data.
2. When changing visible UI text, keep all five published languages (`gl`, `es`, `en`, `fr`, `de`) semantically aligned, using Galician as the source.
3. Do not add dependencies, external services, or license changes without an explicit decision.
4. Do not copy internal product or planning documents (contracts, tasks, skills, or prompts) into this repository.

Run `make help` to see all stable Make targets, and check the [English README](../../README.en.md) for the local setup flow.
