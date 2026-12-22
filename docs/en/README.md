# Sae Fora documentation

[Galego](../README.md)

These docs explain how Sae Fora works today and how to work in the repository. Galician is the canonical source language under [`docs/`](../README.md), and the full English mirror lives here under `docs/en/`. The public web app is published in five languages (`gl`, `es`, `en`, `fr`, `de`).

## Document types

We follow [Diátaxis](https://diataxis.fr/), so each page answers one kind of question:

| Type | Purpose | Location |
|---|---|---|
| Tutorials | Learn by walking through a complete scenario. | [`tutorials/`](tutorials/README.md) |
| How-to guides | Solve a specific task when you already know your goal. | [`how-to/`](how-to/README.md) |
| Reference | Look up exact commands, config, schema, and API contracts. | [`reference/`](reference/README.md) |
| Explanations | Understand how the system fits together and why it works this way. | [`explanation/`](explanation/README.md) |

## Areas

Each area index groups the documents covering the same part of the system:

- [Platform](areas/platform.md): repository layout, Make commands, health API, database, web client, and quality gates.
- [Forecast](areas/forecast.md): MeteoSIX 1 km WRF sync, normalization, archive, and point queries.
- [Hiking evaluation](areas/hiking.md): candidate windows and `hiking-v1` criteria.
- [Route catalog](areas/routes.md): GPX import, editorial review, publication, and public reading.

## Where to start

- **Contributing:** read [contributing](contributing.md), set up your environment with the [English README](../../README.en.md), and check the [database schema](reference/schema.md) before changing persistence.
- **Checking a route:** follow [check weather windows for a route](how-to/consult-route-windows.md), from the catalog to each window's conditions.
- **Checking a point:** follow [check weather windows for a point](how-to/consult-location-windows.md) by name, coordinates, or map, and read [how location consultation works](explanation/location-consultation.md) and its limits. The [HTTP API reference](reference/http-api.md#location-evaluation) lists its endpoints.
- **Operating forecasts:** commands live in the [CLI reference](reference/cli.md).
- **Operating the catalog:** start with [first local route publication](tutorials/first-route-publication.md) or jump to [manage the editorial route lifecycle](how-to/manage-routes.md).
- **Understanding the system:** read the [forecast area](areas/forecast.md) and the [database schema](reference/schema.md) to see how targets, model runs, archive, and cache connect.

## Keeping docs accurate

If a change alters commands, configuration, schema, observable behavior, or the developer workflow, update the affected docs in the same change. `make check-docs` (part of `make check`) fails on broken relative links or anchors and on any migration table missing from the schema diagrams in either Galician or English.
