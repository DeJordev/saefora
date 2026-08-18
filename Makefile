SHELL := /bin/sh

GO ?= go
NPM ?= npm
DOCKER_COMPOSE ?= docker compose

.DEFAULT_GOAL := help

.PHONY: help bootstrap dev-db migrate generate test test-integration lint build check dev

help:
	@printf '%s\n' \
		'bootstrap         Download pinned Go tools and install reviewed web dependencies' \
		'dev-db            Start the development PostgreSQL/PostGIS service' \
		'migrate           Apply development database migrations' \
		'generate          Regenerate contract and query code' \
		'test              Run backend and frontend unit tests' \
		'test-integration  Run database and API integration tests' \
		'lint              Check Go formatting/vetting and frontend lint/types' \
		'build             Build Go commands and prerender the web client' \
		'check             Run generation, lint, tests and builds' \
		'dev               Run local API and web development processes'

bootstrap:
	@command -v "$(GO)" >/dev/null 2>&1 || { echo 'Go is required (see go.mod).' >&2; exit 2; }
	$(GO) mod download
	@if [ -f web/package-lock.json ]; then \
		command -v "$(NPM)" >/dev/null 2>&1 || { echo 'npm is required (see .node-version).' >&2; exit 2; }; \
		"$(NPM)" --prefix web ci --ignore-scripts; \
	else \
		echo 'Web scaffold not present yet; skipping npm install.'; \
	fi

dev-db:
	@test -f deploy/dev/compose.yaml || { echo 'dev-db becomes available in Task 3.' >&2; exit 2; }
	$(DOCKER_COMPOSE) -f deploy/dev/compose.yaml up -d postgres

migrate:
	@test -d db/migrations || { echo 'migrate becomes available in Task 3.' >&2; exit 2; }
	$(GO) tool goose -dir db/migrations postgres "$(DATABASE_URL)" up

generate:
	@test -f api/openapi.yaml || { echo 'generate becomes available in Task 4.' >&2; exit 2; }
	$(GO) generate ./...

test:
	@if find . -type f -name '*.go' -not -path './vendor/*' -print -quit | grep -q .; then \
		$(GO) test ./...; \
	else \
		echo 'Go packages not present yet; skipping backend tests.'; \
	fi
	@if [ -f web/package.json ]; then "$(NPM)" --prefix web test; fi

test-integration:
	@test -d tests/integration || { echo 'test-integration becomes available in Task 3.' >&2; exit 2; }
	$(GO) test -tags=integration ./tests/integration/...

lint:
	@files="$$(git ls-files '*.go')"; \
	if [ -n "$$files" ]; then \
		unformatted="$$(gofmt -l $$files)"; \
		test -z "$$unformatted" || { printf 'Unformatted Go files:\n%s\n' "$$unformatted" >&2; exit 1; }; \
		$(GO) vet ./...; \
	fi
	@if [ -f web/package.json ]; then \
		"$(NPM)" --prefix web run lint; \
		"$(NPM)" --prefix web run typecheck; \
	fi

build:
	@test -d cmd || { echo 'Go commands become available in Tasks 5 and 6.' >&2; exit 2; }
	@test -f web/package.json || { echo 'Web build becomes available in Task 7.' >&2; exit 2; }
	$(GO) build ./cmd/...
	"$(NPM)" --prefix web run build

check: generate lint test build

dev:
	@test -d cmd/api && test -f web/package.json || { echo 'dev becomes available after Tasks 5 and 7.' >&2; exit 2; }
	@echo 'Concurrent development processes will be wired in Task 7.' >&2
	@exit 2
