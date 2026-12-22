# Geographic name search

[Galego](../../explanation/geographic-name-search.md)

Geographic name search fetches transient candidates from Spain's CartoCiudad populations and NGBE (Nomenclátor Xeográfico Básico de España). A candidate is never a confirmed location: selecting one resolves a representative point, which still has to pass Galicia eligibility on confirmation.

## Current wiring

Adapters live in [`internal/locationexperience/cartociudad`](../../../internal/locationexperience/cartociudad) and [`internal/locationexperience/ngbe`](../../../internal/locationexperience/ngbe), use cases in [`internal/locationexperience/search`](../../../internal/locationexperience/search) and [`internal/locationexperience/resolve`](../../../internal/locationexperience/resolve), and the shared limiter in [`internal/locationexperience/searchlimit`](../../../internal/locationexperience/searchlimit). `POST /api/v1/geographic-name-searches` and `POST /api/v1/geographic-name-resolutions` are wired by default with no environment variables (see the [HTTP API reference](../reference/http-api.md#geographic-name-search)).

## Resolution projection

The public response keeps source, ID, official NGBE class, supplied labels, and representative point (including points outside Galicia; confirmation rejects them). Zero on a single axis is valid; `(0, 0)` is a placeholder and rejected. Any mismatch (wrong ID including leading zeros, empty name, invalid UTF-8, excluded class, or unusable point) fails with no partial output or echoed values.

## CartoCiudad candidates

Each call queries one Galician province (A Coruña, Lugo, Ourense, Pontevedra) at `https://www.cartociudad.es/geocoder/api/geocoder/candidates` with the trimmed text, province filter, limit `35`, and all types excluded except `poblacion` and `ngbe` (the autonomous-community filter is skipped as unreliable).

- Populations match by type and keep their name, never exposing their `(0, 0)` placeholder.
- `ngbe` candidates keep the numeric ID (stripping `ngbe_`) and point for NGBE confirmation; the official name comes from NGBE because CartoCiudad blends it with the street address.
- Known excluded types are dropped without marking incompleteness; null or unknown items are dropped and set `mayBeIncomplete`.
- CartoCiudad caps responses at 2 populations and 3 `ngbe` hits; hitting those caps or seeing more than 35 decoded items marks the list possibly incomplete.

## CartoCiudad population resolution

A separate client calls `https://www.cartociudad.es/geocoder/api/geocoder/find` with only the exact ID and `poblacion` (never query text). It requires an exact ID match, type `poblacion`, a name, and a usable non-`(0, 0)` representative point (area geometry is ignored). `204` or `404` means missing population, separate from upstream errors.

## Official NGBE items

Each `ngbe` candidate is verified at `https://api-features.ign.es/collections/namedplace/items` with a 1–20 digit ID. Only ID, `codigo_ngbe`, official `etiqueta`, and one WGS 84 point are read (links are never followed). Mismatched IDs, empty fields, or bad geometries mark the item invalid; `404` is reported separately.

Required attribution: **NGBE Continua CC-BY 4.0 ign.es** and CartoCiudad (CC BY 4.0, scne.es).

## Candidate admission

Pure rules (no I/O or logs):

- Populations pass with ID and name, always unresolved until picked.
- `ngbe` items pass only when the official item matches the ID, sits within `≤ 5 m` (haversine), and belongs to Annex II allowed families (`2.1.x`, `4.x`, `5.x`, `6.x`). Families `1.x`, `2.2.x`, `2.3.x`, and `3.x` are excluded cleanly. Unknown codes or mismatches beyond 5 m drop the item and flag `mayBeIncomplete` (counted separately with no names or coordinates). Only complete codes up to 3 dot-separated levels count (`4` or `2.1` alone are unknown). Candidates from different sources are never merged.

## Search orchestration

Validates text and context, calls all four provinces in parallel, then merges in fixed order (A Coruña, Lugo, Ourense, Pontevedra). Considers up to `20` candidates, fetches up to `12` NGBE items (4 at a time, no pagination or retries), and returns up to `10` admitted hits. Any cap, upstream error, or failed cross-check sets `mayBeIncomplete: true`. With zero admitted hits, a failure or timeout returns "search unavailable", never "no matches". Search budget: 5 seconds (caller cancellation always wins).

## Limits and privacy

Per-request timeout: 3 seconds. Body caps: `256 KiB` (candidates), `1 MiB` (`find`), `64 KiB` (NGBE). No retries or redirects (so query text never leaves for another host). Sends only `User-Agent: saefora` (no visitor IP, cookies, headers, or credentials). Errors never echo text, ID, URL, or response body.

Up to **4 concurrent operations** share one limiter across search and resolution (the 5th returns `busy` immediately without calling upstream). The single structured log, `location.search`, records status, result count, read/failure/mismatch counts, and duration. All behaviors are tested locally against deterministic fixtures derived from November 2026 public samples (dated observations, not permanent format guarantees).

Back to [explanations](README.md).
