# Area: route catalog

[Galego](../../areas/routes.md)

The catalog stores curated hiking routes in Galicia. Importing is private: only an explicitly validated, approved, and published revision (or one admitted by open-source route sync) appears in the API. The catalog does not evaluate weather or certify access or safety. To browse routes and details in the browser, see [check weather windows for a route](../how-to/consult-route-windows.md).

## Documents

| Type | Document |
|---|---|
| Tutorial | [First local route publication](../tutorials/first-route-publication.md) |
| Guide | [Check weather windows for a route](../how-to/consult-route-windows.md), [manage the editorial route lifecycle](../how-to/manage-routes.md), [generate static route pages](../how-to/generate-route-pages.md) |
| Explanation | [Revisions, publishing, and recovery](../explanation/route-lifecycle.md), [route detail](../explanation/route-detail.md), [shareable navigation](../explanation/route-navigation.md), [cartography](../explanation/route-cartography.md) |
| Reference | [CLI](../reference/cli.md#editorial-route-review), [HTTP API](../reference/http-api.md), [schema](../reference/schema.md#route-catalog) |
| Reference | [Glossary](../reference/glossary.md), [package map](../reference/packages.md) |

## Code

- [`internal/routecatalog`](../../../internal/routecatalog): catalog types; `gpx` and `geography` validate input and full track geometry.
- `drafts`, `readiness`, `duplicates`, and `review`: drafts and editorial review.
- `staging`, `publication`, and `reconcile`: forecast target staging, publication, and withdrawal recovery.
- `publicroute` and `publicapi`: public reading and HTTP; `postgres` handles persistence and `adminapp` wires commands.
- [`internal/routeexperience`](../../../internal/routeexperience): `evaluate` evaluates a coherent published revision, `publicapi` maps it to the public contract, `publicationtoken` derives the publication token, and `availability` answers the static guard.

The forecast registry holds target coordinates and references; the catalog owns point meaning and Galicia eligibility.

## Web experience

[`web/app/routeexperience`](../../../web/app/routeexperience) consumes the public API in the browser.

### Catalog and filters

- `RouteCatalogue.vue` and `useRouteCataloguePages.ts` load the full catalog in `limit=100` chunks following `nextCursor` under one `AbortController` (no repeated cursors, defensive cap of 20 chunks).
- `UiDataTable` (`catalogue-table.ts`) shows name, exact editorial duration (220 min = `3 h 40 min`), distance, ascent, and origin. Stages add their Camino next to the name. It searches by name (display or source), Camino, code, and origin, sorts all five columns (`aria-sort`), and paginates 10, 25, or 50 rows client-side with no extra requests. Non-Galician UIs use the reviewed translation or Galician tagged with `lang="gl"`.
- The "Maximum duration" selector accepts any duration or up to 2, 4, 6, or 8 h (120, 240, 360, 480 min), filtering server-side against unrounded editorial duration. Changing it cancels any in-flight load and restarts from the first page while keeping focus.
- If a later chunk fails, already loaded routes stay visible with "Retry" resuming from that exact cursor (or "Load remaining" when hitting the chunk cap). Each reload re-checks eligibility (not a snapshot).
- Applied `bbox` and `maxDurationMinutes` filters live in the URL ([parameters](../explanation/route-navigation.md)). Malformed params are announced and stripped via `replaceState`. Returning from a detail page in the same tab restores list, position, and focus without refetching ([returning to the catalog](../explanation/route-navigation.md#returning-to-the-catalog)).
- `RouteCatalogueMap.vue` is collapsible and plots approximate markers for loaded routes with explicit area search ([cartography](../explanation/route-cartography.md)).

### Pages, chrome, and printing

- All five catalog entries (`/rutas/`, `/es/rutas/`, `/en/routes/`, `/fr/itineraires/`, `/de/routen/`) prerender a shell with no route data or links in the base build (verified by `npm --prefix web run verify-static`). In a release with routes they include a table linking every route with its name, duration, distance, and ascent, usable without JavaScript. The first API response or filter replaces it; if the API fails, the page shows the error, not the generated table.
- Home pages (`/`, `/es/`, `/en/`, `/fr/`, `/de/`) introduce the service with links to Routes, Locations, Observations, and methodology, with no redirects or API calls.
- Published route detail pages (`/rutas/{id}/`, `/es/rutas/{id}/`, `/en/routes/{id}/`, `/fr/itineraires/{id}/`, `/de/routen/{id}/`) emit title, description, canonical, alternates for `gl`, `es`, `en`, `fr`, `de` and `x-default`, and Open Graph tags with the site-wide share image.
- `layouts/default.vue` and `app/sitechrome/site-pages.ts` share the header, "Sections" nav, language switcher (works without JS; after hydration preserves query and fragment on the catalog and closes on `Escape` or outside click), and footer.
- `styles/print.css` hides controls, maps, and navigation when printing while keeping facts, windows, and evaluations.

### Territory pages

A release with routes adds an index, one page per province with any route and one per municipality with 3 routes or more, under `/sendeirismo/`, `/es/senderismo/`, `/en/hiking/`, `/fr/randonnee/` and `/de/wandern/`, followed by `<province>/` and `<province>/<municipality>/`. Each shows its number of routes, distance and duration ranges and links (the index links provinces; a province links its municipalities and routes), and works without JavaScript. A municipality dropping below 3 routes loses its page at the next build. The home page and the catalogue link the index; each route detail links the province of its main municipality (also in the breadcrumbs), its municipalities that have a page and up to 5 routes of that province, the nearest by the centre of the track. These links are written at build time: a route with no generated page yet has none, and a withdrawn neighbour may stay named until the next build. The generic build includes neither the pages nor the links. The code is in `territory.ts`, `detail-territory.ts`, `RouteTerritoryPage.vue` and `RouteTerritoryLinks.vue`.

### Route detail and evaluation

- `RouteDetail.vue` displays name, description, exact duration (845 min = `14 h 5 min`, no publication cap), distance, ascent, access-review date (when present), and attribution. It calls `getRouteEvaluation` once on open, swapping facts and evaluation atomically if the token matches or announcing the current publication. `400`/`404`/non-UUID show the generic unavailable view; `500`/`503`/network failures offer "Retry".
- `RouteEvaluationSummary.vue` shows both exact editorial duration and duration rounded up to the next hour (220 min → `4 h`), groups windows by `Europe/Madrid` start date (with UTC offset and end date when crossing midnight), and pairs each category with text and icon (`hikingevaluation/CategoryMark.vue`). Missing runs, insufficient horizons, or routes over 12 rounded hours explain why without inventing windows.
- The "Day" selector filters in memory, updates `date` via `replaceState` ([detail day](../explanation/route-navigation.md#detail-day)), and announces day and window count.
- `hikingevaluation/CandidateMasterDetail.vue` and `CandidateConditions.vue` (shared with Locations) pair `WindowTimeline` and a compact list with the four-indicator panel (precipitation, wind, temperature, daylight) in natural units without extra rounding, explicit absences, and a separate informational snow block.
- `RouteForecastContext.vue` displays consultation time, model run, run age, and "Refresh forecast" (`aria-disabled` while pending, keeping the previous result until accepted).
- `RouteMethodology.vue` is a native `<details>` closed by default that explains `appliedPolicyVersion` (listing `hiking-v1` criteria only for that version), MeteoSIX as source, and forecast uncertainty.

The base site build excludes route detail pages: `npm --prefix web run build:routes` builds them alongside loading shells into a local release (see [generate static route pages](../how-to/generate-route-pages.md)).

## Availability guard

The static server serves every route document or payload only after checking with the API that the route is still eligible. [`deploy/caddy/route-guard.caddy`](../../../deploy/caddy/route-guard.caddy) calls `GET /internal/route-availability?route={id}`, handled by [`internal/routeexperience/availability`](../../../internal/routeexperience/availability) with a fresh read of the public revision:

- `204` carrying the current revision's publication token.
- Generic `404` when missing, withdrawn, or permission-expired.
- `503` when eligibility cannot be verified or times out.

The guard serves the artifact for that token (or the loading shell if missing), never a superseded, withdrawn, or expired artifact even if it remains on disk. Withdrawals and expiries take effect on the next request without regenerating. The endpoint is outside the public contract: the API mounts it only on a literal loopback IP, accepts only loopback peers, and Caddy blocks `/internal` externally. For deploying the guard and site, see [deploy and roll back a release](../how-to/deploy-and-rollback.md).

Back to [documentation](../README.md).
