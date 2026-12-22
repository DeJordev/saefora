# Xestionar o ciclo editorial dunha ruta

[English](../en/how-to/manage-routes.md)

Traballa desde a raíz cunha base migrada e `DATABASE_URL` exportada ([contorno local](local-environment.md)). As ordes non cargan `.env` nin precisan `METEOSIX_API_KEY`. Argumentos, JSON e códigos exactos: [referencia da CLI](../reference/cli.md).

## Importar e preparar a revisión

Importa só trazados con procedencia documentada:

```sh
go run ./cmd/admin route import --gpx "$GPX_FILE" --source "$ROUTE_SOURCE"
```

Garda `route_id` e `revision_number` en `ROUTE_ID` e `ROUTE_REVISION` (importar aínda non publica nada). Inspecciona, edita cun JSON parcial e comproba bloqueos e duplicados:

```sh
go run ./cmd/admin route inspect --route-id "$ROUTE_ID" --revision "$ROUTE_REVISION"
go run ./cmd/admin route edit --route-id "$ROUTE_ID" --revision "$ROUTE_REVISION" --file "$EDITORIAL_FILE"
go run ./cmd/admin route readiness --route-id "$ROUTE_ID" --revision "$ROUTE_REVISION"
go run ./cmd/admin route duplicates --route-id "$ROUTE_ID" --revision "$ROUTE_REVISION"
```

O JSON achega texto galego, duración, dereitos e acceso revisados, atribución e 3–5 índices GPX ordenados (comezando en 0; `points` substitúe toda a lista; campos omitidos consérvanse). `readiness` devolve `0` aínda que haxa bloqueos: revisa `ready` e as liñas `blocker`.

Se hai duplicados candidatos, resólveos co conxunto completo do informe:

```sh
go run ./cmd/admin route resolve-duplicate --route-id "$ROUTE_ID" --revision "$ROUTE_REVISION" --actor "$EDITOR_ACTOR" --decision "$DUPLICATE_DECISION_FILE"
```

Se a resolución crea unha revisión noutra ruta, segue con ese novo ID e número.

## Validar, aprobar e publicar

```sh
go run ./cmd/admin route validate --route-id "$ROUTE_ID" --revision "$ROUTE_REVISION" --actor "$EDITOR_ACTOR"
go run ./cmd/admin route approve --route-id "$ROUTE_ID" --revision "$ROUTE_REVISION" --actor "$REVIEW_ACTOR"
go run ./cmd/admin route publish --route-id "$ROUTE_ID" --revision "$ROUTE_REVISION" --actor "$EDITOR_ACTOR"
```

Na banda xeográfica de revisión, `validate` require ademais `--finding "$BOUNDARY_FINDING_FILE"` ligado ao informe desa revisión (unha saída clara de Galicia non admite excepción). Comproba `state: published` ao final. Se unha decisión deixa un resultado incerto, inspecciona antes de repetir. Se `publish` falla antes do cambio, a ruta conserva o estado anterior; se confirma con retirada pendente, lanza `reconcile`.

## Corrixir, substituír ou restaurar

Editar unha revisión conxelada ou pública abre un borrador novo (continúa co número devolto). Para unha revisión rexeitada:

```sh
go run ./cmd/admin route correct --route-id "$ROUTE_ID" --revision "$ROUTE_REVISION"
```

Restaurar unha ruta retirada segue o mesmo ciclo: non reutilices unha aprobación antiga.

## Retirar e reconciliar pendentes

```sh
go run ./cmd/admin route withdraw --route-id "$ROUTE_ID" --revision "$ROUTE_REVISION" --actor "$EDITOR_ACTOR" --reason "$WITHDRAWAL_REASON"
go run ./cmd/admin route reconcile --limit 10
```

`withdraw` require a revisión pública actual. `target_retirement: pending` con código `0` indica que a retirada xa quedou confirmada pero quedan referencias por retirar. Repite `reconcile` se remata con código `1`, `pending > 0` ou `failed > 0`. Non borres historial mediante SQL.

## Levantar un bloqueo de republicación

Se a retirada manual dunha ruta sincronizada creou un bloqueo:

```sh
go run ./cmd/admin route lift-sync-block --route-id "$ROUTE_ID" --revision "$WITHDRAWN_REVISION" --actor "$EDITOR_ACTOR" --reason "$LIFT_REASON"
```

A ruta segue retirada ata que se admita unha revisión sincronizada nova despois do levantamento.

## Conflitos e resultados na admisión sincronizada

Se unha entrada sincronizada coincide co trazado doutra ruta, omítese indicando o ID en conflito, as revisións e se é exacta ou probable (a revisión pública ten prioridade, tamén se é manual). As revisións sincronizadas pechadas que nunca se publicaron e as rutas retiradas só pola súa fonte non bloquean novas identidades (como unha relación OSM recreada), aínda que si seguen visibles na busca editorial. As retiradas manuais ou con bloqueo activo si bloquean. As admisións serialízanse para evitar carreiras.

O coordinador procesa primeiro Xunta e despois OSM. A retirada por ausencia require inventario completo verificado, proba individual e que a revisión pública siga sendo a observada. Se a ruta nunca foi pública, a mesma proba descártaa sen crear bloqueo. Para probar este fluxo localmente con capturas sintéticas:

```sh
make test-integration RUN=TestRouteSourcingCapture
```

## Sincronizar rutas das fontes abertas

Sincroniza os 9 conxuntos dos Camiños da Xunta e as relacións `PR-G`, `GR` e `SL-G` de Galicia en OpenStreetMap (precisa rede á Xunta, Overpass, OSM API e WCS do IGN):

```sh
go run ./cmd/admin route sync-routes
```

Usa `--source xunta` (opcionalmente `--dataset NNNN`), `--source osm` ou `--max-new N` para crecer por lotes sen activar retiradas por ausencia:

```sh
go run ./cmd/admin route sync-routes --source xunta --max-new 3
```

As rutas xa publicadas actualízanse igual; as novas por riba do límite saen como `deferred_max_new`. Cada ruta nova engade 4–5 obxectivos de predición (nas medicións de decembro de 2026, ~2 s por obxectivo: 87 rutas / 364 obxectivos tardaron 12 min en `worker forecast sync`). Lanza a sincronización meteorolóxica pouco despois de publicarse unha execución nova para evitar choques `run_identity` (consulta [executar a sincronización](run-sync.md)). Se Overpass devolve `osm_inventory_unavailable`, espera uns minutos e repite.

Só se publican etapas da Xunta cunha lonxitude entre o 85 % e o 115 % da oficial fixada; hoxe só `0049`, `0256` e `0390` permiten retirar por ausencia cando ficha e KMZ coinciden. Se remata con código `1`, revisa `problem`/`scope_error` e repite (é idempotente). Consulta a [referencia da CLI](../reference/cli.md#sincronización-de-rutas).

## Comprobar a visibilidade

```sh
curl -i "$API_BASE_URL/api/v1/routes/$ROUTE_ID"
curl -i "$API_BASE_URL/api/v1/routes?limit=20"
```

O detalle devolve `200` só mentres a revisión é elixible (`404` tras retirar ou caducar). Para paxinar usa `nextCursor` repetindo `limit` e `bbox` ([referencia HTTP](../reference/http-api.md#listaxe-de-rutas)).
