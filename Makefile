SHELL := /bin/sh

GO ?= go

# The contract is embedded as a deflate-compressed blob, so the exact compiler
# that runs the generator decides its bytes. The `go` directive alone cannot pin
# that: it states a minimum, so any newer local Go satisfies it and produces a
# different blob than CI. A `toolchain` line cannot either, because Go honours
# it only to upgrade, and Go removes it as redundant when it matches `go`.
# Reusing that directive's exact patch version as GOTOOLCHAIN keeps generation
# reproducible across machines, and go.mod stays its single declaration, read
# here and by the workflow's setup-go step.
export GOTOOLCHAIN := go$(shell awk '/^go /{print $$2}' go.mod)
NPM ?= npm
DOCKER_COMPOSE ?= docker compose
DATABASE_URL ?= postgres://saefora:development-only@127.0.0.1:55432/saefora?sslmode=disable

# Extra flags for the Go unit-test run. CI exports `-race` so the public gate
# detects data races while local runs stay fast. Integration tests keep their
# own fixed flags because CI does not run them.
GO_TEST_FLAGS ?=

# Optional `go test -run` pattern for `test-integration`, so a focused run still
# receives DATABASE_URL and the suite's fixed flags. Empty runs the whole suite.
# The pattern is single-quoted in the recipe and must not contain `'`.
RUN ?=

# Per-package bound for `test-integration`: go test applies it to each test
# binary, and the target runs the packages one after another, so it does not
# bound the whole run. tests/integration imports and validates many routes
# against emulated PostGIS and outgrows go test's 10-minute default; it took
# about 63 minutes on 2026-11-23 (the full serial run about 65), so the full
# suite needs a larger value such as 90m. A hung test still fails at this bound.
INTEGRATION_TIMEOUT ?= 45m

# Set to 0 to bootstrap without Playwright's Chromium. `check` never launches a
# browser, so CI skips the download; the E2E suite requires the default.
INSTALL_TEST_BROWSER ?= 1

.DEFAULT_GOAL := help

.PHONY: help bootstrap dev-db migrate generate test test-integration lint lint-go build check check-generated check-boundary check-docs dev

help:
	@printf '%s\n' \
		'bootstrap         Download pinned Go tools, web dependencies and the test Chromium binary' \
		'dev-db            Start the development PostgreSQL/PostGIS service' \
		'migrate           Apply development database migrations' \
		'generate          Regenerate contract and query code' \
		'test              Run backend, frontend and script test suites' \
		'test-integration  Run database and API integration tests (RUN=<pattern> filters)' \
		'lint              Check Go formatting, vetting, size and complexity, and frontend lint/types' \
		'lint-go           Check only Go size and complexity with the pinned golangci-lint' \
		'build             Build Go commands and prerender the web client' \
		'check             Run generation drift, the public boundary, docs, lint, tests and builds' \
		'check-generated   Regenerate and prove the tracked output did not move' \
		'check-boundary    Prove no tracked name or content exposes private material' \
		'check-docs        Prove Markdown links resolve and schema diagrams name every table' \
		'dev               Run local API and web development processes'

bootstrap:
	@command -v "$(GO)" >/dev/null 2>&1 || { echo 'Go is required (see go.mod).' >&2; exit 2; }
	$(GO) mod download
	$(GO) mod download -modfile=tools/golangci-lint/go.mod
	$(GO) mod download -modfile=tools/caddy/go.mod
	@command -v "$(NPM)" >/dev/null 2>&1 || { echo 'npm is required (see .node-version).' >&2; exit 2; }
	"$(NPM)" --prefix api/generation ci --ignore-scripts
	@if [ -f web/package-lock.json ]; then \
		"$(NPM)" --prefix web ci --ignore-scripts; \
		if [ "$(INSTALL_TEST_BROWSER)" = 1 ]; then \
			"$(NPM)" --prefix web exec playwright -- install chromium; \
		else \
			echo 'INSTALL_TEST_BROWSER=0; skipping the Chromium download.'; \
		fi; \
	else \
		echo 'Web scaffold not present yet; skipping npm install.'; \
	fi

dev-db:
	$(DOCKER_COMPOSE) -f deploy/dev/compose.yaml up -d --wait postgres

# Refuses any destination but a loopback host. An exported production
# DATABASE_URL would otherwise turn this routine command into a remote schema
# mutation. Set ALLOW_REMOTE_MIGRATE=1 to migrate a remote database on purpose.
migrate:
	@target="$$(printf '%s' "$(DATABASE_URL)" | sed -e 's|^[^:]*://||' -e 's|^.*@||' -e 's|[/?].*$$||')"; \
	test -n "$$target" || { echo 'DATABASE_URL is empty.' >&2; exit 2; }; \
	host="$${target%:*}"; \
	echo "Migrating $$target"; \
	case "$$host" in \
		127.0.0.1|localhost|::1|'[::1]') ;; \
		*) test "$${ALLOW_REMOTE_MIGRATE:-}" = 1 || { \
			echo "Refusing to migrate non-loopback host $$host. Set ALLOW_REMOTE_MIGRATE=1 to override." >&2; \
			exit 2; \
		};; \
	esac
	$(GO) tool goose -dir db/migrations postgres "$(DATABASE_URL)" up

# Validates the contract before generating from it. The generators only reject
# documents they cannot load, so an invalid contract would otherwise reach
# clients unnoticed.
generate:
	$(GO) run ./api/generation/validate api/openapi.yaml
	$(GO) tool oapi-codegen --config api/generation/oapi-codegen.yaml api/openapi.yaml
	$(GO) tool oapi-codegen --config api/generation/oapi-codegen-spec.yaml api/openapi.yaml
	"$(NPM)" --prefix api/generation run generate
	"$(NPM)" --prefix api/generation run check
	$(GO) tool sqlc generate

test:
	@packages="$$($(GO) list -e ./... 2>/dev/null)"; \
	if [ -n "$$packages" ]; then \
		$(GO) test $(GO_TEST_FLAGS) ./...; \
	else \
		echo 'Go packages not present yet; skipping backend tests.'; \
	fi
	./scripts/check-generated.test.sh
	./scripts/check-public-content.test.sh
	sh ./scripts/check-private-planning-content.test.sh
	./scripts/check-doc-links.test.sh
	./scripts/check-schema-diagrams.test.sh
	./deploy/host-config.test.sh
	./deploy/systemd/notify-failure.test.sh
	./deploy/scripts/activate.test.sh
	./deploy/scripts/regenerate.test.sh
	./deploy/scripts/notify-indexnow.test.sh
	./deploy/scripts/deploy.test.sh
	./deploy/backup/backup.test.sh
	./deploy/bootstrap/provision-vps.test.sh
	@if [ -f web/package.json ]; then "$(NPM)" --prefix web test; fi

# Integration tests live in tests/integration or, behind the `integration`
# build tag, beside the internal use case they prove. `-p 1` runs one package
# at a time: every package shares one database and global rows such as the
# observed forecast run, so concurrent packages break each other's fixtures.
test-integration:
	DATABASE_URL="$(DATABASE_URL)" $(GO) test -p 1 -count=1 -timeout $(INTEGRATION_TIMEOUT) -tags=integration $(if $(RUN),-run '$(RUN)') ./tests/integration/... ./internal/...

lint: lint-go
	@files="$$(git ls-files '*.go')"; \
	if [ -n "$$files" ]; then \
		unformatted="$$(gofmt -l $$files)"; \
		test -z "$$unformatted" || { printf 'Unformatted Go files:\n%s\n' "$$unformatted" >&2; exit 1; }; \
	fi
	@packages="$$($(GO) list -e ./... 2>/dev/null)"; \
	if [ -n "$$packages" ]; then $(GO) vet ./...; fi
	@if [ -f web/package.json ]; then \
		"$(NPM)" --prefix web run lint; \
		"$(NPM)" --prefix web run typecheck; \
	fi

# The linter's dependency graph lives in its own modfile so it never enters
# the application's go.mod/go.sum.
lint-go:
	$(GO) tool -modfile=tools/golangci-lint/go.mod golangci-lint run ./...

build:
	@test -d cmd || { echo 'Go commands become available in Tasks 5 and 6.' >&2; exit 2; }
	@test -f web/package.json || { echo 'Web build becomes available in Task 9.' >&2; exit 2; }
	$(GO) build ./cmd/...
	"$(NPM)" --prefix web run build

# Owns the moment generation runs so it can hash the generated output on both
# sides of it. `check` calls this instead of depending on `generate`, which is
# why the script re-enters that target rather than repeating the generators.
check-generated:
	MAKE="$(MAKE)" ./scripts/check-generated.sh

# Keeps `.gitignore` the single written denylist: the script enumerates no
# pattern of its own, so the two cannot drift apart.
check-boundary:
	./scripts/check-public-boundary.sh
	./scripts/check-public-content.sh
	./scripts/check-private-planning-content.sh

check-docs:
	./scripts/check-doc-links.sh
	./scripts/check-schema-diagrams.sh

check: check-generated check-boundary check-docs lint test build

dev:
	@test -d cmd/api && test -f web/package.json || { echo 'dev becomes available after Tasks 5 and 9.' >&2; exit 2; }
	@echo 'Concurrent development processes will be wired in Task 9.' >&2
	@exit 2
