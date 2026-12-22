# Run tests

[Galego](../../how-to/run-tests.md)

This guide covers the full quality gate, integration tests, web and browser suites, infrastructure tests, and manual live-provider checks. To pick a single check, see [Make and quality gates](../reference/make-and-quality.md).

## Full gate and unit tests

Run the full gate from the repository root before proposing a change:

```sh
make check
```

When touching concurrent code, run Go unit tests with the race detector (matching CI):

```sh
make test GO_TEST_FLAGS=-race
```

The internal shared-admission test for geographic name search and resolution registers cleanup before starting operations, catches early completion before all requests are held, and bounds both wait and cleanup to five seconds (with a separate-process regression test):

```sh
go test -race -count=1 -run 'TestSharedAdmission|TestSearchAndResolutionShareOneOperationLimit' ./internal/locationexperience/resolve
```

## Integration tests (PostgreSQL/PostGIS)

`make check` does not start PostgreSQL or run integration tests. Prepare the local database first, then run the suite:

```sh
make dev-db
make migrate
make test-integration
```

The target runs packages sequentially (`go test -p 1`) because they share one database and global rows (such as the observed forecast run).

`INTEGRATION_TIMEOUT` sets the per-package limit (default 45 minutes). Because packages run serially, the full suite takes longer: on November 23, 2026, `tests/integration` took about 63 minutes on emulated PostGIS and the full suite about 65 minutes. Pass a Go duration to raise it:

```sh
make test-integration INTEGRATION_TIMEOUT=90m
```

To run a subset, pass a `go test -run` pattern in `RUN` (using the same database and flags):

```sh
make test-integration RUN='TestForecastRead(Current|Exact)'
```

### Synthetic keys for spawned processes

Tests that start the API binary (`TestAPIBinary`, `TestRouteExperienceEvaluationBinary`, and browser smoke tests) generate a throwaway `ROUTE_PUBLICATION_TOKEN_KEY` and a synthetic `METEOSIX_API_KEY` on each launch. Keys exported in your shell never reach those processes, and none of them call MeteoSIX (the browser harness checks only the key fingerprint).

### Route sourcing from open sources

Use a disposable, migrated PostgreSQL/PostGIS database without the target route:

- **PR-G 170 (OSM):** `make test-integration RUN=TestRouteSourcingOSM` — serves pinned OSM and MDT25 fixtures locally; covers retry after WCS failure, publication with three forecast targets, idempotent repeat, withdrawal on missing reference, and rejecting a second concurrent sync for the same source.
- **Sigüeiro–Santiago (Xunta):** `make test-integration RUN=TestRouteSourcingXunta` — serves pinned dataset `0049` page/KMZ and MDT25 window locally; covers WCS failure storing nothing, publication with provenance and targets, idempotent repeat, page failure keeping the route, withdrawal via verified inventory, reappearance with the same ID, and per-source/per-dataset locking in `sync-routes`.
- **`--max-new` limit:** `make test-integration RUN=TestRouteSourcingLimit` — verifies against the real catalog that `--max-new` caps additions across datasets, a copied stage in a later dataset counts as a duplicate without consuming the cap, and a capped run never withdraws for absence.

### Route evaluation and max duration

Database-free HTTP tests cover the generated router, production composition, contract validation, privacy, and per-stage cancellation/deadlines (with fakes only for route publication and evaluator):

```sh
go test -race ./internal/routeexperience/publicapi/...
```

Against real PostgreSQL:

- `make test-integration RUN=TestRouteExperienceEvaluation` — publishes real routes and promotes a WRF 1 km run from 2098 (aborts if it already exists, restores the prior promoted run, and removes only its own rows). Includes `Binary` (rejects invalid keys before listening, stays alive without a database, token stability and rotation), `Races` (real substitutions, withdrawals, and expiries between stages), and `Boundaries` (single-connection pool, real deadline waits, cancellation, and 5 s internal limit; per-stage tests expire a controlled context without real timer waits).
- `make test-integration RUN=TestRouteExperienceDuration` — publishes routes in latitude bands 7–10 to test inclusive editorial duration limits, area intersection, filtering before pagination, filter-bound cursors, backward compatibility of older cursors, and eligibility changes across pages.
- `make test-integration RUN=TestRouteExperienceDurationHTTP` — repeats those cases through the generated router and contract validator in bands 11–14 (leading zeros in `maxDurationMinutes`, pages of 2/2/1, generic `400` on changed filters or older cursors).

### Location consultation and privacy

- `make test-integration RUN=TestLocationExperienceHTTP` — real API, PostgreSQL/PostGIS, and local MeteoSIX double (no external calls); covers 2, 4, and 6 h windows through the last fixture instant, categories, indicators, solar gaps, provenance, caching, saturation, and privacy.
- `make test-integration RUN=TestLocationExperiencePrivacyBrowser` — visits generated Galician and Spanish pages (desktop and narrow emulated touch) through pinned Caddy, the production API, controlled sources, the local database, loopback TLS receivers for every external host (IGN cartography and attribution links), and `web/tests/e2e/location-privacy.mjs` (outside `test:e2e`). Requires all four scenarios, cross-checks browser-seen requests against receiver logs and storage, and proves interrupting startup or a scenario leaves no stray Chromium process. Needs `make build` and Chromium; run serially. Local only—does not prove production traffic or the live IGN service.

### Caddy guard and route page generation

- `make test-integration RUN=TestRouteExperienceAvailability` — uses real PostgreSQL and pinned Caddy via [`deploy/caddy/caddytest`](../../../deploy/caddy/caddytest) to verify the internal check (missing, approved draft, published, superseded, withdrawn, exact expiry, shared token, and `503` on failure or real 5 s timeout) and blocking of `/internal`, aliases, encoded paths, and forged headers on GET/HEAD in both languages. Caddy's timeout is not a strict end-to-end 5 s guarantee.
- `make test-integration RUN=TestRouteExperienceGeneratedDetail` — runs `web/scripts/build-routes.mjs` twice (without passing the signing key), confirms outputs differ only by build ID and Nuxt prerender timestamp, tokens never leave the artifacts, and route IDs and names otherwise appear only in the five catalog listings, which link every route. Substitutes, withdraws, and publishes routes, triggers a failed build without swapping `current`, and serves via pinned Caddy to verify facts without JS, `14 h 5 min` rounding, shells, localized `404`, `no-store`, and localized temporary error. Needs Node and `web` dependencies; do not run alongside `make build` (shared Nuxt cache).

### Real-browser smoke tests launched from Go

Run serially; they require `make build` and Chromium (failing instead of skipping) and must not run concurrently with tests mutating the database or archive:

- **Catalogue (`TestRouteExperienceCatalogueBrowserSmoke`):** uses band 15 (fails without deleting if occupied), publishes one bilingual 220 min route and one Galician-only 250 min route, writes a secret-free manifest, and runs `node web/scripts/run-e2e.mjs --smoke-manifest <path>` (5 min timeout, 30 s grace on interrupt). Verifies all rows are cleaned up afterward.

  ```sh
  make test-integration RUN=TestRouteExperienceCatalogueBrowserSmoke
  ```

- **Detail (`TestRouteExperienceDetailBrowserSmoke`):** uses band 16 and WRF 1 km run `2097-06-01T00:00Z` with a fixed clock at `2097-06-01T05:30Z`. Publishes one manual bilingual 220 min route and two synthetic synced routes (Xunta 720 min estimated without description, OSM 120 min with Galician description), seeds 49 h of data with solar records, and asserts over HTTP all 40 windows (23 favorable, 17 unfavorable), 4 h rounding, and absence of private fields in Caddy-served pages. Writes a v1 manifest and runs `node web/scripts/run-detail-e2e.mjs --smoke-manifest <path>`, requiring `Detail smoke browser run verified: detail-smoke 4 tests.`. Limits: 10 min work / 12 min hard cap (30 s grace). Restores the prior promoted run only if it still points to its own (reports conflict otherwise).

  ```sh
  make test-integration RUN=TestRouteExperienceDetailBrowserSmoke
  ```

- **Location (`TestLocationExperienceBrowserSmoke`, in `internal/platform/app`):** composes the real API and PostgreSQL/PostGIS with controlled sources and Caddy, reserves its own run, and writes a public manifest plus a `0600` control file. Launches `web/scripts/run-location-smoke-e2e.mjs` (`web/playwright.location-smoke.config.ts`, 1 worker, no retries, 90 s per test, 8 min total) over `web/tests/support/location-smoke-inventory.mjs`: four keyboard-only desktop (1280 px) journeys in Galician and Spanish (L1 in `location-smoke-coordinate.spec.ts` and L2 in `location-smoke-name.spec.ts`, pausing 1.1 s before Enter submission). Verifies cache reuse, `Cache-Control: no-store`, effective points, and zero leakage; in Galician L1, deletes the cell generation and fails the upstream source to confirm the safe temporary error preserves the prior result and Retry recovers. Requires `Location smoke browser run verified: location-smoke 4 tests.`.

  ```sh
  make test-integration RUN='^TestLocationExperienceBrowserSmoke$' INTEGRATION_TIMEOUT=90m
  ```

## Web unit, static, SEO, and Lighthouse checks

`npm --prefix web test` covers (offline, no browser):

- `web/tests/route-list-client.test.ts` (generated client serialization with mocked `fetch`)
- `web/tests/route-catalogue.test.ts` (loading, empty, success, error, retry, cancel, locale, max duration, out-of-order responses)
- `web/tests/route-catalogue-pagination.test.ts` (auto-loading, cursors, empty last page, retries, focus, stale responses)
- `web/tests/detail-fixtures.test.ts` and `web/tests/route-detail-map.test.ts`
- `web/scripts/verify-static.test.mjs` and `web/scripts/seo-rules.test.mjs` (also runnable directly via `node --test`)

```sh
node --test web/scripts/verify-static.test.mjs web/scripts/seo-rules.test.mjs
```

After `make check` (which builds the site after running unit tests), check the static artifact and SEO rules:

```sh
npm --prefix web run verify-static
node web/scripts/verify-seo.mjs
```

`verify-static` checks language metadata, site shell, home pages free of safety claims or route facts, catalogue shells free of route links, and `/localizacions/` with no query controls and `<noscript>` notice, and that `share-image.png` is a 1200×630 PNG. `verify-seo.mjs` checks unique titles and descriptions, canonicals, alternates for all five published languages (`gl`, `es`, `en`, `fr`, `de`) plus `x-default`, basic Open Graph with the share image, its dimensions and alternative text, a single `h1` without skipped levels, `WebSite` structured data on home pages only, `robots.txt`, that `sitemap.xml` lists exactly the 40 generated section pages, that no other HTML page escapes review (except `200.html` and `404.html`), and that `_nuxt/builds` is absent.

### Lighthouse audit

Audits the output of `npm --prefix web run build` across home, Routes, Locations, Observations, and the four trust pages in all five published languages (`gl`, `es`, `en`, `fr`, `de`), on mobile and desktop. Uses Playwright's Chromium and a loopback fixture API (`web/scripts/audit-fixture-api.mjs`), unless `SAEFORA_AUDIT_API_ORIGIN` points elsewhere. Catalogue and Locations maps request live IGN cartography on hydration, so they require network access and MapLibre startup affects scores. Because scores fluctuate between runs, this stays outside `make check`:

```sh
npm --prefix web run build
npm --prefix web run audit:lighthouse
```

## Full browser suite (Playwright)

Drives the real generated output behind a same-origin proxy and the compiled API:

```sh
make dev-db
make migrate
DATABASE_URL='postgres://saefora:development-only@127.0.0.1:55432/saefora?sslmode=disable' npm --prefix web run test:e2e
```

Playwright discovers only files matched by `testMatch` in `web/playwright.config.ts`:

- `foundation.spec.ts`, `trust-and-methodology.spec.ts`, `visual-system.spec.ts`, `locales.spec.ts` (all five languages: Axe in light and dark themes at 320 and 640 px, keyboard language switching, and no-JS)
- `route-catalogue.spec.ts`, `route-catalogue-map.spec.ts`, `route-catalogue-smoke.spec.ts`
- `route-detail.spec.ts`, `route-detail-states.spec.ts`, `route-detail-navigation.spec.ts`, `route-detail-refresh.spec.ts`, `route-detail-map.spec.ts`, `route-detail-smoke.spec.ts`

Each test carries a scenario tag (`@ready`, `@unavailable`, `@smoke`, `@detail-ready`, or `@detail-smoke`). Without arguments, `test:e2e` performs a **full run**: compares each scenario's JSON report (no retries) against `web/scripts/e2e-execution.mjs`, executes `ready`, `unavailable`, `detail-ready`, and `location`, then runs in order:

1. `go test -v -run '^TestRouteExperienceCatalogueBrowserSmoke$' ./tests/integration/` (`Smoke browser run verified: smoke 2 tests.`)
2. Temporary binary from `go test -c -tags=integration` with `-test.run=^TestRouteExperienceDetailBrowserSmoke$` (`Detail smoke browser run verified: detail-smoke 4 tests.`)
3. Temporary binary from `./internal/platform/app` with `-test.run=^TestLocationExperienceBrowserSmoke$` (`Location smoke browser run verified: location-smoke 4 tests.`)

It ends by printing `Full browser run verified:` with per-scenario counts. Any missing, extra, duplicate, skipped, or retried test fails the run. Interrupting (Ctrl+C or SIGTERM) stops managed processes before exiting.

Whenever you add, rename, or remove a browser test, update `web/scripts/e2e-execution.mjs` in the same change.

### Focused runs

Arguments after `--` pass through to Playwright and turn the run into a focused pass (never triggers Go smoke tests or counts as full acceptance; prints `Focused browser run:`):

```sh
npm --prefix web run test:e2e -- --grep duration
npm --prefix web run test:e2e -- tests/e2e/route-detail.spec.ts
```

Do not pass `--reporter` (the runner needs its JSON report). The `location` runner rejects flags that override config, reporter, retries, or limits (`--config`, `--reporter`, `--retries`, `--repeat-each`, `--timeout`, and similar), so pass filters only (for example `-- --grep 'es:'`).

### Detail runner (`run-detail-e2e.mjs`)

After `make build` and with no other build running:

```sh
node web/scripts/run-detail-e2e.mjs
```

- `detail-ready` (144 tests): starts a test API serving only generation and availability guard checks, builds real pages, and serves them with Caddy; tests then stub the public API directly. Ends with `Detail browser run verified: detail-ready 144 tests.`. Passing arguments (such as `--grep catalogue`) makes it a focused run.
- `detail-smoke` (4 desktop tests): invoked only via `--smoke-manifest <absolute path>` from its Go owner (`E2E_DETAIL_SMOKE_MANIFEST` v1, no unknown fields or Playwright arguments).

The five detail specs (`route-detail.spec.ts`, `route-detail-states.spec.ts`, `route-detail-navigation.spec.ts`, `route-detail-refresh.spec.ts`, `route-detail-map.spec.ts`) run in Galician and Spanish at 1280 and 320 px using `web/tests/support/detail-fixtures.ts`, `detail-evaluations.ts`, and `detail-map-fixtures.ts` (blank map style; tolerates only `net::ERR_ABORTED` on IGN requests when leaving). They cover no-JS HTML, Galician language tagging on Spanish pages, four categories, conditions and snow, missing-run/horizon/over-12 h states, withdrawals, cancellation on navigation, `Europe/Madrid` calendar and autumn DST, catalog restoration on Back, manual refresh/retry/new publication, methodology at 320 px, MapLibre without leaked `Referer`, teardown on unmount, and Axe.

### Location runner (`run-location-e2e.mjs`)

Requires no database, API, Go, or generator—only Chromium (`make bootstrap`) and `web/.output/public` (`make build`):

```sh
node web/scripts/run-location-e2e.mjs
```

Serves static output on loopback (5 000 ms ready/close), fixes the clock at `2026-10-21T07:00:00Z` (09:00 `Europe/Madrid`), answers API calls from `web/tests/support/location-fixtures.ts`, and runs `web/playwright.location.config.ts` (single Chromium project, no retries or service workers, 30 000 ms per test, 180 000 ms total). Pass `--grep 'gl'` for a focused run.

`web/tests/support/location-browser-inventory.mjs` enforces 62 mandatory identities and ends with `Location browser run verified: location 62 tests.`:

- **Wiring and essential coordinate journey (8):** `location-fixtures.spec.ts` (2) and `location-coordinate.spec.ts` C1 (2) across gl/es × `desktop` (1280 px) and `375 px`, plus base journey cases.
- **Conditions and availability (6):** `location-availability.spec.ts` S1–S6 (stale partial run, no favorable windows, missing run, exhausted horizon, reduced duration, temporary failure, busy service).
- **Local calendar (3):** `location-calendar.spec.ts` T1–T3 (midnight crossing, repeated hour on 2026-10-25, nonexistent hour on 2026-03-29 in `Europe/Madrid`).
- **Replacement and refresh (4):** `location-concurrency.spec.ts` R1–R4 (held responses and cancellations on point change, retry, duration change, or refresh).
- **Links and navigation (5):** `location-navigation.spec.ts` N1–N5 (deep link and manual copy fallback, Back/Forward, parameter validation, day without windows, section navigation).
- **Keyboard, Axe, and no-JS (6):** `location-accessibility.spec.ts` K1 and H1/H2 (WCAG 2.0/2.1/2.2 A/AA in emulated Chromium).
- **Name search and resolution (12):** `location-search.spec.ts` Q1 (4), `location-search-failures.spec.ts` Q2–Q5 (4), and `location-name-concurrency.spec.ts` Q6–Q9 (4).
- **Map and keyboard-only name lookup without map (18):** `location-map.spec.ts` M1 (4, projection via `web/tests/support/location-map-input.ts`), `location-map-transitions.spec.ts` M2–M5 (4), `location-map-failures.spec.ts` M6–M9 (4, including `WEBGL_lose_context`), `location-map-focus.spec.ts` M10 (2, 3:1 focus ring contrast), and `location-name-accessibility.spec.ts` K2 (4).

### Catalogue, smoke, and static detail specs

- **`route-catalogue.spec.ts` and `route-catalogue-map.spec.ts`:** use `web/tests/support/catalogue-fixtures.ts` and `catalogue-map-fixtures.ts` (no seeded routes or detail requests). Cover loading, empty, duration filter (any, 2, 4, 6, 8 h), auto-loading, cursors, stale responses, map on open, "Search this area", "View all of Galicia", retry, and Axe.
- **`route-catalogue-smoke.spec.ts`:** reads `E2E_SMOKE_MANIFEST` (accepted only in `smoke`, absolute path, loopback origin), verifies both published routes, and resets to "any duration" using `selectOption` (keystrokes are non-deterministic in Chromium/macOS).
- **`route-detail-smoke.spec.ts`:** reads `E2E_DETAIL_SMOKE_MANIFEST` and verifies on desktop (gl/es) the manual route and both synced routes, day switch, conditions, methodology, real refresh, and Axe.

### Static detail proof (`test:detail-static`)

Database-free: `web/tests/support/detail-harness.mjs` runs a test API, `build:routes`, and Caddy (240 s timeout, SIGKILL after 5 s). Before scenarios, it applies `web/scripts/seo-rules.mjs` across all five published languages. Covers 40 scenarios (`route-detail-evaluation-fixtures.mjs`, `route-detail-page.mjs`, `route-detail-methodology-scenarios.mjs`, `route-navigation-scenarios.mjs`, `route-catalogue-map-scenarios.mjs`, and `route-catalogue-listing-scenarios.mjs`), including 45 routes across three filtered pages, methodology, refresh, withdrawals, four route-map scenarios, four catalogue-map scenarios, and two generated-listing scenarios (without JavaScript and with a failed API):

```sh
npm --prefix web run test:detail-static
```

To add one unintercepted scenario against official IGN cartography (outside the gate due to external network dependency):

```sh
SAEFORA_MAP_OFFICIAL_SMOKE=1 npm --prefix web run test:detail-static
```

**Browser suite limits:** runs only in Chromium (1280 px, 375 px, and 320 px emulated), without other engines, screen readers, or physical touch devices. Cartography is deterministic except under `SAEFORA_MAP_OFFICIAL_SMOKE=1`. Axe covers only part of WCAG and never replaces manual review.

## Caddy guard and production infrastructure

`make check` runs the route guard test ([`deploy/caddy/route-guard.caddy`](../../../deploy/caddy/route-guard.caddy)) with the pinned Caddy in `tools/caddy/go.mod`, requiring no PostgreSQL or global install:

```sh
go test -count=1 ./deploy/caddy/
```

`make test` also runs shell tests for production config and scripts under `deploy/` without a server or database:

- [`deploy/host-config.test.sh`](../../../deploy/host-config.test.sh) — `systemd`, `nftables`, `sshd`, `sysctl`, unattended upgrades, `sudoers`, env templates, and backup account/unit contracts.
- [`deploy/systemd/notify-failure.test.sh`](../../../deploy/systemd/notify-failure.test.sh) — Telegram alerting with `systemctl` and `curl` doubles.
- [`deploy/scripts/deploy.test.sh`](../../../deploy/scripts/deploy.test.sh) and [`deploy/scripts/activate.test.sh`](../../../deploy/scripts/activate.test.sh) — Linux builds, upload, cutover with/without migrations, pre-deploy dump, automatic rollback, `--confirm-db-restore`, and password redaction.
- [`deploy/backup/backup.test.sh`](../../../deploy/backup/backup.test.sh) — forced command, `7/5/12` retention, `restic check`, per-stage alerts, and `--confirm-restore`.
- [`deploy/bootstrap/provision-vps.test.sh`](../../../deploy/bootstrap/provision-vps.test.sh) — runs against `SAEFORA_PROVISION_PREFIX` (rejects non-Debian 13, non-root, invalid keys; safe ordering and idempotency). To test under `dash`:

  ```sh
  TEST_SHELL=dash dash deploy/bootstrap/provision-vps.test.sh
  ```

On the production Debian 13 host as root (uses `openssh-server`, `sudo`, `apt`, `nftables`, `util-linux`, and `systemd` without modifying live state):

```sh
SAEFORA_HOST_VERIFY=1 deploy/host-config.test.sh
```

For a full provisioning rehearsal, use a disposable Debian 13 container with `systemd` as PID 1 and `openssh-server`: `docker run --privileged --cgroupns=host -v /sys/fs/cgroup:/sys/fs/cgroup:rw`, an `ed25519` admin key, and port 22 bound only to loopback. Run `provision-vps.sh` twice, then `deploy.sh --cold-start` (matching container `GOARCH`, with `caddy.env` set to `http://localhost` and `SAEFORA_TLS_POLICY=plain_http`), a third `provision-vps.sh` pass to verify units, and `deploy.sh --auto-web`. Delete the container afterward.

## Live MeteoSIX check (manual)

Outside the gate. Without `METEOSIX_API_KEY`, it skips before opening the network:

```sh
go test -count=1 -tags=live ./tests/provider/...
```

Back to [how-to guides](README.md).
