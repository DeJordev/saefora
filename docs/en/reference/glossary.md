# Glossary

[Galego](../../reference/glossary.md)

These terms keep what is requested, what the source returns, what is archived, how conditions are evaluated, and how a route gets published clearly separated. The technical column names the Go type, function, or SQL table behind each concept today (not every concept has a public screen).

| Term | Meaning in this codebase | Technical identifier |
|---|---|---|
| Point query | Ephemeral request for one coordinate; the cache keys on the normalized cell center. | `pointquery.Service.Query` |
| Forecast target | Approved coordinate tracked continuously, with one or more origins. | `forecast_target_references` |
| Forecast target revision | Identity of a requested coordinate; references record its active period. | `forecast_target_revisions` |
| Effective forecast point | Coordinate the source actually used for a value; it may differ from the requested point. | `NumericValue.EffectivePoint` |
| Forecast | Future estimate attributed to one model run. | `forecast.NumericValue` |
| Forecast variable | Canonical meteorological quantity independent of the source field name. | `forecast.CanonicalVariable` |
| Forecast absence | Explicit missing value, carrying its cause when known. | `forecast.NumericAbsence` |
| Model run | Identity of model, grid, and reference time. | `forecast_runs` |
| Observed run | Latest run seen at the source and recorded during sync. | `forecast_observed_runs` |
| Promoted run | Run accepted as current after attempting every active target. | `forecast_promoted_runs` |
| Partial run | Run with only some targets, variables, or valid times available. | `operations.SyncOutcomePartial` |
| Archive gap | Missing expected run between two observed runs, with no inferred cause. | `forecast_archive_gaps` |
| Forecast series | Data from the same model and grid across valid times. | `forecast_values` |
| Current series | Series belonging to the latest promoted run, even when partial. | `forecast_promoted_runs` |
| Forecast horizon | Span of valid times actually available. | `valueHorizon` |
| Solar info | Sunrise, solar noon, and sunset by civil date; not a WRF variable. | `forecast.SolarDay` |
| Weather archive | Historical store holding forecasts and explicit absences. | `forecast_values` |
| Candidate window | Interval of the planned duration starting on the hour; every one is evaluated. | `hiking.Window` |
| Activity window | Candidate window rated favorable for hiking; does not certify safety. | `hiking.CategoryFavorable` |
| Condition evaluation | Explainable reading of a forecast using visible criteria. | `windows.Evaluate` |
| Condition indicator | Independent rating for precipitation, wind, temperature, or daylight. | `hiking.IndicatorResult` |
| Limiting condition | Primary reading driving a mixed or unfavorable rating. | `hiking.Window.LimitingCondition` |
| Incomplete evaluation | Result with no overall category because a required value that could change it is missing. | `hiking.CategoryIncomplete` |
| Informational warning | Relevant fact shown without altering the window's category. | `hiking.WarningCode` |
| Evaluation policy | Versioned, shared rules used to interpret conditions. | `windows.PolicyVersion` |
| Evaluation point | Point checked across the entire candidate window, without simulating movement along the trail. | `hiking.PointForecast` |

## Route catalog

| Term | Meaning in this codebase | Technical identifier |
|---|---|---|
| Route | Curated hiking itinerary with a stable identity. | `routes` |
| Route revision | Editorial version holding content and decisions without automatically replacing the public one. | `route_revisions` |
| Draft route | Private imported revision still waiting for validation and human review. | `route_revisions` |
| Published route | Route whose approved revision was explicitly published and remains eligible. | `routes.current_public_revision_id` |
| Camino stage | Section of a Camino de Santiago that its source publishes as a separate route. | `publicroute.SyncedText.Camino` |
| Display name | Readable form of the source name; only case, separators, and spaces change, and the original is kept. | `publicroute.SyncedText.DisplayName` |
| Withdrawn route | Route removed from the public catalog while keeping its identity and history. | `route_withdrawal_decisions` |
| Planned duration | Positive editorial minutes; publication has no duration cap, while evaluation supports up to 12 hours. | `route_revisions` |

See [canonical weather variables](weather-variables.md) or return to the [reference index](README.md).
