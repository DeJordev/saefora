# Esquema da base de datos

[English](../en/reference/schema.md)

Resumo das táboas creadas polas migracións de `db/migrations/`, agrupadas por área. As migracións son a fonte de verdade para columnas, tipos e restricións; estes diagramas destacan claves, relacións e columnas identificativas.

`make check` comproba que os diagramas nomean exactamente as táboas que deixan as migracións (tanto en galego coma en inglés). Se unha migración engade, renomea ou borra unha táboa, actualiza ambos os documentos.

## Como ler os diagramas

- `PK` é a clave primaria, `FK` unha clave allea e `UK` unha columna dunha restrición `UNIQUE`.
- Liña continua: clave allea declarada. Liña descontinua: relación lóxica sen clave allea (comparten `model`, `grid` e `model_run`).
- Todos os instantes son `TIMESTAMPTZ`. Os enums gárdanse como `TEXT` con restricións `CHECK`.
- Unha táboa pode repetirse en varios diagramas para mostrar como se conectan as áreas.

## Obxectivos de predición

`forecast_target_revisions` garda cada coordenada solicitada unha soa vez. `forecast_target_references` enlaza unha referencia de orixe cunha revisión durante a súa vixencia; a activa ten `valid_until` nulo (só pode haber unha por referencia).

```mermaid
erDiagram
    forecast_target_revisions ||--o{ forecast_target_references : "localiza"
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

## Arquivo de predicións

O arquivo é lonxitudinal: unha fila por revisión de obxectivo, execución, variable, punto efectivo e instante válido. As ausencias gárdanse como filas propias coa súa causa, nunca como nulos. A información solar non pertence a ningunha execución e indéxase por data civil. As respostas orixinais monitorizadas gárdanse comprimidas á parte.

```mermaid
erDiagram
    forecast_target_revisions ||--o{ forecast_values : "ten"
    forecast_target_revisions ||--o{ forecast_sky_conditions : "ten"
    forecast_target_revisions ||--o{ forecast_value_absences : "ten"
    forecast_target_revisions ||--o{ forecast_solar_days : "ten"
    forecast_target_revisions ||--o{ forecast_solar_absences : "ten"
    forecast_runs ||..o{ forecast_values : "produce"
    forecast_runs ||..o{ forecast_sky_conditions : "produce"
    forecast_runs ||..o{ forecast_value_absences : "deixa sen valor"
    forecast_runs ||..o{ forecast_raw_responses : "orixina"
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

## Execucións e operacións

`forecast_runs` identifica cada execución do modelo unha vez. `forecast_observed_runs` e `forecast_promoted_runs` gardan a observada e a promovida por modelo e malla. `forecast_sync_passes` rexistra que obxectivos activos se intentaron nunha execución; `forecast_sync_jobs` e `forecast_prune_jobs` resumen cada invocación de `sync` e `prune`, e `forecast_archive_gaps` rexistra os ocos entre execucións.

```mermaid
erDiagram
    forecast_runs ||--o| forecast_observed_runs : "é a observada"
    forecast_runs ||--o| forecast_promoted_runs : "é a promovida"
    forecast_runs ||--o{ forecast_sync_passes : "sincronízase en"
    forecast_sync_passes ||--o{ forecast_sync_pass_targets : "intenta"
    forecast_target_revisions ||--o{ forecast_sync_pass_targets : "é intentada en"
    forecast_runs ||--o{ forecast_archive_gaps : "precede"
    forecast_runs ||--o{ forecast_archive_gaps : "segue"
    forecast_runs |o--o{ forecast_sync_jobs : "resume"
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

`forecast_sync_jobs` tamén conta obxectivos correctos/fallidos, valores, ausencias, rexeitamentos, correccións e ocos.

## Caché de consultas puntuais

Cada xeración (`forecast_point_generations`) garda o resultado dunha execución para unha cela da malla normalizada de 500 m (polos seus índices), sen gardar a coordenada consultada. Borrar a execución ou a xeración borra en cascada as súas filas.

```mermaid
erDiagram
    forecast_runs ||--o{ forecast_point_generations : "xera"
    forecast_point_generations ||--o{ forecast_point_values : "contén"
    forecast_point_generations ||--o{ forecast_point_value_absences : "contén"
    forecast_point_generations ||--o{ forecast_point_solar_days : "contén"
    forecast_point_generations ||--o{ forecast_point_solar_absences : "contén"
    forecast_point_generations ||--o{ forecast_point_raw_responses : "conserva"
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

## Catálogo de rutas

- **`routes`:** identidade UUID inmutable e punteiro `current_public_revision_id` (nulo tras importar un borrador). Unha ruta retirada (`withdrawn_at`) sae do catálogo pero conserva ID, última revisión pública e historial; só publicar unha revisión nova aprobada retira esa marca.
- **`route_revisions` e `route_revision_points`:** revisións sucesivas co GPX privado, fonte, trazado WGS 84 (`LineString`), distancia, ascenso, campos editoriais/dereitos e duración prevista. Os puntos de avaliación (0–5) van en orde contigua; a elevación GPX pode ser negativa, mentres que a editorial esixe valor non negativo e fonte. Unha restrición garante que a revisión pública pertence á mesma ruta.
- **`route_duplicate_resolutions`:** decisións explícitas sobre trazas duplicadas (`existing_route` ou `distinct_identity`). `resolved_into_revision_id` marca un borrador consumido; `derived_from_revision_id` e `duplicate_resolution_id` trazan a nova revisión.
- **`route_revision_decisions` e `route_boundary_findings`:** `editorial_state` segue `draft`, `validated`, `approved` ou `rejected`. Validar conxela o contido; aprobar nunca publica. Cada revisión admite unha decisión por tipo (máximo unha aprobación ou rexeitamento con motivos). Os achados fronteirizos son evidencia privada.
- **`route_target_stagings` e `route_target_references`:** intención durable da preparación dos obxectivos (pasa a `ready` cando todos teñen ID confirmado; `ready` non significa pública). A cancelación (editorial ou de fonte `sync:osm`/`sync:xunta`) ou caducidade pecha a preparación e deixa pendente a retirada das referencias. O ID de obxectivo non é FK: accédese pola interface do rexistro.
- **`route_publication_decisions`:** transacción única que cambia `current_public_revision_id`, limpa `withdrawn_at` e marca as referencias da revisión substituída (`replaced_revision_id`) para retirada. Só se rexistran publicacións exitosas.
- **`route_sync_blocks`:** bloqueo de republicación asociado á retirada manual dunha ruta con identidade de orixe (un activo por ruta). O levantamento garda data, actor, motivo privado e revisión máxima nunha operación.
- **`route_withdrawal_decisions`:** retirada manual ou de fonte (`source_withdrawn_through_revision` impide restaurar cunha revisión anterior ou igual; non crea bloqueo do operador). O motivo é privado.
- **`route_permission_expiries`:** rexistro automático de caducidade (`effective_at` fronte a `recorded_at`), sen actor e sen marcar `withdrawn_at`. A ruta deixa de ser elixible en `effective_at` aínda que esta fila non exista.
- **`route_revision_municipalities`:** concellos que percorre cada revisión pública (código oficial e lonxitude proxectada dentro del) coa edición do límite CNIG/IGN usada. Son datos derivados: a reconciliación complétaos e bórranse coa súa revisión. Os límites non se gardan en ningunha táboa.
- **`route_reconciliation_attempts`:** último intento por revisión (`attempted_at` e `attempt_order` monotónico) para manter unha cola xusta: primeiro as nunca intentadas, despois as máis antigas.
- **`origin = synced` (`route_source_identities`, `route_revision_sources`):** as revisións sincronizadas non gardan GPX nin campos editoriais/permiso da vía manual, esixen 1–720 min e gardan a procedencia inmutable xunto coa decisión automática `validate` (nunca `approved`). Reverter esta migración falla se existe algunha revisión sincronizada.

```mermaid
erDiagram
    routes ||--o{ route_revisions : "ten"
    route_revisions ||--o{ route_revision_points : "ten"
    routes ||--o{ route_duplicate_resolutions : "orixina"
    route_revisions ||--o{ route_duplicate_resolutions : "resolve"
    route_revisions ||--o{ route_revision_decisions : "decide"
    route_revision_decisions ||--o| route_boundary_findings : "acepta"
    route_revisions ||--o| route_target_stagings : "prepara"
    route_revisions ||--o| route_reconciliation_attempts : "intenta"
    route_revisions ||--o{ route_revision_municipalities : "percorre"
    route_target_stagings ||--o{ route_target_references : "rexistra"
    route_revision_points ||--o| route_target_references : "identifica"
    route_target_stagings ||--o| route_publication_decisions : "publica"
    route_publication_decisions ||--o| route_publication_decisions : "substitúe"
    route_publication_decisions ||--o| route_withdrawal_decisions : "retira"
    route_publication_decisions ||--o| route_permission_expiries : "caduca"
    routes ||--o| route_source_identities : "identifica"
    route_source_identities ||--o{ route_revision_sources : "orixina"
    route_source_identities ||--o{ route_sync_blocks : "limita"
    route_withdrawal_decisions ||--o| route_sync_blocks : "xustifica"
    route_revisions ||--o| route_sync_blocks : "vincula"
    route_revisions ||--o| route_revision_sources : "procede"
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

`route_osm_inventories` garda cada inventario completo de OpenStreetMap (data de Overpass, número de relacións admitidas e cando se leu). Se o seguinte inventario baixa máis dun 20 %, non se usa para retirar rutas por ausencia. É *append-only*.

```mermaid
erDiagram
    route_osm_inventories {
        bigint id PK
        timestamptz source_timestamp
        integer admitted_count
        timestamptz captured_at
    }
```

## Valores controlados

Estes son os códigos admitidos polas restricións `CHECK`. Un traballo aberto aínda non ten `outcome` nin `failure_category`; a categoría tamén queda baleira cando non houbo fallo.

| Columna | Valores admitidos |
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

`failed` esixe categoría; `canceled` esixe `canceled`; `complete`, `partial` e `no_targets` non levan categoría (`no_targets` tampouco leva execución nin contadores). En `prune`, só `complete` pode ter contadores de eliminación positivos.

## Arquivo de observacións

```mermaid
erDiagram
    observation_stations ||--o{ observation_daily : "rexistra"
    observation_stations ||--o{ observation_hourly_windows : "rexistra"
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

IDs, parámetros e códigos de calidade veñen de MeteoGalicia. Cada revisión substitúe a medida do mesmo día UTC, estación e parámetro (un rexistro ausente non borra o xa arquivado). Os JSON orixinais gárdanse comprimidos 90 días; as medidas normalizadas, indefinidamente.

As xanelas horarias (`observation_hourly_windows`) gárdanse por estación e data cos instantes UTC, parámetros, unidades e calidades (unha lista baleira indica que a recuperación completouse sen medidas). Grávanse só tras obter as dúas metades; se coinciden dúas primeiras consultas, ambas usan a primeira xanela gardada.

Volver á [referencia](README.md).
