# Route cartography

[Galego](../../explanation/route-cartography.md)

Route detail pages can display the full track over Spain's official Instituto Geográfico Nacional (IGN) basemap, and the catalog shows approximate markers plus area search. Maps are progressive enhancements: everything needed to choose a route and weather window stays in HTML even if maps never load.

## Library and style

The client pins [MapLibre GL JS](https://maplibre.org/maplibre-gl-js/docs/) `6.12.0` in `web/package.json` (BSD-3-Clause; dependencies MIT, ISC, or BSD). The default style is IGN's Mapa Ciudadano ([vector tile styles](https://www.ign.es/web/estilos-de-los-servicios-de-teselas-vectoriales)):

```text
https://vt-mapabase.idee.es/files/styles/mapaBase_scn_color1_CNIG.json
```

Vector tiles, icons, and fonts come from `vt-mapabase.idee.es` and terrain relief from `xyz-mdt.idee.es`. The route renders in its own overlay without altering the style.

## Track validation

`web/app/routeexperience/route-map-track.ts` validates `track` before drawing: a `LineString` with at least two finite `[longitude, latitude]` pairs within `[-180, 180]` × `[-90, 90]`. Every vertex is kept unsimplified (GeoJSON tolerance set to zero). Invalid tracks hide the map without calling IGN while leaving route facts and weather windows intact.

## Loading on open

`RouteDetailMap.vue` reserves map height in the prerendered HTML (zero layout shift) alongside the IGN network notice and attribution. Without JavaScript, `<noscript>` explains everything remains in the text. After hydration, it loads once automatically; failures show "Retry map" with `aria-disabled` while loading (no auto-retry or automatic focus theft). On wide screens, facts sit left and the map sits right.

Each map belongs to the active publication: the same token preserves map and viewport; a new token or route tears it down and starts fresh. If teardown removes a focused map control, focus moves to Retry or the section heading.

## Session, errors, and cleanup

`route-map.ts` lazy-loads MapLibre via `web/app/cartography/map-library.ts` (shared boundary), disabling rotation/pitch and enabling cooperative gestures (scroll wheel scrolls the page; two fingers pan the map).

Loading times out after 15 seconds (including dynamic import). WebGL failures, missing required assets, or timeouts destroy the map and report only a safe category. Errors on `raster-dem` relief sources are tolerated because IGN serves tile-dimension mismatches that do not hurt the basemap or track. Closing destroys the map, listeners, and timer; the shared worker stays idle for reuse (`?worker&url`).

## Catalog map session

`catalogue-map.ts` shares the library, style, 15-second limit, and relief tolerance. Each loaded route gets an approximate marker at its full bounding-box center (`[(west + east) / 2, (south + north) / 2]` via `catalogue-map-geometry.ts`), which may lie off-trail or outside the searched box. Markers are escaped HTML buttons that jump the table to the route's row (`aria-pressed`). Only user-initiated camera moves are reported.

## Catalog map block

`RouteCatalogueMap.vue` explains that markers are approximate and represent loaded routes only. Moving the map never refetches automatically: "Search this area" applies the visible bounds, and "Show all of Galicia" clears them (available even without the map while an area filter is active). Markers and zoom controls are `44 × 44 px` (active marker is larger with a dark ring). Dark mode inverts only control icons, keeping IGN cartography light. When ready on exit to a route detail page, center and zoom are remembered for same-tab Back navigation.

## Location consultation map

Location pages share `map-library.ts`, style, IGN notice, 15-second timeout, `raster-dem` tolerance, and `useMapFocus.ts` (see [optional map](location-consultation.md#optional-map)). Their `location-map.ts` session separates the confirmed marker from the draft marker (both decorative, non-draggable). Only confirmed-point changes recenter; clicking or tapping the map prepares coordinates in the form without confirming.

## Configuration

`NUXT_PUBLIC_ROUTE_MAP_STYLE_URL` overrides `runtimeConfig.public.routeMapStyleUrl` for every map on the site at build time (changing it requires rebuilding static pages). See [environment variables](../reference/environment.md).

## Attribution

IGN products are used under [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/deed.es) per the [IGN data policy](https://www.ign.es/web/ign/portal/politica-datos) and [license terms](http://www.ign.es/resources/licencia/Condiciones_licenciaUso_IGN.pdf). Because the style ships no attribution string, the page renders "© Instituto Geográfico Nacional, CC BY 4.0 scne.es" in HTML with links.

## Privacy and network

Prerendered HTML neither bundles MapLibre nor contacts IGN: requests happen only after hydration. IGN receives the visitor's IP and viewed tile coordinates, never route names, internal IDs, publication tokens, or forecast IDs. There is no geolocation, proxy, offline cache, or stored consent. Camera state lives only in tab memory for returning to the catalog (see [route navigation](route-navigation.md)).

Back to [explanations](README.md).
