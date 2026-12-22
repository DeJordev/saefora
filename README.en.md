# Sae Fora

[Galego](README.md) · [Castellano](README.es.md)

Sae Fora helps you pick good weather windows for outdoor activities in Galicia. It shows why each time slot looks good, mixed, or bad using forecasts you can inspect, and lets you compare them against past station observations.

## What it does today

Sae Fora runs live at [saefora.com](https://saefora.com) and works locally for development. Today you can:

- Pull, normalize, and archive MeteoSIX 1 km WRF forecasts from the command line. See [forecast operations](docs/en/contributing.md#forecast-operations).
- Import, review, and publish hiking routes, then browse the published catalog.
- Evaluate candidate hiking windows with the `hiking-v1` policy. Published routes round their planned duration up to the next full hour and are evaluated up to 12 hours after rounding. For any single point chosen by name, coordinates, or on the map, you can pick 2-, 4-, or 6-hour windows.
- Archive daily observations from MeteoGalicia stations from the command line and browse daily summaries, hourly readings, and year-over-year comparisons.
- Use all of this through a public REST API and a static web app in Galician, Spanish, English, French, and German (`gl`, `es`, `en`, `fr`, `de`).

Evaluations help you decide, not guarantee the weather or make a route safe. Periodic forecast and observation sync, route reconciliation, backups, and hardened VPS deployment live in `deploy/` (see [set up and maintain servers](docs/en/how-to/operate-servers.md)). There are no user accounts, tracking, user-submitted content, or climbing support.

## Principles

- Explain the conditions instead of hiding them behind an opaque score.
- Keep forecasts, observations, and inferences distinct.
- Show data sources, quality flags, and missing values openly.
- Never guarantee future weather or route safety.
- Collect and keep only the data the app needs.

## Requirements and local setup

You need Go 1.26.0, Node.js 24.19.0 with npm, Make, Git, and a Compose-compatible container runtime.

From a clean checkout, this sequence is verified end to end:

```sh
make bootstrap
make dev-db
make migrate
make test-integration
make generate
make generate
make check
```

`make bootstrap` installs the pinned tools, dependencies, and test Chromium without starting services. See [contributing](docs/en/contributing.md) for the empty-volume integration setup and the full command surface.

## Documentation

The [technical documentation](docs/en/README.md) covers tutorials, how-to guides, reference material, and design explanations. The Galician source lives at [`docs/README.md`](docs/README.md).

## Stack

- Go backend using the standard library `net/http`.
- OpenAPI-first REST API.
- Static Nuxt, Vue, and TypeScript web client.
- PostgreSQL with PostGIS.

Production serves Nuxt's prerendered static output and needs no Node.js process.

## License

The code is licensed under the [GNU Affero General Public License v3.0](LICENSE). Data sources bundled or queried by the app have their own licenses and attribution rules, documented per source.
