# Route detail page

[Galego](../../explanation/route-detail.md)

The routes `/rutas/{id}/`, `/es/rutas/{id}/`, `/en/routes/{id}/`, `/fr/itineraires/{id}/`, and `/de/routen/{id}/` mount `RouteDetailPage.vue`: they read static publication data, populate `<head>`, and render `RouteDetail.vue` with published route facts plus the live weather evaluation.

## Identity from the URL

The route UUID always comes from the browser URL, never from the served document. That lets one generic loading shell serve any route without a static artifact yet: the browser fetches the route from the API on load. The shell is prerendered from a placeholder ID without embedding that path in its payload (so Nuxt's router never overwrites the requested URL). Only lowercase UUIDs are accepted; anything else renders route unavailable without issuing API calls.

## Static publication

During route-page generation, `SAEFORA_ROUTE_DETAIL_INPUT` points to a folder of `{id}.json` files holding `route` and `publicationToken`. When valid, HTML and payload ship with route facts ready without JavaScript; when absent, the generic shell is emitted. Invalid files fail generation instead of falling back silently. Without the variable (ordinary site builds), no detail page holds route data. The browser never reads that directory.

## Facts by origin

`RouteFacts.vue` handles both origins. `manual` routes show description, last access review date, and editorial attribution. `synced` routes show "Data source": record link, author, attribution, license, update date (or extraction date alone if that is all the source exposes), elevation model, and whether duration is declared or estimated. The heading uses the display name, in the source language (`lang=""` when undetermined); when it differs from the original, the latter appears as "Name at the source". Stages name the Camino of their dataset, without inferring others that share the section. Descriptions appear only when supplied. A notice always explains that Sae Fora has not verified trail condition or access (and notes OSM community origin or tourist status when applicable). Non-`https` links are rejected.

When a source omits duration, Sae Fora estimates it with **DIN 33466**: horizontal time (distance at 4 km/h) and vertical time (ascent at 300 m/h plus descent at 500 m/h), adding the larger term plus half the smaller and rounding up to the next minute. Ascent and descent are sampled from IGN MDT25 (max 25 m spacing, bilinear interpolation, accumulating changes ≥ 5 m). That planned duration is then rounded up to the next full hour for weather evaluation.

## Territory

An assigned route lists its municipalities, the main one first, and their provinces, using the official toponyms untranslated. Without an assignment the page omits them. [Reconciliation](../reference/cli.md) fills in missing assignments.

## Metadata

Title, canonical URL, and `hreflang` alternates render only once a validated publication exists (static or live). The shared shell carries only the generic title and UI language. Canonicals use the bare UUID with no query parameters.

The title joins name, kind, main municipality (if any), and distance; the kind is the Camino stage or, without one, "Hiking route". The description adds ascent, expected duration, and the main municipality with its province. Neither ever includes the forecast, which would be frozen in the page.

Breadcrumbs (Routes › province › route) are present in every state; the province and name appear only while a route is shown. The province is that of the main municipality and is not a link yet, as it has no page; without an assigned territory it is omitted. `detail-page.ts` builds them once for both the page and its `BreadcrumbList` data, so the two always match.

## Live evaluation

Weather evaluations never ship in static artifacts: they arrive live via `getRouteEvaluation`. `route-evaluation.ts` validates publication and evaluation separately: invalid publication drops everything; one bad evaluation field keeps route facts and shows a retryable error (never partial lists or altered categories).

`no_forecast`, `temporary_failure`, and `unsupported_duration` may not carry `candidates` (not even empty). Any non-empty `policyVersion` is accepted (unknown versions never receive `hiking-v1` rules), alongside UTC `consultedAt`, UTC `referenceTime`, finite non-negative `runAgeSeconds`, and `stale_run` warnings. `forecast-context.ts` formats times in `Europe/Madrid` and splits run age into hours, minutes, and seconds.

`candidate-evidence.ts` validates indicator order (precipitation, wind, temperature, daylight), observations, absences, snow readings, `snow_level_near_point` warnings, point orders `1`–`5`, and UTC timestamps without recomputing policy rules.

`candidate-time.ts` and `candidate-day.ts` group windows by local start date in `Europe/Madrid` (distinguishing repeated autumn `02:00` instants by UTC offset and never inventing skipped spring hours). Incoming evaluations preserve the selected day if it still has windows; otherwise they fall back to the first day with a notice. Switching days triggers no API calls and updates `date` via `replaceState` (see [shareable route navigation](route-navigation.md#detail-day)).

`CandidateMasterDetail.vue` and `CandidateConditions.vue` render day buttons with `aria-pressed` and show the UTC offset once. `night-groups.ts` folds two or more consecutive no-daylight windows behind an `aria-expanded` toggle (opened automatically if it holds the active window).

Each valid open makes one live fetch. If `publicationToken` differs from the static copy, the page notes that the current publication loaded (without claiming copy changed, since key rotation changes tokens too). `useRouteDetailConsultation.ts` owns the request, cancellation, and displayed publication-evaluation pair; `RouteDetail.vue` handles focus only.

## Manual refresh

`RouteForecastContext.vue` displays consultation time and model run. There is no polling or auto-retry: fetches happen only on open, retry, and clicking "Refresh forecast" (hidden on `temporary_failure`, where the summary's retry button handles it).

During refresh, the previous pair (facts, evaluation, day, window, open night groups) stays visible and interactive, with `aria-disabled` on the button. Any valid non-`temporary_failure` response replaces the whole pair atomically. Failures or `temporary_failure` retain the prior pair, announce the failure, and switch the button label to "Retry". `400`/`404` clears the pair and shows route unavailable (moving focus to the notice only if the button held it). Switching routes or unmounting cancels pending requests.

## Map

The track map uses `runtimeConfig.public.routeMapStyleUrl` (hidden if unset). Pending refreshes, failed refreshes, or responses keeping the same `publicationToken` preserve the map and viewport; token changes, route switches, or withdrawals remove it. See [route cartography](route-cartography.md).

## Methodology

`RouteMethodology.vue` finishes the detail view with the "How we evaluate conditions" disclosure. Without an active run or on unsupported duration, it documents `hiking-v1` while noting no run was applied; on `ready`, `no_horizon`, or `insufficient_horizon`, it names the applied version. Every newly accepted evaluation (or route switch) closes it while keeping focus on its trigger.

## Limits

Displayed facts reflect the latest consultation. An open tab does not notice a subsequent withdrawal until queried again; the static guard checks live availability whenever a document is served.

Back to [explanations](README.md).
