# HTTP API

[Galego](../../reference/http-api.md)

The canonical contract lives in [`api/openapi.yaml`](../../../api/openapi.yaml). These public endpoints require no authentication:

| Method and path | Result |
|---|---|
| `GET /api/v1/health/live` | `200 {"status":"live"}`; `500 {"status":"error"}` on internal failure. |
| `GET /api/v1/health/ready` | `200 {"status":"ready"}`; `503 {"status":"unavailable"}` when the dependency is not ready; `500 {"status":"error"}` on internal failure. |
| `GET /api/v1/forecast-status` | `200` with the promoted 1 km WRF run summary; `500 {"status":"error"}` on read failure. See [Forecast archive status](#forecast-archive-status). |
| `GET /api/v1/routes` | `200` with a page of route summaries; `400 {"code":"invalid_request"}` for invalid `limit`, `bbox`, `maxDurationMinutes`, or `cursor`; `500 {"status":"error"}` on internal failure. |
| `GET /api/v1/routes/{routeId}` | `200` with public route detail; `400 {"code":"invalid_request"}` if `routeId` is not a UUID; `404 {"code":"not_found"}` if not published; `500 {"status":"error"}` on internal failure. |
| `GET /api/v1/routes/{routeId}/evaluation` | `200` with public detail and point evaluations; `400 {"code":"invalid_request"}` for non-UUID `routeId` or any query string; `404 {"code":"not_found"}` if not published; `503 {"status":"unavailable"}` if the publication changes twice during evaluation; `500 {"status":"error"}` on internal failure or timeout. |
| `POST /api/v1/location-evaluations` | Live consultation with one handler per process. `400 {"code":"invalid_request"}` on invalid body or any query string. See [Location evaluation](#location-evaluation). |
| `POST /api/v1/geographic-name-searches` | Enabled by default (without its option, returns `500 {"status":"error"}`). `400 {"code":"invalid_request"}` on invalid body or any query string. See [Geographic name search](#geographic-name-search). |
| `POST /api/v1/geographic-name-resolutions` | Enabled by default (without its option, returns `500 {"status":"error"}`). `400 {"code":"invalid_request"}` on invalid body or any query string. See [Geographic name resolution](#geographic-name-resolution). |

Contract validation reads at most 1024 bytes of a documented request body, even if `Content-Length` is missing or wrong. Larger bodies get the operation's `400` (or the generic `500` if none is documented) without reading the rest or echoing content. Undocumented paths or methods are not read.

All documented responses return JSON with `Cache-Control: no-store`. Web pages use their own URL query parameters (such as `date` or `maxDurationMinutes`) without extending the API: the web catalog offers only 120, 240, 360, or 480 minutes (even though the API accepts any integer in range), and `date` is never sent to the evaluation endpoint.

## Forecast archive status

`GET /api/v1/forecast-status` reads only the local archive. With no promoted run it returns `{"promotedRun":null}`. Otherwise it returns `promotedRun` with `referenceTime` (UTC model reference time) and `stale` (`true` past 36 hours). Partial promoted runs are included; an observed-only run does not replace the promoted one.

Read errors return `500 {"status":"error"}`. The endpoint never calls MeteoSIX, starts jobs, or measures archive coverage, and is independent of readiness.

## Route evaluation

`GET /api/v1/routes/{routeId}/evaluation` evaluates every point of the current public revision against the latest promoted 1 km WRF run and re-checks that the revision is still current before responding. `RouteEvaluationResponse` returns the same `route` as detail, `publicationToken`, `consultedAt`, `evaluationDurationHours`, and `evaluation`. Weather outcomes, including `temporary_failure`, return `200`.

- Any non-empty query string (unknown, empty, duplicate, or malformed parameters) returns the same generic `400`. A bare `?` does not count.
- Timeout is 5 seconds (or the request's earlier deadline); expiry returns `500 {"status":"error"}`.
- If the client cancels, no response is written and cancellation is not logged as a server error.

The API requires `ROUTE_PUBLICATION_TOKEN_KEY` to sign tokens (see [publication signing key](environment.md#publication-signing-key)).

| Field | Content |
|---|---|
| `publicationToken` | 43-character base64url token identifying the evaluated publication. Changes only when the published revision changes or the key rotates; reveals no internal ID and is not a credential. |
| `consultedAt` | UTC consultation timestamp; run age is measured at this instant. |
| `evaluationDurationHours` | Ceiling in hours of `route.intendedDurationMinutes`, even above the evaluated cap. |
| `evaluation.status` | `ready`, `no_forecast`, `insufficient_horizon`, `unsupported_duration`, or `temporary_failure`. |
| `evaluation.forecast` | Evaluated promoted run: model, grid, `referenceTime` (UTC), `runAgeSeconds`, and `stale_run` warnings with age in seconds. |
| `evaluation.points` | Same points as `route.evaluationPoints` in editorial order, with altitude if known, `forecastCoordinate`, and per-variable `effectivePoints`. |
| `evaluation.candidates` | Candidate windows starting on whole UTC hours with indicators (precipitation, wind, temperature, daylight in that order), limiting condition only on `mixed` and `unfavorable` windows, snow readings/absences, and informational warnings. Daylight includes `sunrise` and `sunset` for the start's UTC solar day; omits them (marking `unfavorable` at window end) only when that solar day is missing and the window crosses to the next UTC date. |

Each piece of evidence tags its point with `pointOrder` (editorial order starting at 1). All timestamps are UTC. Units: hourly precipitation in mm, wind in rounded km/h, direction in degrees, temperature in °C, altitude and snow level in meters. Missing values appear as absences with a cause, never zero or unfavorable.

`temporary_failure` confirms the route is still published and can be retried. `503` means the publication changed twice during evaluation; retrying evaluates the current revision. `404` and `500` include no route data. Internal revision IDs, target IDs, and internal failure causes are omitted.

## Location evaluation

`POST /api/v1/location-evaluations` (`evaluateLocation`) evaluates a confirmed WGS 84 coordinate for 2, 4, or 6 hours. The coordinate travels only in the JSON body, never in the URL:

```json
{ "latitude": 42.8806, "longitude": -8.5457, "durationHours": 2 }
```

All three fields are required (`latitude` in `[-90, 90]`, `longitude` in `[-180, 180]`, `durationHours` in `2`, `4`, or `6`). Missing, non-JSON, malformed, unknown-field, out-of-range bodies or non-empty query strings (bare `?` ignored) return `400 {"code":"invalid_request"}` with `Cache-Control: no-store`, without decoder details or logging the coordinate. Other methods return `405`.

**Wiring.** `app.NewHandler` and `app.NewHandlerWithEvaluation` accept `app.WithLocationEvaluation` (without it, valid requests return `500 {"status":"error"}` without logging data). Production wires the official Galicia boundary, MeteoSIX, and the shared PostgreSQL cache pool without forwarding client headers (`Referer`, `Cookie`, `X-Forwarded-For`). Contract tests use a deterministic stub; integration tests use PostgreSQL/PostGIS and a local MeteoSIX double. The web app calls this endpoint on `/localizacions/`, `/es/localizaciones/`, `/en/locations/`, `/fr/lieux/`, and `/de/orte/`.

The adapter allows up to 16 concurrent consultations per instance (no queue: the 17th returns `503 busy`). Separately, `internal/locationexperience/providerlimit` caps concurrent MeteoSIX numeric downloads at 4 per process; a cache miss hitting full capacity returns `503 busy` without calling MeteoSIX or solar endpoints (cache hits do not take a slot). One 8-second budget covers consultation and projection: expiring before eligibility completes returns `503 eligibility_unavailable`; afterwards it returns `200` with `temporary_failure` (even if the numeric limiter was full). Client cancellation writes no response; client deadline expiry returns `500 {"status":"error"}`. Unavailability and temporary-failure logs use fixed messages without causes or coordinates.

A `200` `LocationEvaluationResponse` returns `selected`, `durationHours`, `consultedAt` (UTC), and `evaluation`:

| `status` / `reason` | Content |
|---|---|
| `ready` | `policyVersion`, `forecast`, `point`, and at least one window in `candidates`. |
| `no_forecast` / `no_usable_run` | No extra fields. |
| `no_forecast` / `no_horizon` | `policyVersion`, `forecast`, `point`, and empty `candidates`. |
| `insufficient_horizon` / `horizon_shorter_than_duration` | `policyVersion`, `forecast`, `point`, and empty `candidates`. |
| `temporary_failure` | No extra fields. |

`point` holds `forecastCoordinate` and `effectivePoints`; candidate windows match the route shape with `pointOrder: 1`. Error responses use `LocationApiError`: `400 invalid_request`, `422 outside_galicia`, `503 eligibility_unavailable`, and `503 busy`. None echo the coordinate.

## Geographic name search

`POST /api/v1/geographic-name-searches` (`searchGeographicNames`) searches CartoCiudad populations and admitted NGBE features. The query travels only in the JSON body:

```json
{ "text": "San Martiño" }
```

`text` is required and is the only allowed field. Trimmed, it must be valid UTF-8 with 2–100 code points and no control characters; it is not normalized.

**Status.** Enabled by default via `app.WithGeographicNameSearch`, sharing a 4-slot concurrency limit (no queue) with resolution and using a 5-second budget. Without that option, valid requests return `500 {"status":"error"}` without logging the query. It never touches routes, PostgreSQL, forecasts, or eligibility.

**Transport.** Rejects non-empty query strings (bare `?` ignored), bodies over 1024 bytes, invalid UTF-8, or trailing data after JSON with the same `400 invalid_request`. Client cancellation writes no response; client deadline expiry returns `500 {"status":"error"}`. No error repeats or logs the query.

A `200` `GeographicNameSearchResponse` returns `results` (0–10 candidates in source order) and `mayBeIncomplete`, never echoing `text`. Each item has `source`, `id`, `name`, `kind`, and (when provided) `municipality` and `province`:

| `source` | `kind` | Coordinate |
|---|---|---|
| `cartociudad_population` | `{"code":"population"}` | None: unresolved; never exposes the source's `(0, 0)` placeholder. |
| `ngbe` | `{"code":"ngbe","ngbeCode":"2.1.8"}` with verified official code | Verified WGS 84 `coordinate`, required. |

`mayBeIncomplete` is `true` on more than 10 candidates, source caps, unusable entries, source errors, mismatched NGBE lookups, or search timeout. `results: []` with `mayBeIncomplete: false` means every source answered with zero matches. Errors (`GeographicNameSearchApiError`): `400 invalid_request`, `503 source_unavailable` (when a source failed and zero results remain), and `503 busy`.

## Geographic name resolution

`POST /api/v1/geographic-name-resolutions` (`resolveGeographicName`) resolves one explicitly selected candidate to current metadata and a usable representative point:

```json
{ "source": "ngbe", "id": "1849158" }
```

`source` and `id` are required and are the only allowed fields. For `cartociudad_population`, `id` matches `^[A-Za-z0-9_.:-]{1,64}$`; for `ngbe`, `^[0-9]{1,20}$`. IDs are preserved verbatim, including leading zeros.

Rejects non-empty query strings (bare `?` ignored), bodies over 1024 bytes, invalid UTF-8, trailing data, or schema violations with `400 invalid_request` without echoing the ID in responses or logs. Disconnected clients receive no response; client deadline expiry returns `500 {"status":"error"}`.

**Status.** Enabled by default via `app.WithGeographicNameResolution`, sharing the 4-slot limit with search and using a 3-second budget. Without that option, valid requests return `500 {"status":"error"}` without logging the ID. Neither search nor resolution touches PostgreSQL or MeteoSIX; startup and readiness are unchanged.

A `200` `ResolvedGeographicName` returns `source`, `id`, `name`, `kind`, a required non-`(0,0)` WGS 84 `coordinate`, and `municipality`/`province` when present. Resolution skips forecasts and eligibility: a usable point outside Galicia still returns `200` (eligibility runs on confirmation).

Errors (`GeographicNameResolutionApiError`, never echoing ID, name, or coordinate): `400 invalid_request`, `404 result_unavailable` (missing, mismatched, unusable point, or excluded class), `503 source_unavailable` (source failure or budget expiry), and `503 busy`.

## Route detail

`GET /api/v1/routes/{routeId}` returns the current public revision only when not withdrawn and permission has not expired (`permission_expires_at <= now`, without waiting for reconciliation). Missing, unpublished, withdrawn, and expired routes all return the same `404` with no reason. Timeout is 5 seconds (including pool wait); expiry returns `500 {"status":"error"}` with `no-store`.

The required `origin` field distinguishes `manual` and `synced`. Fields for a `manual` route:

| Field | Content |
|---|---|
| `id` | Stable route identifier. |
| `origin` | `manual`. |
| `name`, `shortDescription` | Galician text in `gl`; `es` appears only when both Spanish fields exist and were reviewed. No machine translation. |
| `distanceMeters` | Computed track length. |
| `ascentMeters` | GPX positive ascent or documented editorial ascent. |
| `intendedDurationMinutes` | Unrounded planned duration. |
| `rights` | `author`, `source`, `rightsBasis` (`license` or `express_permission`), and `publicAttribution`. |
| `accessReviewedOn` | Civil date (`Europe/Madrid`) of the last access review. |
| `evaluationPoints` | 3–5 points in editorial order (`order` from 1), `latitude`, `longitude`, and optional `altitudeMeters` (editorial or GPX). Each point is a track vertex. |
| `track` | Unsimplified GeoJSON `LineString` with every vertex in WGS 84 `[longitude, latitude]` order. |

For either origin, `municipalities` lists the municipalities the route crosses (INE `code`, official untranslated `name` and `province`), the main one first. It is omitted until the route is assigned.

A `synced` route keeps `id`, `distanceMeters`, `evaluationPoints`, and `track`, and changes the rest:

| Field | Content |
|---|---|
| `origin` | `synced`. |
| `name` | Unchanged source `text` and `lang` (`gl`, `es`, or `und`). |
| `displayName` | Readable name, in the language of `name`. On Xunta stages only case, separators, and spaces change (`A_RÚA-QUIROGA` becomes `A Rúa – Quiroga`); elsewhere it equals `name.text`. |
| `camino` | Camino de Santiago of a stage's dataset (`frances`, `ingles`, `primitivo`, `fisterra_muxia`, `portugues`, `sueste_via_da_prata`, `norte`, `inverno`, or `portugues_da_costa`); omitted otherwise. |
| `shortDescription` | Present only when the source provides a Galician description. |
| `accessReviewedOn` | Omitted: access was not reviewed. |
| `ascentMeters` | Ascent derived from the track and the elevation model in `source` (point altitudes come from it too). |
| `intendedDurationMinutes` | 1–720 minutes (source-declared or estimated). |
| `rights` | `author`, `source` (record URL), `rightsBasis: "open_license"`, and `publicAttribution`. |
| `source.provider`, `source.url` | `osm` or `xunta`, plus the source record URL. |
| `source.license`, `source.licenseUrl`, `source.attribution`, `source.attributionUrl` | License and attribution required for reuse. |
| `source.extractedOn` | Civil date (`Europe/Madrid`) when the source was fetched. |
| `source.updatedOn`, `source.updatedOnKind` | Last update date: `source_record`, `source_file`, or `extraction`. |
| `source.durationKind` | `declared` or `estimated`. |
| `source.character` | `tourist_route` when described as tourist rather than official; omitted otherwise. |
| `source.elevationSource` | `model`, `license`, `licenseUrl`, and `attribution` for elevation data. |

Synced metadata comes straight from the source: Sae Fora has not verified trail condition or access, and OSM homologated refs come from the OSM community. Routes published by [route sync](cli.md#route-sync) appear in the same catalog as manual routes.

Responses never expose raw GPX, rights descriptions, permission proof/expiry, review states, decisions, actors, reasons, revision numbers, staging/retirement state, target IDs, weather categories, internal source keys, portal dates, versions, or hashes. There is no public GPX download. `Cache-Control: no-store` prevents serving expired routes from cache.

## Route listing

`GET /api/v1/routes` returns lightweight summaries of eligible routes in ascending ID order. It has no text search, relevance sorting, or weather categories.

| Parameter | Content |
|---|---|
| `limit` | Page size, `1`–`100` (default `20`). |
| `bbox` | `west,south,east,north` in WGS 84. Matches routes whose track intersects the box (border included; start point may be outside). Degenerate boxes and antimeridian crossings are rejected. |
| `maxDurationMinutes` | Optional cap (`1`–`2147483647`) compared against unrounded `intendedDurationMinutes` (inclusive). Applied before pagination alongside `bbox`. ASCII digits only, no sign or whitespace (leading zeros allowed: `0240` == `240`). |
| `cursor` | Opaque continuation (max 1024 chars) from `nextCursor`. Must repeat effective `limit`, `bbox`, and `maxDurationMinutes`. Start without `cursor` to change filters. |

Repeated params, non-finite numbers, out-of-range coordinates, invalid `maxDurationMinutes` (including malformed URL escapes or raw `;`), or invalid cursors return the same `400` with no reason and without querying the catalog.

Example response to `GET /api/v1/routes?limit=1`:

```json
{
  "items": [
    {
      "origin": "manual",
      "id": "6f1d2c1e-8a8c-4c47-9f61-5d1c8c2a6b10",
      "name": {"gl": "Ruta do Tambre", "es": "Ruta del Tambre"},
      "shortDescription": {"gl": "Ruta pola beira do río.", "es": "Ruta por la orilla del río."},
      "distanceMeters": 1234.5,
      "ascentMeters": 40,
      "intendedDurationMinutes": 185,
      "bbox": [-8.22, 42.6, -8.2, 42.62]
    }
  ],
  "nextCursor": "Am8dLB6KjExHn2FdHIwqaxABAAA"
}
```

| Field | Content |
|---|---|
| `items` | Page summaries (`[]` when empty). |
| `nextCursor` | Present when more rows follow; no total count, page number, or backward cursor. |
| `origin`, `id`, `name`, `displayName`, `camino`, `shortDescription`, `distanceMeters`, `ascentMeters`, `intendedDurationMinutes` | Same as detail. |
| `bbox` | Full track bounding box `[west, south, east, north]`. |

To paginate, repeat all filters and append `cursor=<nextCursor>`:

```text
GET /api/v1/routes?limit=20&bbox=-9.3,41.8,-6.7,43.8&maxDurationMinutes=240
GET /api/v1/routes?limit=20&bbox=-9.3,41.8,-6.7,43.8&maxDurationMinutes=240&cursor=<nextCursor>
```

Summaries omit track geometry, evaluation points, rights, attribution, access review date, and synced provenance. Each page re-evaluates eligibility (not a snapshot). Timeout is 5 seconds with `Cache-Control: no-store`.

## Historical observations

`GET /api/v1/observation-stations` lists stations with ID, name, WGS 84 lat/lon, optional `altitudeMeters`, and `firstDate`/`lastDate` (`YYYY-MM-DD`, UTC; omitted when no values are archived; gaps may exist in between).

`GET /api/v1/observation-stations/{stationId}/days/{date}` reads one UTC day (`YYYY-MM-DD`) from PostgreSQL (unaffected by MeteoGalicia outages). Known stations with no rows on an archived day return `200` with an empty list. Unknown stations, invalid dates, or dates after the station's last archived day return `400`; read errors return `500`. Preserves source units, quality codes, source/license links, and per-parameter coverage.

`GET /api/v1/observation-stations/{stationId}/days/{date}/hours` returns readings from `01:00` UTC on that date through `00:00` UTC the next day (inclusive), carrying values for qualities `1` and `5` when available. The first valid request fetches two up-to-12-hour blocks from MeteoGalicia and caches them (even when empty). Unknown stations, dates past the latest archived day, or days without daily rows return `400` without calling the source. Cap: 4 concurrent fresh fetches per process (`503 source_unavailable` or `503 busy`, both retryable).

`GET /api/v1/observation-stations/{stationId}/days/{date}/comparisons` reads only PostgreSQL. Unknown stations or invalid/future dates return `400`; read errors return `500`; no usable series returns `200` with `series: []`. Only original valid values count (quality `1`, including zero). Each archived year reports the exact-date value (if present) and valid days in the inclusive `±15`-day window (Feb 29 centers on Feb 28 in non-leap years; the queried year is excluded from the reference). Each year contributes its window median, and when at least 3 years contribute, the response includes the median of medians.

The web explorer lives at `/observacions/`, `/es/observaciones/`, `/en/observations/`, `/fr/observations/`, and `/de/beobachtungen/`, displaying Galicia local time with UTC offset. If hours or comparisons fail, the rest of the day stays readable. `station` and `date` query parameters make lookups shareable.

Back to the [reference index](README.md).
