# Xestionar o ciclo editorial dunha ruta

Traballa desde a raíz do repositorio cunha base migrada e `DATABASE_URL`
exportada, como indica o [contorno local](local-environment.md). As ordes non
cargan `.env` nin precisan unha clave de MeteoSIX. Os argumentos, JSON, saídas
e códigos exactos están na [referencia da CLI](../reference/cli.md).

## Importar e preparar a revisión

Importa só un trazado cuxa procedencia poidas documentar:

```sh
go run ./cmd/admin route import --gpx "$GPX_FILE" --source "$ROUTE_SOURCE"
```

Copia `route_id` e `revision_number` da saída nas variables `ROUTE_ID` e
`ROUTE_REVISION`. A importación aínda non publica nada. Consulta a revisión,
edita cun ficheiro JSON parcial e comproba os bloqueos e duplicados:

```sh
go run ./cmd/admin route inspect --route-id "$ROUTE_ID" --revision "$ROUTE_REVISION"
go run ./cmd/admin route edit --route-id "$ROUTE_ID" --revision "$ROUTE_REVISION" --file "$EDITORIAL_FILE"
go run ./cmd/admin route readiness --route-id "$ROUTE_ID" --revision "$ROUTE_REVISION"
go run ./cmd/admin route duplicates --route-id "$ROUTE_ID" --revision "$ROUTE_REVISION"
```

O JSON debe achegar texto galego, duración, dereitos e acceso revisados,
atribución e tres a cinco índices GPX ordenados. Achega unha fonte editorial
para o desnivel se non pode calcularse do GPX. `points` substitúe a selección
enteira; os índices comezan en cero. Campos omitidos conservan o valor.
Un informe de readiness con bloqueos remata con código 0: revisa `ready` e
as liñas `blocker`, non só o código de saída.

Se aparecen candidatos, prepara a decisión co conxunto completo do informe:

```sh
go run ./cmd/admin route resolve-duplicate --route-id "$ROUTE_ID" --revision "$ROUTE_REVISION" --actor "$EDITOR_ACTOR" --decision "$DUPLICATE_DECISION_FILE"
```

Se a resolución crea unha revisión doutra ruta, usa a identidade e o número
que devolve para continuar. Se o conxunto cambiou, repite a lectura e revisa
a decisión. Non declares unha identidade distinta só para evitar un bloqueo.

## Validar, aprobar e publicar

```sh
go run ./cmd/admin route validate --route-id "$ROUTE_ID" --revision "$ROUTE_REVISION" --actor "$EDITOR_ACTOR"
go run ./cmd/admin route approve --route-id "$ROUTE_ID" --revision "$ROUTE_REVISION" --actor "$REVIEW_ACTOR"
go run ./cmd/admin route publish --route-id "$ROUTE_ID" --revision "$ROUTE_REVISION" --actor "$EDITOR_ACTOR"
```

Para unha liña na banda xeográfica de revisión, a validación require ademais
`--finding "$BOUNDARY_FINDING_FILE"`, cun achado humano completo e ligado ao
informe desa revisión. Unha saída clara de Galicia non admite esa excepción.
Unha aprobación non publica; comproba `state: published` tras a última orde.

Se unha decisión editorial devolve un resultado incerto, inspecciona antes de
repetila: outra invocación leva un instante novo. Se `publish` falla, a ruta
conserva o estado público anterior; consulta o estado e repite a publicación
da mesma revisión cando se resolva a causa. A preparación xa rexistrada pode
continuar de maneira idempotente. Se a publicación confirma o cambio pero
indica retirada pendente, usa a reconciliación.

## Corrixir, substituír ou restaurar

Editar unha revisión conxelada ou pública deriva un borrador novo. Copia o
novo número da saída antes de validar, aprobar e publicar. A antiga revisión
pública permanece ata o cambio explícito. Para unha revisión rexeitada:

```sh
go run ./cmd/admin route correct --route-id "$ROUTE_ID" --revision "$ROUTE_REVISION"
```

Continúa co novo borrador. Restaurar unha ruta retirada segue tamén ese ciclo;
non reutilices a aprobación antiga para publicala de novo.

## Retirar e resolver efectos pendentes

```sh
go run ./cmd/admin route withdraw --route-id "$ROUTE_ID" --revision "$ROUTE_REVISION" --actor "$EDITOR_ACTOR" --reason "$WITHDRAWAL_REASON"
go run ./cmd/admin route reconcile --limit 10
```

`withdraw` esixe a revisión pública actual. Código 0 con
`target_retirement: pending` significa que a retirada xa se confirmou, pero
quedan referencias por retirar. `reconcile` comparte o límite entre caducidades,
peches privados e reintentos; consulta cada resultado e o resumo. Unha pasada
limitada non asegura que non quede traballo. Código 1 ou contadores `pending` ou `failed` non nulos requiren
corrixir a causa e executar outra pasada. Non elimines historial mediante SQL.

## Levantar un bloqueo de republicación

Se a retirada manual dunha ruta con identidade de orixe creou un bloqueo,
usa o número da revisión que motivou esa retirada:

```sh
go run ./cmd/admin route lift-sync-block --route-id "$ROUTE_ID" --revision "$WITHDRAWN_REVISION" --actor "$EDITOR_ACTOR" --reason "$LIFT_REASON"
```

A ruta segue retirada. O levantamento conserva o historial e esixe unha
revisión sincronizada admitida despois do levantamento para volver publicar.
Se precisas confirmar o resultado, repite a orde coa mesma ruta e revisión.

## Conflitos na admisión sincronizada

Se a admisión sincronizada detecta que o percorrido completo coincide co
doutra ruta, omite a entrada e devolve o identificador da ruta en conflito,
as revisións coincidentes e o tipo de coincidencia (exacta ou probable).
Unha coincidencia coa revisión pública vixente ten prioridade, tamén se é
unha ficha manual. A omisión conserva as fichas e os datos de orixe de cada
ruta. Unha revisión sincronizada pechada que nunca se publicou non conta como
duplicado para outra admisión sincronizada, pero a busca editorial segue
mostrándoa. Unha ruta retirada manualmente, ou cun bloqueo de sincronización
activo, segue contando. Unha ruta retirada só pola súa fonte non conta para
outra admisión sincronizada, así que unha identidade nova sobre o mesmo
percorrido, como unha relación OSM recreada, pode publicarse como ficha nova.
A ruta retirada conserva a súa identidade, as súas revisións e o seu
historial. Unha revisión que a mesma fonte admita despois da retirada volve
contar. A busca editorial segue mostrando todas estas rutas.

O catálogo serializa as admisións que escriben, mesmo cando proceden de
fontes distintas. Cada admisión comproba os duplicados despois de que a
anterior confirme ou reverta os seus cambios. Se se cancela a espera,
pódese reintentar a admisión sen que a tentativa cancelada garde cambios.

## Resultados dunha captura sincronizada

O coordinador procesa primeiro a Xunta e despois OpenStreetMap, por
identidade dentro de cada ámbito. Unha captura pode dar de alta, actualizar,
retirar rutas ou descartar revisións que nunca foron públicas. Tamén distingue as entradas omitidas con motivo dos fallos
que requiren un novo intento. Se falla a retirada das referencias de predición
despois de confirmar unha publicación, retirada ou descarte, o informe recolle
tanto a decisión confirmada como o erro pendente.

A retirada por ausencia require un inventario completo e verificado do
ámbito, unha proba individual de ausencia e a mesma revisión pública que se
observou ao obter a proba. Unha entrada identificada conta como presente
aínda que resulte omitida ou falle a súa lectura. Unha identidade repetida ou
allea ao ámbito impide dar por completo o inventario. A perda acreditada de
homologación ou dereitos tamén permite retirar a revisión observada. Tras
confirmar a retirada, péchase a revisión substituta pendente que xa non pode
publicarse.

Se a ruta nunca foi pública, a mesma proba nomea a súa revisión pendente en
lugar da pública. O descarte pecha esa revisión e retira as súas referencias
de predición, sen decisión de retirada nin bloqueo. Se a revisión xa non é a
pendente observada, ou a ruta ten revisión pública, o informe dá un conflito
sen cambios. Repetir a proba confirma o descarte e reintenta a retirada
pendente. Se o rexistro reaparece, valídase como unha revisión nova da mesma
ruta.

Para verificar este percorrido, usa unha base local de probas migrada con
PostgreSQL/PostGIS e indica a súa conexión en `DATABASE_URL`:

```sh
make test-integration RUN=TestRouteSourcingCapture
```

As probas usan capturas sintéticas e o rexistro real de obxectivos de
predición. Comproban a ausencia verificada, a restauración co mesmo
identificador, o bloqueo manual, a prioridade entre fontes, o reintento
dunha substitución cando falla un obxectivo e o descarte dunha revisión que
nunca foi pública. Non consultan as fontes reais.

## Sincronizar rutas das fontes abertas

A orde sincroniza os nove conxuntos de etapas dos Camiños da Xunta e as
relacións de sendeirismo de OpenStreetMap con referencia `PR-G`, `GR` ou
`SL-G` do inventario de Galicia en Overpass. Precisa acceso ao portal de
datos abertos da Xunta, á API de Overpass, á API de OSM e ao WCS do IGN:

```sh
go run ./cmd/admin route sync-routes
```

Sen `--source` procesa primeiro a Xunta e despois OSM; un fallo nunha fonte
ou conxunto non impide procesar o seguinte. Para unha soa fonte usa
`--source xunta` (con `--dataset NNNN` opcional para un só conxunto) ou
`--source osm`. Para ampliar o catálogo por lotes e medir a carga sobre
MeteoSIX, limita as rutas novas da execución:

```sh
go run ./cmd/admin route sync-routes --source xunta --max-new 3
```

As rutas xa publicadas actualízanse igual; as novas que superan o límite
figuran como `deferred_max_new` e entran nunha execución posterior. Mentres
uses `--max-new` non se retira ningunha ruta por ausencia: para iso fai
falla unha execución completa sen límite.

Cada ruta nova engade entre catro e cinco obxectivos de predición, e cada
obxectivo suma unha petición a MeteoSIX en cada `worker forecast sync`. Nas
medicións de decembro de 2026, cada obxectivo levou uns 2 s: un catálogo de
87 rutas sincronizadas (364 obxectivos) completou a pasada en 12 min. Antes
de levantar o límite, multiplica as rutas novas por cinco para estimar as
peticións e a duración que se engaden a cada pasada.

Se MeteoSIX publica unha execución nova mentres dura a pasada, os obxectivos
consultados despois fallan con `run_identity`, o resultado é `partial` e a
pasada non se promove; a seguinte colle a execución nova. Canto máis longa
é a pasada, máis probable é esa coincidencia, e cada repetición volve
consultar todos os obxectivos. Ao medir un lote, lanza `worker forecast
sync` pouco despois da publicación dunha execución e consulta
[como executar a sincronización](run-sync.md) para ler o resultado.

A instancia pública de Overpass pode estar saturada: entón a orde reintenta
e, se segue sen resposta, OSM remata con `scope_error:
osm_inventory_unavailable` sen tocar o catálogo. Agarda uns minutos e
repítea.

O informe mostra, por fonte e conxunto, o resultado de cada identidade, as
unións de tramos ou podas de ramais e os totais. Só se publican as etapas da
Xunta cunha lonxitude entre o 85 % e o 115 % da súa lonxitude oficial
fixada. Unha etapa retírase cando o
inventario verificado da ficha e do KMZ a omite, o que hoxe só permiten os
conxuntos 0049, 0256 e 0390. Unha relación de OSM retírase cando perde a
referencia admitida ou cando falta dun inventario completo e a API de OSM
confirma que se eliminou ou que xa non está admitida. Se o inventario non é
completo, o informe indica o motivo na liña `incomplete` e non retira nada
por ausencia. Se a orde remata con código 1,
revisa as liñas `problem` e `scope_error` e repítea: o reintento non duplica
rutas e, sen cambios nas fontes, informa `unchanged`. Non se executan dúas
sincronizacións da mesma fonte e conxunto á vez. Os detalles están na
[referencia da CLI](../reference/cli.md#sincronización-de-rutas).

## Comprobar a visibilidade

Coa API local en execución e `API_BASE_URL` definido, por exemplo
`http://127.0.0.1:8080`:

```sh
curl -i "$API_BASE_URL/api/v1/routes/$ROUTE_ID"
curl -i "$API_BASE_URL/api/v1/routes?limit=20"
```

O detalle debe devolver 200 só para a revisión pública elixible; tras retirar
ou caducar, 404. Un resumo non inclúe a pista completa. Para percorrer o
listado, usa `nextCursor` sen modificalo e repite o mesmo `limit` e `bbox`,
como explica a [referencia HTTP](../reference/http-api.md#listaxe-de-rutas).
