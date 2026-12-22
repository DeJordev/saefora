# Database schema

[Galego](../../reference/schema.md)

Overview of the tables left by `db/migrations/`, grouped by area. Migrations are the source of truth for columns, types, and constraints; these diagrams highlight keys, relationships, and identifying columns.

`make check` verifies that these diagrams name the exact tables created by the migrations (in both Galician and English). Whenever a migration adds, renames, or drops a table, update both documents.

## How to read the diagrams

- `PK` is the primary key, `FK` is a foreign key, and `UK` is part of a `UNIQUE` constraint.
- Solid line: declared foreign key. Dashed line: logical relationship without a foreign key (shared `model`, `grid`, and `model_run`).
- All timestamps are `TIMESTAMPTZ`. Enumerated values are stored as `TEXT` guarded by `CHECK` constraints.
- A table can appear in more than one diagram to show cross-area links.

## Forecast targets

`forecast_target_revisions` stores each requested coordinate once. `forecast_target_references` links a source reference to a revision during its active window; the active row has a null `valid_until` (at most one per source reference).

```mermaid
erDiagram
    forecast_target_revisions ||--o{ forecast_target_references : "locates"
    forecast_target_revisions {
        bigint id PK
        float8 latitude UK
        float8 longitude UK
        timestamptz created_at
    }
    forecast_target_references {
        bigint id PK
        text source_capability UK
        text source_reference UK
        bigint target_revision_id FK
        timestamptz valid_from UK
        timestamptz valid_until
    }
```

## Forecast archive

The archive is longitudinal: one row per target revision, run, variable, effective point, and valid instant. Absences are stored as explicit rows with their cause, never nulls. Solar info belongs to no run and is keyed by civil date. Raw provider responses are kept compressed separately.

```mermaid
erDiagram
    forecast_target_revisions ||--o{ forecast_values : "has"
    forecast_target_revisions ||--o{ forecast_sky_conditions : "has"
    forecast_target_revisions ||--o{ forecast_value_absences : "has"
    forecast_target_revisions ||--o{ forecast_solar_days : "has"
    forecast_target_revisions ||--o{ forecast_solar_absences : "has"
    forecast_runs ||..o{ forecast_values : "produces"
    forecast_runs ||..o{ forecast_sky_conditions : "produces"
    forecast_runs ||..o{ forecast_value_absences : "leaves missing"
    forecast_runs ||..o{ forecast_raw_responses : "originates"
    forecast_values {
        bigint id PK
        bigint target_revision_id FK,UK
        text model UK
        text grid UK
        timestamptz model_run UK
        timestamptz valid_instant UK
        text variable UK
        text unit UK
        float8 value
        float8 effective_latitude UK
        float8 effective_longitude UK
        text source_field
        text source_version
    }
    forecast_sky_conditions {
        bigint id PK
        bigint target_revision_id FK,UK
        text model UK
        text grid UK
        timestamptz model_run UK
        timestamptz valid_instant UK
        text code
        float8 effective_latitude UK
        float8 effective_longitude UK
    }
    forecast_value_absences {
        bigint id PK
        bigint target_revision_id FK,UK
        text model UK
        text grid UK
        timestamptz model_run UK
        timestamptz valid_instant UK
        text source_field UK
        text cause
        text detail
    }
    forecast_solar_days {
        bigint id PK
        bigint target_revision_id FK,UK
        date civil_date UK
        timestamptz sunrise
        timestamptz solar_noon
        timestamptz sunset
        int duration_seconds
    }
    forecast_solar_absences {
        bigint id PK
        bigint target_revision_id FK,UK
        date civil_date UK
        text cause
        text detail
    }
    forecast_raw_responses {
        bigint id PK
        text model
        text grid
        timestamptz model_run
        timestamptz retrieved_at
        bytea compressed_response
    }
```

## Model runs and operations

`forecast_runs` identifies each model run once. `forecast_observed_runs` and `forecast_promoted_runs` track the observed and promoted runs per model and grid. `forecast_sync_passes` records which active targets were attempted for a run; `forecast_sync_jobs` and `forecast_prune_jobs` summarize each `sync` and `prune` invocation, and `forecast_archive_gaps` records gaps between archived runs.

```mermaid
erDiagram
    forecast_runs ||--o| forecast_observed_runs : "is observed"
    forecast_runs ||--o| forecast_promoted_runs : "is promoted"
    forecast_runs ||--o{ forecast_sync_passes : "synced in"
    forecast_sync_passes ||--o{ forecast_sync_pass_targets : "attempts"
    forecast_target_revisions ||--o{ forecast_sync_pass_targets : "attempted in"
    forecast_runs ||--o{ forecast_archive_gaps : "precedes"
    forecast_runs ||--o{ forecast_archive_gaps : "follows"
    forecast_runs |o--o{ forecast_sync_jobs : "summarizes"
    forecast_runs {
        bigint id PK
        text model UK
        text grid UK
        timestamptz model_run UK
        timestamptz observed_at
    }
    forecast_observed_runs {
        text model PK
        text grid PK
        bigint current_run_id FK
        timestamptz updated_at
    }
    forecast_promoted_runs {
        text model PK
        text grid PK
        bigint current_run_id FK
        timestamptz updated_at
    }
    forecast_sync_passes {
        bigint id PK
        bigint run_id FK
        timestamptz started_at
    }
    forecast_sync_pass_targets {
        bigint id PK
        bigint pass_id FK,UK
        bigint target_revision_id FK,UK
        timestamptz attempted_at
        boolean succeeded
        text failure_category
    }
    forecast_archive_gaps {
        bigint id PK
        text model UK
        text grid UK
        bigint previous_run_id FK,UK
        bigint next_run_id FK,UK
        timestamptz starts_at
        timestamptz ends_at
        text cause
    }
    forecast_sync_jobs {
        bigint id PK
        bigint run_id FK
        timestamptz started_at
        timestamptz finished_at
        text outcome
        text failure_category
        int target_count
        int retry_count
    }
    forecast_prune_jobs {
        bigint id PK
        timestamptz started_at
        timestamptz finished_at
        text outcome
        text failure_category
        bigint raw_response_count
        bigint point_generation_count
    }
```

`forecast_sync_jobs` also stores counters for succeeded/failed targets, values, absences, rejections, corrections, and gaps.

## Point-query cache

A generation (`forecast_point_generations`) caches one run's result for a normalized 500 m grid cell (by cell indices), without storing the queried coordinate. Deleting the run or generation cascades to its rows.

```mermaid
erDiagram
    forecast_runs ||--o{ forecast_point_generations : "generates"
    forecast_point_generations ||--o{ forecast_point_values : "contains"
    forecast_point_generations ||--o{ forecast_point_value_absences : "contains"
    forecast_point_generations ||--o{ forecast_point_solar_days : "contains"
    forecast_point_generations ||--o{ forecast_point_solar_absences : "contains"
    forecast_point_generations ||--o{ forecast_point_raw_responses : "retains"
    forecast_point_generations {
        bigint id PK
        bigint run_id FK,UK
        bigint easting_index UK
        bigint northing_index UK
        timestamptz created_at
    }
    forecast_point_values {
        bigint id PK
        bigint generation_id FK,UK
        timestamptz valid_instant UK
        text variable UK
        text unit UK
        float8 value
        float8 effective_latitude UK
        float8 effective_longitude UK
    }
    forecast_point_value_absences {
        bigint id PK
        bigint generation_id FK,UK
        timestamptz valid_instant UK
        text source_field UK
        text cause
        text detail
    }
    forecast_point_solar_days {
        bigint id PK
        bigint generation_id FK,UK
        date civil_date UK
        timestamptz sunrise
        timestamptz solar_noon
        timestamptz sunset
    }
    forecast_point_solar_absences {
        bigint id PK
        bigint generation_id FK,UK
        date civil_date UK
        text cause
        text detail
    }
    forecast_point_raw_responses {
        bigint id PK
        bigint generation_id FK
        timestamptz retrieved_at
        bytea compressed_response
    }
```

## Route catalog

- **`routes`:** immutable UUID identity and `current_public_revision_id` pointer (null after draft import). A withdrawn route (`withdrawn_at`) leaves the catalog while retaining its ID, last public revision, and history; only publishing a new approved revision clears that marker.
- **`route_revisions` and `route_revision_points`:** successive revisions holding the private GPX, source, WGS 84 `LineString` track, distance, ascent, editorial/rights fields, and planned duration. Evaluation points (0–5) are stored in contiguous order; GPX elevation can be negative, while editorial overrides require non-negative values and a source. A constraint enforces that `current_public_revision_id` belongs to the same route.
- **`route_duplicate_resolutions`:** explicit duplicate decisions (`existing_route` or `distinct_identity`). `resolved_into_revision_id` marks a consumed draft; `derived_from_revision_id` and `duplicate_resolution_id` link the new revision.
- **`route_revision_decisions` and `route_boundary_findings`:** `editorial_state` tracks `draft`, `validated`, `approved`, or `rejected`. Validating freezes content; approving never publishes. Each revision allows one decision per kind (at most one approval or rejection with reasons). Boundary findings are private evidence.
- **`route_target_stagings` and `route_target_references`:** durable target-preparation intent (becomes `ready` once all references have confirmed IDs; `ready` does not mean public). Cancellation (editorial or source `sync:osm`/`sync:xunta`) or permission expiry closes staging and leaves references pending retirement. Target revision IDs are not foreign keys; access goes through the registry interface.
- **`route_publication_decisions`:** single transaction updating `current_public_revision_id`, clearing `withdrawn_at`, and marking the replaced revision's (`replaced_revision_id`) references for retirement. Only successful publications are recorded.
- **`route_sync_blocks`:** republish block tied to manual withdrawal of a sourced route (one active block per route). Lifting it records timestamp, actor, private reason, and highest revision in one step.
- **`route_withdrawal_decisions`:** manual or source withdrawal (`source_withdrawn_through_revision` blocks restoring earlier or equal revisions without creating an operator block). Reasons are private.
- **`route_permission_expiries`:** automatic expiry log (`effective_at` vs. `recorded_at`), no actor, leaves `withdrawn_at` alone. Routes stop being eligible at `effective_at` even before this row is written.
- **`route_revision_municipalities`:** concellos each public revision crosses (official code and projected length inside it) with the CNIG/IGN boundary edition used. Derived data: reconciliation completes it and it is deleted with its revision. Boundaries are not stored in any table.
- **`route_reconciliation_attempts`:** latest selection attempt per revision (`attempted_at` and monotonic `attempt_order`) for a fair shared queue: never-attempted first, then oldest attempt.
- **`origin = synced` (`route_source_identities`, `route_revision_sources`):** synced revisions hold no raw GPX or manual rights/permission fields, require 1–720 minutes, and store immutable provenance alongside an automatic `validate` decision (never `approved`). Rolling back this migration fails while any synced revision exists.

```mermaid
erDiagram
    routes ||--o{ route_revisions : "has"
    route_revisions ||--o{ route_revision_points : "has"
    routes ||--o{ route_duplicate_resolutions : "originates"
    route_revisions ||--o{ route_duplicate_resolutions : "resolves"
    route_revisions ||--o{ route_revision_decisions : "decides"
    route_revision_decisions ||--o| route_boundary_findings : "accepts"
    route_revisions ||--o| route_target_stagings : "stages"
    route_revisions ||--o| route_reconciliation_attempts : "attempts"
    route_revisions ||--o{ route_revision_municipalities : "crosses"
    route_target_stagings ||--o{ route_target_references : "registers"
    route_revision_points ||--o| route_target_references : "identifies"
    route_target_stagings ||--o| route_publication_decisions : "publishes"
    route_publication_decisions ||--o| route_publication_decisions : "replaces"
    route_publication_decisions ||--o| route_withdrawal_decisions : "withdraws"
    route_publication_decisions ||--o| route_permission_expiries : "expires"
    routes ||--o| route_source_identities : "identifies"
    route_source_identities ||--o{ route_revision_sources : "originates"
    route_source_identities ||--o{ route_sync_blocks : "limits"
    route_withdrawal_decisions ||--o| route_sync_blocks : "justifies"
    route_revisions ||--o| route_sync_blocks : "links"
    route_revisions ||--o| route_revision_sources : "comes from"
    routes {
        uuid id PK
        timestamptz created_at
        bigint current_public_revision_id FK
        timestamptz withdrawn_at
    }
    route_revisions {
        bigint id PK
        uuid route_id FK
        integer revision_number UK
        text source
        bytea raw_gpx
        geometry track
        float8 distance_m
        float8 calculated_ascent_m
        text name_gl
        text short_description_gl
        text name_es
        text short_description_es
        text spanish_review_status
        text author
        text rights_basis
        text rights_description
        text public_attribution
        text permission_evidence_reference
        timestamptz rights_reviewed_at
        text rights_review_status
        timestamptz access_reviewed_at
        text access_review_status
        timestamptz permission_expires_at
        integer intended_duration_minutes
        float8 editorial_ascent_m
        text editorial_ascent_source
        bigint resolved_into_revision_id FK
        bigint derived_from_revision_id FK
        bigint duplicate_resolution_id FK
        text editorial_state
        text origin
        timestamptz created_at
    }
    route_revision_points {
        bigint id PK
        bigint route_revision_id FK,UK
        integer ordinal UK
        integer gpx_index UK
        float8 gpx_elevation_m
        float8 editorial_altitude_m
        text editorial_altitude_source
        timestamptz created_at
    }
    route_duplicate_resolutions {
        bigint id PK
        uuid source_route_id FK
        bigint source_revision_id FK
        text decision_kind
        text actor
        timestamptz decided_at
        uuid_array candidate_route_ids
        bigint_array candidate_revision_ids
        uuid target_route_id FK
        bigint created_revision_id FK
        text distinct_reason
        timestamptz created_at
    }
    route_revision_decisions {
        bigint id PK
        uuid route_id FK
        bigint route_revision_id FK,UK
        text decision_kind UK
        text actor
        timestamptz decided_at
        text previous_state
        text resulting_state
        text_array reasons
        text content_digest
        text boundary_edition
        text track_identity
        text geographic_status
        text geographic_reason
        timestamptz created_at
    }
    route_boundary_findings {
        bigint id PK
        bigint decision_id FK,UK
        text decision_kind FK
        text boundary_edition
        text track_identity
        text affected
        text reviewer
        timestamptz reviewed_at
        text evidence
        text rationale
        boolean whole_route_in_galicia
        timestamptz created_at
    }
    route_target_stagings {
        bigint route_revision_id PK,FK
        uuid route_id FK
        text status
        timestamptz created_at
        timestamptz ready_at
        text closure_kind
        timestamptz closed_at
        timestamptz closure_recorded_at
        text cancelled_by
        text cancellation_reason
        text retirement_status
        integer retirement_attempts
        timestamptz last_retirement_attempt_at
        timestamptz retired_at
    }
    route_target_references {
        bigint route_revision_id PK,FK
        integer ordinal PK,FK
        text source_reference UK
        float8 latitude
        float8 longitude
        bigint target_revision_id
        timestamptz confirmed_at
        text retirement_outcome
        timestamptz retired_at
    }
    route_publication_decisions {
        bigint id PK
        uuid route_id FK
        bigint route_revision_id FK,UK
        text outcome
        text actor
        timestamptz decided_at
        timestamptz created_at
        bigint replaced_revision_id FK
    }
    route_withdrawal_decisions {
        bigint id PK
        uuid route_id FK
        bigint route_revision_id FK,UK
        text actor
        text reason
        timestamptz decided_at
        timestamptz created_at
        int source_withdrawn_through_revision
    }
    route_reconciliation_attempts {
        bigint route_revision_id PK,FK
        timestamptz attempted_at
        bigint attempt_order UK
    }
    route_permission_expiries {
        bigint id PK
        uuid route_id FK
        bigint route_revision_id FK,UK
        timestamptz effective_at
        timestamptz recorded_at
        timestamptz created_at
    }
    route_sync_blocks {
        bigint route_revision_id PK,FK
        uuid route_id FK
        timestamptz lifted_at
        text lifted_by
        text lift_reason
        integer lifted_through_revision
        timestamptz created_at
    }

    route_source_identities {
        uuid route_id PK,FK
        text provider UK
        text source_key UK
        timestamptz created_at
    }
    route_revision_sources {
        bigint route_revision_id PK,FK
        uuid route_id FK
        text origin FK
        text name_text
        text name_lang
        text source_url
        text license
        text license_url
        text attribution
        text attribution_url
        text author
        timestamptz extracted_at
        date source_updated_on
        text updated_on_kind
        date portal_updated_on
        text source_version
        text content_sha256
        text route_character
        text duration_kind
        text elevation_model
        text elevation_license
        text elevation_license_url
        text elevation_attribution
        text elevation_input_sha256
        timestamptz created_at
    }
```

`route_osm_inventories` archives each complete OpenStreetMap inventory (Overpass database timestamp, count of admitted relations, and capture time). If the next inventory drops by more than 20%, it cannot trigger absence withdrawals. Rows are append-only.

```mermaid
erDiagram
    route_osm_inventories {
        bigint id PK
        timestamptz source_timestamp
        integer admitted_count
        timestamptz captured_at
    }
```

## Controlled values

These codes are enforced by migration `CHECK` constraints. Open job rows have no `outcome` or `failure_category` yet; the category also stays null when the outcome is not a failure.

| Column | Allowed values |
|---|---|
| `forecast_value_absences.cause`, `forecast_solar_absences.cause`, `forecast_point_value_absences.cause`, `forecast_point_solar_absences.cause` | `source_absent`, `target_error`, `normalization_rejected`, `unprocessed` |
| `forecast_archive_gaps.cause` | `unknown` |
| `forecast_sync_jobs.outcome` | `complete`, `partial`, `failed`, `canceled`, `no_targets` |
| `forecast_sync_jobs.failure_category`, `forecast_sync_pass_targets.failure_category` | `provider`, `persistence`, `run_identity`, `canceled`, `unknown` |
| `forecast_prune_jobs.outcome` | `complete`, `failed`, `canceled` |
| `forecast_prune_jobs.failure_category` | `persistence`, `canceled`, `unknown` |
| `route_revisions.spanish_review_status` | `pending`, `reviewed` |
| `route_revisions.rights_basis` | `license`, `express_permission` |
| `route_revisions.rights_review_status`, `route_revisions.access_review_status` | `pending`, `permitted`, `denied` |
| `route_duplicate_resolutions.decision_kind` | `existing_route`, `distinct_identity` |
| `route_revisions.editorial_state`, `route_revision_decisions.previous_state`, `route_revision_decisions.resulting_state` | `draft`, `validated`, `approved`, `rejected` |
| `route_revision_decisions.decision_kind` | `validate`, `approve`, `reject` |
| `route_target_stagings.status` | `staging`, `ready`, `closed` |
| `route_target_stagings.closure_kind` | `cancelled`, `permission_expired` |
| `route_target_stagings.retirement_status` | `pending`, `retired` |
| `route_target_references.retirement_outcome` | `deactivated`, `never_registered` |
| `route_publication_decisions.outcome` | `published` |
| `route_revisions.origin` | `manual`, `synced` |
| `route_source_identities.provider` | `osm`, `xunta` |
| `route_revision_sources.name_lang` | `gl`, `es`, `und` |
| `route_revision_sources.updated_on_kind` | `source_record`, `source_file`, `extraction` |
| `route_revision_sources.route_character` | `tourist_route` |
| `route_revision_sources.duration_kind` | `declared`, `estimated` |

`failed` requires a category; `canceled` requires `canceled`; `complete`, `partial`, and `no_targets` carry no category (`no_targets` also has no run or counters). In `prune`, only `complete` may record positive deletion counts.

## Observation archive

```mermaid
erDiagram
    observation_stations ||--o{ observation_daily : "records"
    observation_stations ||--o{ observation_hourly_windows : "records"
    observation_stations {
        integer id PK
        text name
        geometry position
        double altitude_m
        date synced_through
    }
    observation_daily {
        integer station_id PK,FK
        date day PK
        text parameter PK
        text unit
        smallint quality
        double value
    }
    observation_hourly_windows {
        integer station_id PK,FK
        date day PK
        jsonb measurements
    }
    observation_source_responses {
        bigint id PK
        timestamptz received_at
        text request_url
        bytea gzip_body
    }
```

Station IDs, parameters, and quality codes come from MeteoGalicia. Each revision overwrites the reading for the same UTC day, station, and parameter (omitted rows do not delete archived values). Raw JSON bodies are kept gzip-compressed for 90 days; normalized readings are kept indefinitely.

Hourly windows (`observation_hourly_windows`) store UTC timestamps, parameters, units, and quality codes per station and date (an empty list marks a completed fetch with no measurements). Windows are written only after both 12-hour halves succeed; if two first-time requests race, both return the first stored window.

Back to the [reference index](README.md).
