# Shareable route navigation

[Galego](../../explanation/route-navigation.md)

Catalog and detail URLs capture what you are looking at so links can be shared or revisited. Language and route ID live in the path (`/rutas/`, `/es/rutas/`, `/en/routes/`, `/fr/itineraires/`, `/de/routen/` and `{id}/`); filters live in query parameters parsed by `web/app/routeexperience/navigation-query.ts`.

## Parameters

| Page | Parameter | Format | Default |
|---|---|---|---|
| Catalog | `bbox` | `west,south,east,north` in WGS 84 degrees | no area filter |
| Catalog | `maxDurationMinutes` | `120`, `240`, `360`, or `480` | any duration |
| Detail | `date` | `YYYY-MM-DD` | first available day |

`bbox` mirrors API rules (four finite decimals, valid ranges, west < east, south < north, no antimeridian crossing). `maxDurationMinutes` allows leading zeros but accepts only those four values. `date` is a real calendar date in `Europe/Madrid`, never UTC. Defaults are omitted from generated URLs.

## Invalid parameters

Each parameter is validated independently: a bad `bbox` never clears a valid duration or vice versa. Empty, valueless, or repeated known parameters are ignored with a localized notice and cleaned via `replaceState`. Unknown keys are preserved untouched but never read or sent to the API. Generated links never include cursors, internal IDs, or arbitrary return targets.

## Catalog area from the map

Panning or zooming the map never updates the URL or fetches routes. "Search this area" applies the visible bounds as `bbox` (keeping duration and unknown keys), clears the return origin, and reloads from page one without a cursor. "Show all of Galicia" clears only `bbox`. Changing duration always uses the applied area, never an unsearched map view. Stale responses are discarded.

## Detail day

Detail reads `date` on open and applies it once the first horizon-bearing evaluation arrives (temporary failures do not count). If the date is invalid or has no windows left, the first available day is shown with a notice; if no windows exist at all, valid dates stay for a later refresh while malformed ones are dropped.

From then on, the URL always matches the displayed day. Picking another day uses `replaceState` (so Back leaves the route instead of stepping through days) and triggers no API calls. Pending refreshes leave the URL unchanged until accepted.

## Returning to the catalog

A regular click on a route opens detail in the same tab and remembers applied filters, loaded rows, next cursor, and continuation state (any pending fetch is canceled and remains retryable). Going Back renders the catalog immediately with no requests and restores scroll position and focus. Detail still checks live availability on every open.

If the catalog map was ready on exit, its center, zoom, pending-area notice, and selected route are restored too. "Back to route catalog" behaves like Back when opened from the catalog; direct visits link to the locale's base catalog.

This memory lives only in the current tab (no `localStorage`, `sessionStorage`, cookies, or server state) and clears on reload, new tab, or new filters. Modifier or middle clicks stay ordinary links. Canonical and `hreflang` URLs never include query parameters.

Back to [explanations](README.md).
