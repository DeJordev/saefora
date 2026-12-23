# Generate static route pages

[Galego](../../how-to/generate-route-pages.md)

Builds static HTML and payload artifacts for every published route across all five languages (`gl`, `es`, `en`, `fr`, `de`; in `en`, `fr`, and `de`, route names and descriptions display in Galician). Separate from the base site build, needs no signing key, and performs no deployment.

## Generate

With a local API running against published routes, from the repository root:

```sh
npm --prefix web run build:routes -- --api-base http://127.0.0.1:8080 --output "$ROUTE_PAGES_DIR"
```

`ROUTE_PAGES_DIR` must be an absolute path outside `web`. Optional `SAEFORA_SITE_ORIGIN` overrides the origin in `robots.txt` and `sitemap.xml` (default `https://saefora.com`; `http`/`https` only, no path/credentials/query/fragment; page canonicals stay `https://saefora.com`). On success it prints `activated <version> with <n> routes`. Ctrl+C cancels while keeping the previous version. Never run alongside `make build` (they share Nuxt's build cache).

Without an API (for example on initial deploy), pass `--empty-catalog`:

```sh
npm --prefix web run build:routes -- --empty-catalog --output "$ROUTE_PAGES_DIR"
```

Outputs a full release with no routes: site, loading shells, error pages, and `sitemap.xml` covering all 40 section pages. `--api-base` and `--empty-catalog` are mutually exclusive.

## Public input

[`web/scripts/route-detail-input.mjs`](../../../web/scripts/route-detail-input.mjs) reads only from a loopback API (`http://127.0.0.1:8080`). It pages `listRoutes` 20 at a time and calls `getRouteEvaluation` sequentially (10 s timeout, no retries). Only `route` and `publicationToken` are saved to `{id}.json` with sorted keys; routes returning `404` are skipped. Duplicate cursors, malformed payloads, or errors fail the whole build.

## Output directory

[`web/scripts/build-routes.mjs`](../../../web/scripts/build-routes.mjs) requires an empty directory or one marked with `.saefora-route-pages` (never `/`, home, or `web`):

```text
.saefora-route-pages        ownership marker
releases/<name>/            validated releases
current -> releases/<name>  active release
staging-*/                  in-progress work
```

Builds run in `staging-*`, move to `releases/`, and atomically swap `current`. Failures or cancellations leave `current` intact and remove `staging-*`.

## Release layout

```text
public/                                   base site (no route data except catalog listings, territory pages and sitemap.xml)
artifacts/routes/[<locale>/]<id>/<token>/ index.html and _payload.json per route
artifacts/shell/[<locale>/]index.html     loading shell per language
```

Generated route pages move into `artifacts`, and the build fails if any file is missing/unexpected or if route IDs, tokens, names, descriptions, or attributions leak into `public/` or shells (that is why `experimental.appManifest` is disabled). The only exception is `index.html` and `_payload.json` of the five catalogs and of the [territory pages](../areas/routes.md#territory-pages), which carry each route's ID, name, duration, distance, and ascent: tokens, descriptions, attributions, and source addresses are still rejected there, and the build fails if a route's link is missing, a territory page is missing or an unexpected one appears. It also fails if two detail or territory pages share a title or description, since search engines could not tell them apart: the error names both pages. Route pages in `artifacts` may name nearby routes, but the build fails if one holds another route's token. A withdrawn route's name may stay listed until the next build; its detail page returns `404` immediately. Only after that check does it write `public/robots.txt` and `public/sitemap.xml` (40 section pages + 5 URLs per route and per territory page, with `hreflang` and `x-default`, zero tokens; `lastmod` carries each synced route's extraction date and, on the catalogs, the latest one, and is omitted where there is no date; matches [`web/scripts/sitemap.mjs`](../../../web/scripts/sitemap.mjs) byte-for-byte).

Each release also includes `errors/404.html`, `errors/error.html`, and localized copies under `es/`, `en/`, `fr/`, and `de/` (no JS or route data). To serve with Caddy's [route guard](../areas/routes.md#availability-guard), point the site root to `current/public`, artifacts to `current/artifacts`, and import [`deploy/caddy/route-errors.caddy`](../../../deploy/caddy/route-errors.caddy) with `current/errors` and `current/public`.

Back to [how-to guides](README.md).
