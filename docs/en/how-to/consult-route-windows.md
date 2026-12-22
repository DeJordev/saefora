# Check weather windows for a route

[Galego](../../how-to/consult-route-windows.md)

Walks through browsing the public route catalog and inspecting candidate weather windows for a route. No account required. Paths are relative to the site root; `{id}` is a route UUID and `YYYY-MM-DD` is a calendar date.

Evaluations interpret forecasts (estimates with uncertainty, never observations). No category certifies that a trail, its access, or the outing is safe.

## 1. Open the catalog

Visit `/en/routes/` (`en`), `/rutas/` (`gl`), `/es/rutas/` (`es`), `/fr/itineraires/` (`fr`), or `/de/routen/` (`de`). Each locale's home page links straight there. In English, French, and German, route names and descriptions appear in Galician (`lang="gl"`) without machine translation. Open-source routes are labeled as imported. Camino stages show a readable name and the Camino they belong to; the detail page keeps the original source name.

The catalog loads matching routes into a table (name, planned duration, distance, elevation gain, and origin). Type in "Search routes" to filter client-side by name, Camino, or code; click a column header to sort and click again to reverse. It shows 10 rows per page (switchable to 25 or 50). "Max duration" filters against the exact unrounded planned duration (e.g., "Up to 4 h" keeps a 3 h 40 min route and excludes a 4 h 10 min one).

Routes load in chunks of 100 until all matches arrive. If a later chunk fails, loaded rows stay visible with a "Retry" button.

## 2. Filter with the map

The map loads automatically on open while the table works without it. Tiles come from Spain's Instituto Geográfico Nacional (IGN), which sees your IP address and viewed area.

Each loaded route gets an approximate marker at its bounding-box center (which may sit off-trail). Clicking it jumps the table to that route, highlights its row, and clears search if it hid the match. "Hide map" collapses the map without affecting the table.

Panning or zooming never refetches routes. Click "Search this area" to filter by the visible bounds and "Show all of Galicia" to clear the area. See [catalog map rules](../explanation/route-cartography.md#catalog-map-block).

## 3. Open a route

Click a route name to open `/en/routes/{id}/` (or the equivalent locale path). The page checks live whether the route is still published; otherwise it displays "This route is unavailable" without giving a reason.

Manual routes show description, planned duration, distance, elevation gain, author, and "Last access review" (that date never guarantees access today). Open-source routes show "Data source" instead (source link, author, attribution, license, dates, and declared vs. estimated duration): Sae Fora has not verified their condition or access.

Evaluation rounds planned duration up to the next full hour (`3 h 40 min` → `4 h`) and covers routes up to `12 h` rounded. Longer routes stay in the catalog with their real duration, but without weather windows.

## 4. Pick a day and read windows

A candidate window is a possible start on the hour covering the full evaluated duration within the available forecast horizon.

Day buttons (`aria-pressed`) list only days with windows in `Europe/Madrid` (showing the UTC offset once). The heading names the evaluated duration (and actual route duration if rounding changed it). Two or more consecutive no-daylight slots collapse behind a toggle (expand/collapse). Each row shows times (`10:00–15:00`, plus next-day note when crossing midnight), category, and primary limiting condition. On DST transition days, each row preserves its exact UTC offset.

- **Unfavorable:** at least one known condition is unfavorable, even if other values are missing.
- **Incomplete evaluation:** a required value that could change the category is missing and nothing known is unfavorable (does not mean bad weather).
- **Mixed:** all required data present, nothing unfavorable, at least one indicator in the middle band.
- **Favorable:** all required data present and inside favorable thresholds.

If no window is favorable, the page says so and still lists every candidate.

## 5. Inspect conditions and methodology

Opening a day selects the first favorable window (or the first window overall). Click any row or timeline bar (mouse, Tab + Enter/Space, arrows, Home/End) to inspect all four indicators (precipitation, wind, temperature, daylight) in a `2 × 2` grid with zero extra API calls. Without JavaScript, the list and initial conditions stay readable. Missing data appears only when something is absent; snow levels sit separately and never change the category.

"How we evaluate conditions" names the applied policy version, thresholds, and MeteoGalicia (MeteoSIX); see [`hiking-v1` thresholds](../explanation/hiking-evaluation.md#hiking-v1-thresholds). Header/footer links open Methodology, Sources and licenses, Privacy and terms, and Service status (API readiness and promoted-run age checked separately; stale past 36 h), all readable without JavaScript in all five languages.

## 6. Refresh the forecast

"Forecast consulted" displays consultation time, model, grid, reference time, and run age (frozen as of consultation). Click "Refresh forecast" to fetch again: the prior result stays visible while loading. Success swaps route facts and evaluation atomically; failure keeps the prior result and turns the button into "Retry". See [manual refresh](../explanation/route-detail.md#manual-refresh).

## 7. Share and return

- `/en/routes/?maxDurationMinutes=240` (plus `bbox` when an area is applied).
- `/en/routes/{id}/?date=YYYY-MM-DD` (if that day has no windows left, opens the first available day with a notice).

See [shareable parameters](../explanation/route-navigation.md#parameters). Returning from a route via Back or "Back to route catalog" restores loaded rows, scroll position, and a ready map within the same tab; reloads or new tabs start fresh.

## 8. Without the map, privacy, and observations

Everything works without the map (and detail copy reads without JavaScript). Device geolocation is never used. Loading the map sends IP and viewed bounds to IGN, credited as "© Instituto Geográfico Nacional, CC BY 4.0 scne.es" ([privacy and network](../explanation/route-cartography.md#privacy-and-network)).

From route detail, open historical observations for a representative point: the nearest station within `≤ 10 km` and `≤ 200 m` elevation difference is suggested (or pick a station directly if altitude is missing or none qualify). See the [historical observations guide](consult-observations.md).

## When no windows appear

| Message or situation | Meaning | What to do |
|---|---|---|
| No favorable windows | Windows exist, all in other categories. | Inspect individual windows. |
| No usable forecast run | No usable run or horizon passed. | Check again later. |
| Horizon shorter than route duration | Forecast ends before the full route fits. | Check again later. |
| Evaluation covers routes up to 12 h | Route exceeds the evaluation cap. | Read route facts; no windows shown. |
| Could not evaluate forecast | Temporary failure. | Click "Retry". |
| This route is unavailable | Missing or unpublished. | Return to the catalog. |

See [evaluation statuses](../explanation/route-evaluation.md#evaluation-statuses).

Back to [how-to guides](README.md).
