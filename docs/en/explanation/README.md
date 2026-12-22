# Explanations

[Galego](../../explanation/README.md)

These pages explain how the system fits together and why it is built this way: context, trade-offs, and consequences.

- [Architecture](architecture.md): processes, capabilities, and ports.
- [Liveness and readiness](readiness.md): health checks and schema matching.
- [Public boundary](public-boundary.md): what lives in this repository and how we verify it.
- [Forecast data model](forecast-model.md): targets, model runs, and the archive.
- [Sync and promotion](sync-and-promotion.md): how monitored runs advance.
- [Target reference lifecycle](target-lifecycle.md): activation, deactivation, and revisions.
- [Point cache and privacy](point-cache-and-privacy.md): cell generations and what is never stored.
- [Retention](retention.md): what `prune` deletes and what stays.
- [MeteoSIX normalization](meteosix-normalization.md): canonical mapping and absences.
- [Operational jobs](operation-jobs.md): job states and safe failure categories.
- [Hiking condition evaluation](hiking-evaluation.md): `hiking-v1` policy, categories, and result codes.
- [Route lifecycle](route-lifecycle.md): revisions, publishing, expiry, and reference recovery.
- [Published route evaluation](route-evaluation.md): single-revision consistency, statuses, and timeout.
- [Route detail page](route-detail.md): URL identity, static generation, live fetch, and metadata.
- [Shareable route navigation](route-navigation.md): link parameters and invalid-value cleanup.
- [Route cartography](route-cartography.md): maps, approximate markers, area search, IGN attribution, and privacy.
- [Location consultation](location-consultation.md): confirmed point, durations, days, conditions, links, optional map, and limits.
- [Geographic name search](geographic-name-search.md): sources, candidate admission, resolution, and attribution.

Back to [documentation](../README.md).
