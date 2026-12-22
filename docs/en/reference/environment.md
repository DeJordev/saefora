# Environment variables

[Galego](../../reference/environment.md)

The application reads process environment variables directly and never loads `.env` files. See [`.env.example`](../../../.env.example) for variable names and a local development example.

| Variable | Purpose |
|---|---|
| `DATABASE_URL` | Required by the API and by forecast, evaluation, and catalog commands that touch PostgreSQL. `make migrate` defaults to the local development database. |
| `ROUTE_PUBLICATION_TOKEN_KEY` | Required on every API startup: padded standard base64 decoding to exactly 32 bytes. Signs public tokens for published revisions. See [Publication signing key](#publication-signing-key). |
| `HTTP_ADDR` | API listen address (defaults to `127.0.0.1:8080`). To serve the internal route-availability check, it must be a literal loopback IP with a numeric port; wildcards like `0.0.0.0` or `:8080`, non-loopback IPs, or hostnames like `localhost` are rejected when wiring the server. |
| `METEOSIX_API_KEY` | Required on every API startup, plus `worker forecast sync` and `admin forecast point`. The live provider test uses it only when run explicitly. See [MeteoSIX key in the API](#meteosix-key-in-the-api). |
| `NUXT_PUBLIC_ROUTE_MAP_STYLE_URL` | Optional at web build time. Despite the name, it overrides the map style across the whole site (route catalog, route detail, and optional location map). Defaults to IGN's Mapa Ciudadano. Baked into the static pages, so changing it requires a rebuild. |

## Publication signing key

The API validates `ROUTE_PUBLICATION_TOKEN_KEY` before opening PostgreSQL or binding a socket. If it is missing, empty, not canonical padded standard base64, or does not decode to 32 bytes, the process exits with status `2` and names only the variable, never its value. It is not auto-generated and cannot be disabled; do not reuse your MeteoSIX key.

Generate a local key and store it outside tracked files:

```sh
openssl rand -base64 32
```

All API instances must share the same key. Rotating it changes every publication token even when routes stay unchanged. The token only identifies a published revision; it is not an authorization credential. Tests that boot the API generate their own disposable key.

## MeteoSIX key in the API

The API validates `METEOSIX_API_KEY` alongside the signing key, before loading migrations, connecting to PostgreSQL, or listening. Leading and trailing whitespace is trimmed; if missing or empty, the process exits with status `2` naming only the variable. Format is not checked and MeteoSIX is not probed at startup, so a provider outage never blocks API readiness. Config stores the key in a type that renders as `[REDACTED]` in formatting, logs, and JSON.

Never commit a real key. Make variables that control bootstrap and checks are listed in [Make and quality gates](make-and-quality.md).

## Geographic name providers

Geographic name search and resolution use no environment variables and add no startup requirements. Official CartoCiudad and NGBE endpoints are hardcoded with no feature flag or override, and constructing their clients makes no network requests. Endpoint behavior is documented in the [HTTP API reference](http-api.md).

Back to the [reference index](README.md).
