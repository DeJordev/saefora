# Esquema da base de datos

Referencia das táboas que deixan as migracións de `db/migrations/`, agrupadas
por área. As migracións son a fonte de verdade das columnas, os tipos e as
restricións; estes diagramas mostran as claves, as columnas que relacionan
táboas e as que axudan a identificar cada fila.

`make check` comproba que os diagramas nomean exactamente as táboas que crean
as migracións. Unha migración que engade, renomea ou elimina unha táboa debe
actualizar este documento.

## Como ler os diagramas

- `PK` é a clave primaria, `FK` unha clave allea e `UK` unha columna que forma
  parte dunha restrición `UNIQUE`.
- Unha liña continua é unha clave allea declarada. Unha liña descontinua é
  unha relación lóxica sen clave allea: as filas comparten modelo, malla e
  instante de referencia da execución (`model`, `grid`, `model_run`).
- Todos os instantes son `TIMESTAMPTZ`. Os valores enumerados gárdanse como
  `TEXT` limitado por restricións `CHECK`.
- Unha mesma táboa pode aparecer en varios diagramas para mostrar a relación
  entre áreas.

## Obxectivos de predición

`forecast_target_revisions` garda cada coordenada solicitada unha única vez.
`forecast_target_references` asocia unha referencia de orixe a unha revisión
durante un período de vixencia; a referencia activa é a que ten
`valid_until` baleiro, e só pode haber unha por referencia de orixe.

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

O arquivo é lonxitudinal: unha fila por revisión de obxectivo, execución,
variable, punto efectivo e instante válido. As ausencias gárdanse como filas
propias coa súa causa, nunca como valores baleiros. A información solar non
pertence a ningunha execución e indéxase por data civil. As respostas orixinais
monitorizadas consérvanse comprimidas e sepáranse do arquivo normalizado.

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

`forecast_runs` identifica cada execución do modelo unha soa vez.
`forecast_observed_runs` e `forecast_promoted_runs` gardan, para cada modelo e
malla, a execución observada e a promovida. Unha pasada de sincronización
(`forecast_sync_passes`) rexistra que obxectivos activos se intentaron para
unha execución. `forecast_sync_jobs` e `forecast_prune_jobs` son os resumos
operativos de cada invocación de `sync` e `prune`, e `forecast_archive_gaps`
rexistra os ocos entre dúas execucións arquivadas.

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

`forecast_sync_jobs` garda ademais contadores de obxectivos correctos e
fallidos, valores, ausencias, rexeitamentos, correccións e ocos.

## Caché de consultas puntuais

Unha xeración (`forecast_point_generations`) é o resultado dunha execución
para unha cela da malla normalizada de 500 m, identificada polos seus índices.
Non garda a coordenada consultada. Ao eliminar a execución ou a xeración,
elimínanse en cascada todas as súas filas.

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

`routes` garda a identidade inmutable de cada ruta mediante un identificador
UUID e mantén a referencia á revisión pública vixente
(`current_public_revision_id`), que por defecto é nula tras a importación
dun borrador privado. Unha ruta retirada (`withdrawn_at`) deixa de estar
dispoñible publicamente, pero conserva o seu identificador, a súa última
revisión pública no punteiro e o historial de decisións; só a publicación
dunha revisión nova aprobada retira esa marca. `route_revisions` conserva as revisións editoriais
sucesivas da ruta co seu GPX orixinal en formato binario privado, a descrición
da fonte, o trazado derivado en WGS 84 (`LineString`), a distancia, o ascenso
calculado, os campos editoriais e de dereitos e a duración prevista.
`route_revision_points` conserva os puntos de avaliación elixidos da traza
(de 0 a 5) en orde contigua xunto á súa altitude e procedencia. A elevación
orixinal do GPX pode ser negativa; a substitución editorial esixe unha altitude
non negativa e unha fonte documentada. Unha
restrición de integridade asegura que calquera revisión pública referenciada
pertenza á mesma ruta.

`route_duplicate_resolutions` garda as decisións explícitas de resolución de
trazas duplicadas tomadas por un editor sobre unha revisión privada. Rexistra o
actor, o momento da decisión, os identificadores de candidatos e a rama
elixida: ou ben unha nova revisión vinculada a unha ruta existente
(`existing_route`), ou ben un motivo xustificado non baleiro para manter unha
identidade independente (`distinct_identity`). En `route_revisions`,
`resolved_into_revision_id` marca un borrador orixe como consumido e non
elixible para aprobación independente, mentres `derived_from_revision_id` e
`duplicate_resolution_id` proporcionan trazabilidade á nova revisión.

`route_revisions.editorial_state` garda o estado editorial privado de cada
revisión (`draft`, `validated`, `approved` ou `rejected`). A validación
conxela o contido; a aprobación nunca cambia a revisión pública. Editar unha
revisión validada ou aprobada, ou corrixir unha rexeitada, crea un novo
borrador vinculado mediante `derived_from_revision_id`.
`route_revision_decisions` conserva cada decisión editorial exitosa co actor,
o momento, a transición, un resumo criptográfico do contido decidido e, na
validación e na aprobación, o resultado xeográfico. Cada revisión admite unha
decisión de cada tipo e, como máximo, unha aprobación ou un rexeitamento; o
rexeitamento esixe motivos. `route_boundary_findings` garda a constatación
manual afirmativa da banda fronteiriza aceptada por unha validación; é
evidencia privada. Reverter esta migración elimina o estado e o historial de
decisións.

`route_target_stagings` garda a preparación privada dos obxectivos de
predición dunha revisión manual aprobada ou sincronizada validada. A fila é a
intención durable que se
escribe antes da primeira chamada ao rexistro de `forecast-core`; pasa a
`ready` só cando todas as súas referencias teñen un identificador de revisión
de obxectivo confirmado. `ready` nunca significa pública: só
`routes.current_public_revision_id` decide a publicación. A cancelación (co
actor e o motivo) ou o vencemento do permiso pechan a revisión para publicación
unha soa vez e deixan pendente a retirada das súas referencias, cos intentos e
o último intento rexistrados. A cancelación é editorial ou, nunha revisión
sincronizada aínda privada, a que rexistra a propia fonte (`sync:osm` ou
`sync:xunta`). A fonte pecha a revisión pendente ao admitir a seguinte ou ao
volver ao contido da revisión pública. Tamén a pecha ao descartar con proba
unha revisión que nunca se publicou ou cando a retirada da revisión pública
impide publicar a súa substituta pendente. Cando unha revisión
publicada deixa de ser a pública, a súa preparación segue en `ready` cos
obxectivos confirmados e pasa a ter a retirada das súas referencias
pendente; unha preparación aberta nunca ten estado de retirada.
`route_target_references` garda unha referencia por punto de avaliación: a
clave inmutable rexistrada baixo `route-catalog`, que nunca se reutiliza para
outra revisión ou punto, a coordenada conxelada do vértice da traza, o
identificador confirmado e o resultado da súa retirada. Ese identificador non
é unha clave foránea: `route-catalog` só chega ás táboas de `forecast-core` a
través da interface do rexistro. Reverter esta migración elimina o estado de
preparación e de retirada, pero non as referencias xa rexistradas en
`forecast-core`.

`route_publication_decisions` garda a publicación exitosa dunha revisión co
actor e o momento da decisión. Escríbese na mesma transacción que cambia
`routes.current_public_revision_id`, retira a marca de ruta retirada e deixa
pendente a retirada das referencias da revisión substituída, polo que todo
iso confírmase ou desfaise xunto. `replaced_revision_id` identifica a
revisión publicada anteriormente que esta substitúe ou, nunha restauración, a
última revisión pública da ruta retirada; é nula na primeira publicación. A
revisión debe estar aprobada ou, se é sincronizada, validada; ter a preparación
en `ready` e, se é manual, un permiso vixente no instante da decisión. O actor
dunha publicación sincronizada é a propia fonte (`sync:osm` ou `sync:xunta`);
os obxectivos publicados son as súas
referencias confirmadas. Cada revisión admite como máximo unha decisión de
publicación, que pertence á súa ruta e á súa preparación; os intentos
fallidos, non elixibles ou en conflito non se rexistran. Reverter esta
migración elimina o historial de publicación, pero non a revisión pública
vixente de cada ruta. Reverter a migración de substitución elimina a marca de
ruta retirada e a revisión substituída de cada decisión; as preparacións con
retirada pendente conservan ese estado.

`route_sync_blocks` garda o bloqueo de republicación asociado á retirada
manual dunha ruta con identidade de orixe. A migración enche a táboa coas
retiradas vixentes destas rutas. Cada ruta admite un único bloqueo activo.
O levantamento rexistra data, actor, motivo privado e número máximo de revisión
nunha soa operación. A migración só se pode desfacer coa táboa baleira.
`admin route withdraw` escribe o bloqueo na transacción da retirada e a
publicación compróbao. `admin route lift-sync-block` rexistra o levantamento.

`route_withdrawal_decisions` garda a retirada manual ou de fonte dunha revisión
publicada co actor, o motivo e o momento da decisión. Escríbese na mesma
transacción que fixa `routes.withdrawn_at` e deixa pendente a retirada das
referencias da revisión, polo que todo iso confírmase ou desfaise xunto. O
motivo é un dato privado de auditoría que non se mostra en saídas ordinarias
nin en erros. Cada revisión admite como máximo unha retirada, que pertence á
súa ruta e á súa decisión de publicación; restaurar a ruta esixe unha
revisión nova e deixa esta fila como historial. Reverter esta migración
elimina ese historial de retiradas, pero non a marca de ruta retirada.

Nunha retirada de fonte, o actor coincide coa identidade de orixe
(`sync:osm` ou `sync:xunta`) e `source_withdrawn_through_revision` garda a
última revisión admitida baixo o bloqueo da fila da ruta. O catálogo só
restaura a ruta cunha revisión posterior, incluso cando a fonte volve
publicar o mesmo contido. Unha retirada de fonte non crea un bloqueo do
operador. `admin route withdraw` require unha revisión visible ou unha
retirada manual xa rexistrada. Só se pode eliminar a columna se ningunha
decisión garda un límite de retirada de fonte.

`route_permission_expiries` garda o rexistro automático de que caducou o
permiso dunha revisión publicada: `effective_at` é o instante de caducidade
almacenado e `recorded_at` cando o achou unha reconciliación. A ruta deixa de
ser elixible en `effective_at` con ou sen esta fila. Non ten actor, non fixa
`routes.withdrawn_at` e non toca `route_withdrawal_decisions`, polo que unha
retirada editorial anterior ou posterior conserva a súa decisión. Escríbese
unha vez, na mesma transacción que deixa pendente a retirada das referencias
da revisión, e pertence á súa ruta e á súa decisión de publicación. Reverter a
migración elimina ese historial de caducidades, pero non deixa ningunha ruta
retirada nin cambia as retiradas pendentes das referencias.

`route_reconciliation_attempts` conserva o último intento de selección dunha
revisión, antes dos seus efectos de caducidade ou retirada. `attempted_at` é o
instante da pasada e `attempt_order` procede dunha secuencia crecente, polo que
instantes iguais non alteran a orde de reintento. Todas as categorías usan esa
orde: nunca intentadas primeiro, despois as menos recentemente intentadas.
A escritura confírmase separadamente dos efectos de negocio; non é unha decisión
editorial nin modifica permisos, auditoría ou referencias. A fila pertence á
revisión e elimínase con ela. Reverter a migración elimina só estes metadatos e
a súa secuencia: conserva caducidades e retiradas pendentes, pero perde a
garantía de orde equitativa ata reaplicala.

`route_revisions.origin` distingue a vía de cada revisión. Unha revisión
`manual` segue o fluxo editorial con GPX. Unha revisión `synced` procede dunha
fonte aberta admitida: non garda GPX nin os campos editoriais, de dereitos,
permiso ou revisión de acceso da vía manual, admite só a descrición galega
opcional da fonte e esixe unha duración de 1 a 720 minutos. O seu ascenso
derivado vai en `calculated_ascent_m` e as altitudes dos puntos en
`editorial_altitude_m`, co modelo de elevación como fonte; `gpx_index` indexa
os vértices do trazado. `route_source_identities` vincula para sempre unha
ruta á súa identidade de orixe (`osm` con `relation/{id}` ou `xunta` con
`{conxunto}/{etapa}`), polo que unha retirada conserva o identificador público.
`route_revision_sources` garda a procedencia inmutable de cada revisión
sincronizada: nome da fonte co seu idioma, URL, licenza, atribución, autor,
instante de extracción, data de actualización co seu tipo, data do portal da
Xunta, versión e resumo do contido, carácter da ruta, tipo de duración e
insumo de elevación identificado. O adaptador escribe a revisión e a súa
procedencia na mesma transacción, xunto cunha decisión `validate` automática da
fonte, e nunca a pasa a `approved`. Un trazado fóra de Galicia, incerto
respecto ao límite ou xa presente noutra ruta non garda ningunha fila. Reverter
a migración falla mentres exista
algunha revisión sincronizada, porque `raw_gpx` volve ser obrigatorio.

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

`route_osm_inventories` arquiva cada inventario completo de OpenStreetMap que
le a sincronización: a marca temporal da base de Overpass, cantas relacións
tiñan unha referencia admitida e cando se leu. Non se relaciona con ningunha
ruta. A última fila limita a caída do inventario seguinte: se admite máis dun
20 % menos de relacións, non serve para retirar ningunha ruta por ausencia.
As filas só se engaden. Reverter a migración elimina o arquivo, e o seguinte
inventario completo volve ser a primeira referencia.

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

As restricións `CHECK` das migracións admiten estes códigos. Unha fila de
traballo aberta aínda non ten `outcome` nin `failure_category`; a categoría
tamén queda baleira cando o resultado non é un fallo.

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

`failed` esixe categoría; `canceled` esixe `canceled`; `complete`, `partial`
e `no_targets` non levan categoría. `no_targets` non leva execución nin
contadores. En `prune`, só `complete` pode ter contadores de eliminación
positivos. As migracións seguen sendo a fonte exacta destas regras.

Volver á [referencia](README.md).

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

O identificador e os códigos de parámetro e calidade proceden de
MeteoGalicia. Cada revisión substitúe a medida do mesmo día UTC, estación e
parámetro. Un rexistro ausente da resposta non elimina medidas arquivadas.

Os corpos JSON orixinais comprímense e gárdanse coa URL de consulta durante
90 días. As medidas normalizadas consérvanse indefinidamente.

A migración 27 engade unha xanela horaria normalizada por estación e data. A
lista conserva os instantes UTC, parámetros, unidades e códigos de calidade.
Unha lista baleira identifica unha recuperación completada sen medidas. As
dúas metades deben recuperarse antes de gravar a xanela. Se coinciden dúas
primeiras consultas, ambas usan a primeira xanela gravada. A reversión da
migración elimina as xanelas horarias. O diario e os orixinais conservan as
súas táboas.
