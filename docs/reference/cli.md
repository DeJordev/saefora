# Referencia da liña de comandos

Executa as ordes desde a raíz do repositorio con `go run ./cmd/admin` ou
`go run ./cmd/worker`. Cada nivel acepta `--help` sen conectar á base de
datos. Os argumentos seguintes son os que anuncian esas axudas.

| Orde despois de `go run ./cmd/` | Argumentos | Necesita |
|---|---|---|
| `admin forecast target register` | `--source-capability <s> --source-reference <s> --latitude <f> --longitude <f>` | `DATABASE_URL` |
| `admin forecast target list` | `[--state active\|all]`; por defecto `active` | `DATABASE_URL` |
| `admin forecast target deactivate` | `--source-capability <s> --source-reference <s>` | `DATABASE_URL` |
| `admin forecast target reactivate` | `--source-capability <s> --source-reference <s>` | `DATABASE_URL` |
| `admin forecast point` | `--latitude <f> --longitude <f>` | `DATABASE_URL`, `METEOSIX_API_KEY` |
| `admin forecast status` | Sen argumentos | `DATABASE_URL` |
| `admin hiking evaluate` | `--duration <1-12> --target-revision <id>[@<altitude>]` repetido de 1 a 5 veces | `DATABASE_URL` |
| `admin hiking evaluate` | `--duration <1-12> --latitude <f> --longitude <f> [--altitude <m>]` | `DATABASE_URL`, `METEOSIX_API_KEY` |
| `admin route import` | `--gpx <file> --source <description>` | `DATABASE_URL` |
| `admin route inspect` | `--route-id <UUID> --revision <number>` | `DATABASE_URL` |
| `admin route edit` | `--route-id <UUID> --revision <number> --file <path.json>` | `DATABASE_URL` |
| `admin route readiness` | `--route-id <UUID> --revision <number>` | `DATABASE_URL` |
| `admin route duplicates` | `--route-id <UUID> --revision <number>` | `DATABASE_URL` |
| `admin route resolve-duplicate` | `--route-id <UUID> --revision <number> --actor <name> --decision <path.json>` | `DATABASE_URL` |
| `admin route validate` | `--route-id <UUID> --revision <number> --actor <name> [--finding <path.json>]` | `DATABASE_URL` |
| `admin route approve` | `--route-id <UUID> --revision <number> --actor <name>` | `DATABASE_URL` |
| `admin route reject` | `--route-id <UUID> --revision <number> --actor <name>` e `--reason <text>` repetido unha ou máis veces | `DATABASE_URL` |
| `admin route correct` | `--route-id <UUID> --revision <number>` | `DATABASE_URL` |
| `admin route publish` | `--route-id <UUID> --revision <number> --actor <name>` | `DATABASE_URL` |
| `admin route withdraw` | `--route-id <UUID> --revision <number> --actor <name> --reason <text>` | `DATABASE_URL` |
| `admin route lift-sync-block` | `--route-id <UUID> --revision <number> --actor <name> --reason <text>` | `DATABASE_URL` |
| `admin route reconcile` | `[--limit <number>]` | `DATABASE_URL` |
| `admin route sync-routes` | `[--source osm\|xunta] [--dataset <NNNN>] [--max-new <N>]` | `DATABASE_URL`, acceso ao portal da Xunta, á API de Overpass, á API de OSM e ao WCS do IGN |
| `worker forecast sync` | Sen argumentos | `DATABASE_URL`, `METEOSIX_API_KEY` |
| `worker forecast prune` | Sen argumentos | `DATABASE_URL` |

`--latitude` e `--longitude` usan WGS 84 en graos decimais, nos intervalos
`[-90, 90]` e `[-180, 180]`. `--source-capability` identifica a procedencia e
`--source-reference` o identificador propio desa procedencia. Un `register`
repetido para a mesma referencia e coordenada é idempotente; unha coordenada
distinta abre unha revisión. `deactivate` e `reactivate` tamén son
idempotentes. `list --state all` inclúe asociacións inactivas.

## Estado e saída

`admin forecast target` escribe referencias en stdout, unha por liña;
`list` sen resultados escribe `no forecast targets found`. `status` escribe
liñas `run:`, `last_completed:`, `last_successful:`, `archive_gaps:` e o
último `prune`; se procede, tamén `unfinished:` e `last_successful_prune:`.
Os punteiros de execución distinguén `observed` e `promoted`; `-` indica que
non hai punteiro. Os traballos mostran resultado, categoría de fallo segura,
instantes UTC e contadores, incluídos reintentos e ocos.

`point` escribe `outcome`, modelo/malla, execución, horizonte e centro da cela;
despois, liñas `effective_point`, `value`, `absence`, `solar` e
`solar_absence` segundo os datos dispoñibles. Os seus resultados posibles son
`cache_hit`, `cache_filled`, `uncached_no_run`, `uncached_stale_run` e
`uncached_solar_failed`.

`admin hiking evaluate` valora as xanelas candidatas de un a cinco puntos de
revisións monitorizadas, na orde indicada. Unha revisión pode repetirse con
altitudes distintas; cada aparición é un punto propio. `--duration` son horas enteiras; a altitude
opcional é un número finito de metros entre -500 e 9000, e se se omite queda
descoñecida. Só consulta a execución WRF de 1 km promovida e non necesita a
clave de MeteoSIX. A saída diagnóstica mostra política, modelo, malla,
execución, antigüidade, puntos solicitados e efectivos, e por xanela os
indicadores, a condición limitante, as ausencias e os avisos. Os instantes
están en UTC; os valores indican unidades. Un horizonte baleiro mostra
`no_horizon` ou `horizon_shorter_than_duration`. A saída está pensada para
lectura humana, non como contrato de intercambio para scripts.

Coa forma por coordenadas, a consulta é puntual e a entrada non queda
gardada pola valoración. A liña do punto mostra `cell_center`, o centro da
cela normalizada, sen `requested` nin a coordenada introducida. Calquera
resposta con valores numéricos valórase, mesmo se a consulta non procede da
memoria caché. Sen valores devolve `no_usable_run` e código 1; con valores
pero sen xanelas posibles, mostra a razón do horizonte baleiro e código 0.
As dúas formas son excluíntes. A forma por coordenadas precisa tamén a clave
de MeteoSIX; non se mostra nin se rexistra na saída.

Nesta orde, `unknown_target_revision` devolve código 2 e
`no_promoted_run` devolve 1. Os fallos operativos devolven 1 cunha mensaxe
segura. Ningún erro mostra a URL da base de datos nin a coordenada de entrada.

`admin route import` importa un borrador privado a partir dun ficheiro GPX local
(máximo 10 MiB) e dunha descrición de procedencia ou fonte non baleira. A saída
exitosa escribe en stdout o UUID da ruta (`route_id`), o identificador interno
de revisión (`revision_id`) e o número de revisión (`1`). Non imprime contido
GPX, coordenadas nin enlaces públicos.

`admin route inspect` le unha revisión exacta dun borrador privado polo seu
UUID de ruta e número de revisión (un enteiro positivo no rango `INTEGER`).
A saída exitosa escribe un resumo lexible en stdout co UUID da ruta, o id
interno de revisión, o número de revisión, o estado de borrador (`status: draft`),
a descrición da fonte cos caracteres de control escapados nunha soa liña, a
distancia calculada en metros, o ascenso calculado (ou `absent` se non procede),
o número de puntos do trazado e a marca temporal UTC de creación. A saída omite
o ficheiro GPX orixinal, as coordenadas, as evidencias privadas de permisos e
calquera enlace público.

En `import` e `inspect`, un ficheiro GPX que supere 10 MiB, un erro de lectura de
ficheiro, un GPX non válido, argumentos erróneos ou a ausencia do borrador
devolven código 2 con mensaxes seguras sen filtrar rutas locais nin contido GPX. A
ausencia ou configuración errónea de `DATABASE_URL` devolve código 2; os fallos
de conexión ou persistencia devolven código 1 sen imprimir detalles SQL nin causas
internas de PostgreSQL.

`sync`, `prune` e `point` escriben un resumo operativo JSON en stderr; as
axudas e resultados solicitados van a stdout e os erros a stderr. Ningún
resumo debe conter a clave nin a URL autenticada. Código de saída: `0` para
éxito ou axuda, `2` para argumentos ou configuración non válidos e `1` para
un fallo operativo. Con `go run`, Go pode ademais imprimir `exit status N` en
stderr; para automatizar, compila o binario e usa o seu código directamente.

Consulta a [configuración](environment.md) e os
[resultados persistidos](schema.md#valores-controlados).

A comprobación en vivo de MeteoSIX é manual e separada do gate:
`go test -count=1 -tags=live ./tests/provider/...`. Sen
`METEOSIX_API_KEY` omítese antes de chamar á rede. A súa saída non inclúe
a clave nin a URL autenticada.

## Revisión editorial de rutas

As ordes editoriais de `admin route` actúan sobre unha revisión exacta,
identificada por `--route-id` e `--revision`. Ningunha publica a ruta: unha
revisión aprobada segue privada e `current_public_revision_id` non cambia.
Non fan falta SQL directo nin a clave de MeteoSIX.

`resolve-duplicate`, `validate`, `approve` e `reject` rexistran unha decisión
auditada co `--actor` indicado, que non pode estar baleiro nin ser só
espazos, e coa hora actual en UTC, capturada unha soa vez por invocación.
A orde non reintenta. Se o resultado é incerto, por exemplo tras perder a
conexión, comproba a revisión con `inspect` ou `readiness` antes de lanzar
outra orde: cada invocación é unha petición nova coa súa propia hora.
`reject` conserva a orde dos `--reason`, que non poden estar baleiros.

### Ficheiros JSON

`--file`, `--decision` e `--finding` len un ficheiro local regular de ata
1 MiB cun único obxecto JSON; non admiten stdin nin JSON en liña. Un ficheiro
ausente, ilexible, demasiado grande, mal formado ou con datos despois do
obxecto devolve código 2. Unha clave descoñecida ou un tipo incorrecto
devolve código 2 cunha mensaxe que só nomea a clave. Os erros nunca mostran
a ruta do ficheiro nin o seu contido. As datas usan RFC 3339 cun desprazamento
explícito, por exemplo `2026-09-27T09:00:00+02:00`, e gárdanse en UTC.

O ficheiro de `edit` é unha actualización parcial. Unha clave omitida
conserva o valor gardado e `null` borra un campo opcional. Un obxecto
baleiro non é válido.

| Claves | Valor |
|---|---|
| `source` | Texto non baleiro; non admite `null`. |
| `name_gl`, `short_description_gl`, `name_es`, `short_description_es`, `author`, `rights_description`, `public_attribution`, `permission_evidence_reference`, `editorial_ascent_source` | Texto ou `null`. |
| `rights_basis` | `license`, `express_permission` ou `null`. |
| `rights_review_status`, `access_review_status` | `pending`, `permitted`, `denied` ou `null`. |
| `rights_reviewed_at`, `access_reviewed_at`, `permission_expires_at` | Data RFC 3339 ou `null`. |
| `intended_duration_minutes` | Enteiro positivo ou `null`. |
| `editorial_ascent_meters` | Número finito non negativo ou `null`, sempre coa súa fonte. |
| `spanish_reviewed` | Booleano; non admite `null`. |
| `points` | Lista ordenada de `{"gpx_index": n, "editorial_altitude": {"altitude_meters": m, "source": "..."}}`; `editorial_altitude` é opcional. |

`points` substitúe toda a selección, `gpx_index` empeza en cero e `[]` borra
a selección. `spanish_reviewed` marca só o texto en castelán xa gardado: se
o mesmo ficheiro cambia `name_es` ou `short_description_es`, a revisión do
castelán queda pendente e hai que marcala nunha edición posterior. Os
índices, a orde dos puntos e os valores permitidos compróbanse ao gardar a
edición.

Un borrador edítase no mesmo número de revisión. Editar unha revisión
validada ou aprobada crea un borrador novo ligado a ela e deixa a orixinal
conxelada. A saída indica o número do borrador novo. Unha revisión rexeitada
corríxese con `correct`. Editar a revisión pública, ou a última revisión
pública dunha ruta retirada, tamén crea un borrador novo: a revisión pública
non cambia ata publicar outra.

O ficheiro de `resolve-duplicate` contén `kind`, `candidate_route_ids` e
`candidate_revision_ids`, copiados do informe completo de `duplicates`. Con
`kind: "existing_route"` leva `target_route_id`, que debe estar entre os
candidatos, e non leva `reason`. Con `kind: "distinct_identity"` leva un
`reason` non baleiro e non leva `target_route_id`. A ruta e a revisión de
orixe, o actor e a hora proceden sempre da orde. Se o conxunto de candidatos
cambiou, a orde devolve código 2 e pide executar de novo `duplicates`. Unha
revisión sen candidatos non precisa resolución.

O ficheiro de `--finding` contén `boundary_edition`, `track_identity`,
`affected`, `reviewer`, `reviewed_at`, `evidence`, `rationale` e
`whole_route_in_galicia`, todos obrigatorios. Os tres primeiros cópianse do
informe de `readiness` desa mesma revisión. `reviewed_at` é a data da
revisión humana, distinta da hora da decisión. `validate` só acepta un
achado afirmativo, completo e coincidente para un trazado na banda de
revisión de 40 m. Un achado non pode anular unha saída clara de Galicia, e
un achado desfasado ou innecesario bloquea a validación. `approve` volve
comprobar o achado gardado e non acepta outro ficheiro.

### Saída e privacidade

Todas as saídas exitosas van a stdout como liñas `etiqueta: valor`:

- **`edit`** escribe `route_id`, `revision_id`, `revision_number` e
  `state: draft`.
- **`readiness`** escribe `route_id`, `revision_number`, `ready`,
  `evaluated_at`, `geographic_status`, `geographic_reason`,
  `boundary_edition`, `track_identity` e `affected`. Un valor ausente
  aparece como `absent`. Despois escribe unha liña
  `blocker: field=... code=... message=...` por bloqueo, ou `blockers: none`.
  Un informe con bloqueos é unha lectura correcta con código 0 e non cambia
  o estado.
- **`duplicates`** escribe unha liña `candidate:` por ruta coincidente, en
  orde estable, co UUID da ruta, `kind=exact|likely`, a marca `published` e
  as listas `revision_ids` e `revision_numbers`. Sen coincidencias escribe
  `candidates: none`. Unha busca incompleta ou fallida é un erro con código
  1, nunca unha lista baleira. A busca só queda incompleta cando máis de 100
  revisións doutras rutas poden coincidir: a menos de 100 m e cunha
  diferenza de lonxitude de ata o 15 %. As revisións veciñas que non poden
  coincidir non contan para ese límite.
- **`resolve-duplicate`** escribe `decision_id` e `decision`. Con
  `existing_route` escribe tamén a ruta e a revisión privadas novas e a
  orixe (`source_route_id`, `source_revision_number`). Con
  `distinct_identity` escribe a ruta e a revisión conservadas.
- **`validate`, `approve` e `reject`** escriben `route_id`,
  `revision_number`, `state` e `decision_id`.
- **`correct`** escribe `route_id`, `source_revision_number`, o
  `revision_number` do borrador novo e `state: draft`.

Se a validación ou a aprobación ten bloqueos, a orde escribe en stderr
`route revision has unresolved blockers; no decision was recorded` e todos
os bloqueos, e devolve código 2 sen rexistrar ningunha decisión.

As ordes non mostran nunca o GPX orixinal, a xeometría, a referencia de
evidencia de permisos, a evidencia nin a xustificación dun achado, os
motivos de rexeitamento, a xustificación dunha identidade distinta, os
títulos privados nin o historial de auditoría. Tampouco mostran as súas
formas codificadas. Os valores dinámicos escápanse para que un carácter de
control non poida crear liñas falsas.

Códigos de saída:

- **0**: orde completada ou axuda.
- **2**: entrada ou configuración non válida, revisión inexistente,
  transición non permitida, conxunto de candidatos desfasado, conflito cunha
  decisión xa gardada ou bloqueo editorial que o operador pode corrixir.
- **1**: fallo operativo, como base de datos, avaliación xeográfica, busca
  de duplicados ou datos gardados corruptos.

A falta de `DATABASE_URL`, ou un valor mal formado, devolve 2; un fallo de
conexión cunha URL válida devolve 1.

### Exemplo: rexeitamento e corrección

Os identificadores son ilustrativos e `$ROUTE` é o UUID que devolveu
`import`.

```text
$ admin route reject --route-id $ROUTE --revision 1 --actor editora \
    --reason "Falta a atribución pública" --reason "Revisar o acceso"
route_id: 3f6c1a0e-5b7d-4c2a-9e8f-1a2b3c4d5e6f
revision_number: 1
state: rejected
decision_id: 12

$ admin route correct --route-id $ROUTE --revision 1
route_id: 3f6c1a0e-5b7d-4c2a-9e8f-1a2b3c4d5e6f
source_revision_number: 1
revision_number: 2
state: draft

$ admin route edit --route-id $ROUTE --revision 2 --file atribucion.json
$ admin route validate --route-id $ROUTE --revision 2 --actor editora
$ admin route approve --route-id $ROUTE --revision 2 --actor revisora
```

A revisión 1 segue rexeitada cos seus motivos. A 2 pasa de novo todas as
comprobacións antes de quedar aprobada e privada.

### Publicación, substitución e restauración

`admin route publish` rexistra os tres a cinco obxectivos de predición dunha
revisión aprobada e, só cando todos están preparados, publícaa. A orde esixe
`--route-id`, `--revision` e un `--actor` non baleiro. Non precisa a clave de
MeteoSIX nin fai unha consulta en vivo ao provedor. Unha revisión só validada,
rexeitada, cun permiso caducado ou cun rexistro pechado non se publica.

A mesma orde fai a primeira publicación dunha ruta, substitúe a súa revisión
pública por outra revisión aprobada e restaura unha ruta retirada co mesmo
identificador. Para corrixir unha ruta publicada edítase a súa revisión
pública, o que crea un borrador novo, e ese borrador valídase e apróbase. A
revisión pública anterior e os seus obxectivos seguen dispoñibles mentres se
preparan os da nova; o cambio só ocorre ao publicala. Unha ruta retirada só
volve cunha revisión nova aprobada: a revisión que estaba pública ao
retirala non se pode publicar outra vez, e tampouco unha revisión xa
substituída.

A orde le o estado público da ruta antes de preparar os obxectivos. Se outra
decisión o cambia mentres tanto, por exemplo outra publicación simultánea,
remata con código 2 sen cambiar a revisión pública, e os obxectivos da
revisión indicada quedan preparados en privado; a mensaxe de erro indícao.
Pódese repetir a orde contra o novo estado.

No éxito escribe `route_id`, `revision_number`, `state: published`,
`decision_id` e unha liña `target_revision_id` por punto na orde editorial.
Cando a publicación substitúe ou restaura unha revisión, engade
`replaced_revision_number` e `replaced_target_retirement`, con valor `retired`
ou `pending`. Despois do cambio, a orde retira as referencias de predición da
revisión anterior, sen tocar as da nova aínda que compartan coordenadas. Se
algunha retirada falla, a publicación mantense, a orde remata con código 0,
indica `pending` e escribe un aviso en stderr; repetir a mesma orde retoma só
as retiradas pendentes.

Non mostra o GPX, as coordenadas nin as evidencias privadas. Repetir a orde
para a mesma revisión pública confirma a decisión orixinal, mesmo se se indica
outro actor, sen crear outra publicación. Un fallo ao rexistrar obxectivos ou
ao gardar a publicación non imprime resultado de éxito: o rexistro parcial
queda recuperable e a ruta conserva o seu estado público anterior. Nese caso,
repítese a mesma orde; se a resposta da base de datos se perdeu, a repetición
descobre a publicación xa confirmada. Unha transición non permitida ou
conflito devolve código 2; os fallos operativos e os datos gardados corruptos
devolven código 1 cunha mensaxe segura.

```text
$ admin route publish --route-id $ROUTE --revision 2 --actor editora
route_id: <UUID>
revision_number: 2
state: published
decision_id: <id>
target_revision_id: <id>
target_revision_id: <id>
target_revision_id: <id>
replaced_revision_number: 1
replaced_target_retirement: retired
```

### Retirada

`admin route withdraw` retira unha ruta do catálogo público. A orde esixe
`--route-id`, `--revision`, un `--actor` non baleiro e un `--reason` non
baleiro. O actor non pode comezar por `sync:`, prefixo reservado ás fontes; se o
fai, remata con código 2 sen cambiar nada. A revisión debe ser a pública actual da
ruta: se xa non o é, porque outra decisión a substituíu ou restaurou a ruta
cunha revisión nova, remata con código 2 e non cambia nada. Unha revisión que
nunca foi pública, ou unha ruta ou revisión inexistente, tamén devolven
código 2. Un permiso caducado non impide retirar explicitamente a revisión.
Non precisa a clave de MeteoSIX nin fai unha consulta en vivo ao provedor.

Desde que a transacción se confirma, a ruta deixa de ser elixible para
calquera lectura pública futura. Conserva o seu identificador, a revisión
pública, o historial editorial e de publicación e o arquivo de predicións. As
demais revisións, borradores ou aprobadas e preparadas en privado, quedan
como estaban. Despois da retirada, a orde retira as referencias de predición
desa revisión, sen tocar as doutras revisións, rutas ou capacidades que usen
a mesma coordenada ou o mesmo obxectivo. Se algunha retirada falla, a
retirada da ruta mantense, a orde remata con código 0, indica
`target_retirement: pending` e escribe un aviso en stderr.

Repetir unha retirada manual, mesmo con outro actor ou motivo, devolve a decisión orixinal
sen crear outra nin substituír o seu actor, motivo ou momento, e retoma só as
referencias pendentes. Se a resposta da base de datos se perdeu, a repetición
descobre a retirada xa confirmada. Para restaurar a ruta hai que publicar
unha revisión nova, validada e aprobada, con `admin route publish`; a
publicación retirada non se pode republicar.

Se a ruta ten identidade de orixe, a mesma transacción garda un bloqueo de
republicación. Mentres estea activo, ningunha revisión sincronizada da ruta se
publica, aínda que xa estivese validada ou preparada: o intento falla sen
cambiar o estado público, os obxectivos nin o historial. Repetir a retirada non
crea outro bloqueo. As rutas manuais non se bloquean. Se a fonte xa retirou
a revisión, a orde devolve código 2. Esa retirada de fonte permite a
restauración cunha revisión sincronizada posterior.

No éxito escribe `route_id`, `revision_number`, `state: withdrawn`,
`decision_id` e `target_retirement`, con valor `retired` ou `pending`. Non
mostra o motivo, o GPX, as coordenadas nin as evidencias privadas: o motivo só
se garda na auditoría administrativa. Os fallos antes de confirmar a retirada
non imprimen resultado de éxito; os operativos e os datos gardados corruptos
devolven código 1 cunha mensaxe segura, e nese caso repítese a mesma orde.

```text
$ admin route withdraw --route-id $ROUTE --revision 2 --actor editora \
    --reason "Permiso retirado pola autoría"
route_id: <UUID>
revision_number: 2
state: withdrawn
decision_id: <id>
target_retirement: retired
```

### Levantar un bloqueo de republicación

`admin route lift-sync-block` esixe o UUID da ruta, o número da revisión que
motivou o bloqueo, un actor sen o prefixo reservado `sync:` e un motivo.
Garda o actor, o motivo e o instante do levantamento na auditoría. A orde
conserva a visibilidade da ruta. Repetila devolve o levantamento orixinal,
mesmo con outro actor ou motivo. Unha revisión sincronizada admitida antes
do levantamento segue sen poder publicarse.

O código 0 confirma o levantamento. A saída inclúe `route_id`,
`revision_number`, `sync_block: lifted`, `lifted_at` en UTC e
`lifted_through_revision` (o maior número de revisión no momento do
levantamento). O actor e o motivo quedan na auditoría. A ausencia de bloqueo,
unha revisión equivocada ou argumentos inválidos devolven código 2.
Un fallo operativo devolve código 1. A axuda está dispoñible sen conexión.

### Reconciliación

`admin route reconcile [--limit <number>]` fai unha soa pasada acotada, a man
ou desde un planificador externo; non hai daemon nin reintento inmediato. Non
precisa a clave de MeteoSIX nin fai unha consulta en vivo ao provedor. O
límite é un enteiro decimal de 1 a 100, por defecto 100; un valor fóra do
intervalo, non enteiro ou baleiro remata con código 2 antes de abrir a base
de datos.

Unha ruta deixa de ser elixible no instante exacto en que caduca o permiso da
súa revisión pública, sen esperar á orde: a consulta pública compara
`permission_expires_at <= instante`. A orde só **rexistra** esa caducidade
(`route_permission_expiries`, sen actor e distinta dunha retirada) e retira as
referencias de predición da revisión. Non toca o punteiro público, o historial
nin o arquivo, e unha revisión non caducada nunca se rexistra. Unha ruta
retirada non recibe rexistro de caducidade: conserva a súa decisión de
retirada. Se a revisión caducada foi substituída, non se rexistra nin afecta á
revisión nova.

Na mesma pasada, e dentro do mesmo orzamento, a orde pecha os borradores
preparados en privado cuxo permiso caducou e retoma a retirada que quedou
pendente tras unha caducidade, unha cancelación, unha retirada ou unha
substitución. Captura un único instante para avaliar as caducidades públicas e privadas.
Se se cancela o contexto, detén a pasada e conserva os resultados xa obtidos.
Procesa como máximo `--limit` revisións distintas en total, e
ningunha máis dunha vez por pasada. Todas as categorías comparten unha cola:
primeiro as revisións nunca intentadas e despois as que teñen o intento máis
antigo. A selección gárdase antes de intentar a operación, cunha orde crecente
que distingue intentos no mesmo instante. Así, un fallo antes de gardar unha
caducidade ou un peche tampouco bloquea as demais revisións. Se non se pode
gardar o intento, a pasada detense antes de facer efectos desa revisión. Un
fallo dunha revisión non detén as outras. Só se retiran as referencias da
propia revisión, aínda que outra comparta coordenada ou obxectivo.

Escribe unha liña por revisión procesada e os totais:

```text
$ admin route reconcile --limit 10
revision: route_id=<UUID> revision_number=2 category=public_expiry expiry_recorded=true target_retirement=retired
revision: route_id=<UUID> revision_number=1 category=released expiry_recorded=false target_retirement=pending problem=retirement_pending
limit: 10
limit_reached: false
processed: 2
expiries_recorded: 1
retired: 1
pending: 1
failed: 0
```

`category` é `public_expiry`, `private_expiry`, `cancelled` ou `released`
(retirada ou substituída). `expiry_recorded` indica que esta pasada gardou a
caducidade ou o peche. `target_retirement` é `retired` ou `pending`, e
`problem` aparece só se hai un fallo seguro: `retirement_pending`,
`storage_failure` ou `failure`. Os totais poden solaparse, porque unha
revisión pode rexistrar a caducidade e quedar con retirada pendente.

Código 0: pasada baleira ou cuxo traballo intentado quedou resolto. Alcanzar o
límite (`limit_reached: true`) non é un erro e non significa que a cola estea
baleira: executa outra pasada. Código 1: algunha revisión fallou ou a súa
retirada segue pendente (stderr indica cantas), ou unha lectura da base de
datos falla ou se cancela; o que xa se gardou consérvase no resultado e
repetir a orde retoma o traballo sen duplicar decisións. Non mostra
evidencias de permiso, GPX, coordenadas, motivos nin referencias do rexistro.

### Sincronización de rutas

`admin route sync-routes [--source osm|xunta] [--dataset NNNN] [--max-new N]`
sincroniza as fontes abertas e aplica cada captura ao catálogo coa xanela de
elevación MDT25 do WCS do IGN. Sen `--source` procesa primeiro a Xunta e
despois OSM; un fallo nunha fonte ou conxunto infórmase e non impide
procesar o seguinte.

- `--source xunta` descarga do portal de datos abertos da Xunta a ficha e o
  KMZ dos conxuntos de etapas dos Camiños `0004`, `0049`, `0076`, `0255`,
  `0256`, `0258`, `0259`, `0390` e `0391`, nesa orde e, dentro de cada un,
  por código de etapa. Unha etapa só se publica se a lonxitude do seu
  trazado está entre o 85 % e o 115 %, ambos incluídos, da lonxitude oficial
  fixada para ela a partir de caminodesantiago.gal. Unha etapa sen
  lonxitude oficial fixada omítese como `unverified_length`, e unha fóra da
  banda, por exemplo un trazado truncado, como `length_out_of_range`. Unha
  etapa repetida nun conxunto posterior
  omítese como `duplicate` da que xa está publicada. Só as fichas de `0049`,
  `0256` e `0390` enumeran as súas etapas; se a ficha e o KMZ coinciden, o
  ámbito figura como `complete: true` e unha etapa coñecida que ambos omiten
  retírase, ou descártase a súa revisión pendente se nunca foi pública. Os
  demais conxuntos, ou unha ficha cun texto non recoñecido, achegan altas e
  cambios pero nunca retiran por ausencia. Unha captura fallida ou unha
  xeometría non válida conserva a revisión vixente.
- `--source osm` consulta en Overpass (`overpass-api.de`) o inventario das
  relacións `type=route` con `route=hiking` ou `foot` da área de Galicia e
  descarga da API oficial de OSM, unha a unha e por identificador
  ascendente, as que teñen unha única referencia `PR-G`, `GR` ou `SL-G`.
  As dúas APIs reciben `User-Agent: saefora/1.0
  (+https://github.com/DeJordev/saefora)`, co contacto que piden as súas
  políticas de uso; `overpass-api.de` rexeita un `saefora` sen máis con
  `406`.
  O inventario é completo (`complete: true`) se a resposta non trae
  `remark`, empeza pola área de Galicia, remata cun reconto que coincide coas
  relacións recibidas, sen identificadores repetidos, a súa base de datos
  ten 48 h como moito e admite como mínimo o 80 % das relacións do último
  inventario completo, que a orde arquiva. Se non, a liña
  `incomplete: inventory_incomplete` ou `incomplete: inventory_drop` indica
  o motivo, as relacións do inventario seguen actualizándose e non se retira
  nada por ausencia. Cun inventario completo e sen `--max-new`, cada ruta
  sincronizada que falta nel compróbase na API de OSM: se a relación está
  eliminada (`410`) ou non existe (`404`), retírase; se xa non é unha ruta de
  sendeirismo con referencia admitida, tamén; se segue admitida, consérvase
  e figura como omitida (`inventory_discrepancy`); se a consulta falla,
  consérvase e figura como fallo. Unha relación descargada que perde a
  referencia admitida retírase, ou descártase a súa revisión pendente se
  nunca foi pública. Unha relación que non se pode descargar conserva a súa
  revisión e figura como fallo.

`--dataset` require `--source xunta` e admite un dos nove conxuntos.
`--max-new N`, cun enteiro entre 1 e 10000, limita as rutas novas de toda a
execución: unha identidade sen ruta sincronizada no catálogo consome o límite
só cando o catálogo a admite, na orde de proceso. As rutas xa coñecidas
actualízanse igual. Esgotado o límite, cada etapa ou relación nova válida
figura como omitida (`deferred_max_new`) sen chegar ao catálogo, e a orde
non remata con erro por iso. Con `--max-new` non se retira ningunha ruta por
ausencia: cada ámbito engade a liña `absence_withdrawals: disabled_by_max_new`,
unha evidencia de ausencia figura como `absence_disabled_by_max_new` e OSM
non consulta a API para confirmar ausencias. Unha
selección non válida remata con código 2 antes de abrir a base de datos.

Só se executa unha sincronización por fonte e conxunto de cada vez. Cada
ámbito mantén o seu bloqueo durante a captura e a aplicación; se outra
execución o ten, a orde non consulta esa fonte, indícao en stderr e
continúa coa seguinte.

Escribe o ámbito, unha liña por identidade, as notas da captura e os totais:

```text
$ admin route sync-routes --source osm
source: osm
complete: true
record: identity=osm:relation/5434597 outcome=added route_id=<UUID> revision_number=1
note: identity=osm:relation/5434597 text="pruned dangling way 1474358700 (6.7 m)"
added: 1
changed: 0
unchanged: 0
withdrawn: 0
discarded: 0
omitted: 0
failed: 0
```

`outcome` é `added`, `changed`, `unchanged`, `withdrawn`, `discarded`,
`omitted` ou `failed`. `omission` dá o motivo dunha omisión, como
`ref_not_admitted`, `missing_name`, `invalid_track`,
`discontinuous_track`, `unverified_length`, `length_out_of_range`,
`elevation_unavailable`, `deferred_max_new`, `absence_disabled_by_max_new`,
`inventory_discrepancy`,
`duplicate` (con `conflict_route_id`), `withdrawn` ou `sync_blocked`. `problem` só nomea
categorías seguras: `relation_gone`, `relation_not_found`,
`osm_unavailable`, `osm_inventory_unavailable`,
`elevation_service_unavailable`, `retirement_pending`,
`conflict`, `canceled`, `storage_failure`, `target_registry_failure` ou
`error`. As notas recollen os axustes da captura, como cada ramal podado ou
a unión de dous tramos consecutivos. Cada ámbito da Xunta engade a liña
`dataset`. `scope_error` aparece se a captura ou a sincronización do ámbito
falla; os erros da Xunta figuran como `error`.

Código 0: ningún fallo nin traballo pendente; as omisións non son erros.
Código 1: algunha entrada fallou ou ten retirada de referencias pendente, o
ámbito fallou, outra sincronización dalgún ámbito seleccionado está en curso
ou falla a conexión á base de datos. Se unha cancelación deixa unha fonte sen
iniciar, indícaa en stderr e devolve tamén código 1. Ese código mantense aínda
que a outra fonte complete o seu traballo. A última liña de stderr conta por
separado as entradas e os ámbitos que quedan por reintentar, por exemplo
`error: 1 scopes failed; repeat the command to retry`. Repetir a orde reintenta sen
duplicar rutas; sen cambios nas fontes, informa `unchanged`. Código 2: argumentos non válidos ou
`DATABASE_URL` ausente ou non válido.

### Exemplo: fronteira e duplicado

```text
$ admin route readiness --route-id $ROUTE --revision 1
...
geographic_status: needs_review
geographic_reason: boundary_uncertain
boundary_edition: cnig-2026-07-28
track_identity: <hash do trazado>
affected: <segmento ou punto afectado>
blocker: field=geography code=boundary_uncertain message=...

$ admin route validate --route-id $ROUTE --revision 1 --actor editora \
    --finding achado.json

$ admin route duplicates --route-id $ROUTE --revision 1
route_id: 3f6c1a0e-5b7d-4c2a-9e8f-1a2b3c4d5e6f
revision_number: 1
candidate: route_id=9d0e... kind=exact published=false revision_ids=41 revision_numbers=1

$ admin route resolve-duplicate --route-id $ROUTE --revision 1 \
    --actor editora --decision duplicado.json
decision_id: 7
decision: distinct_identity
route_id: 3f6c1a0e-5b7d-4c2a-9e8f-1a2b3c4d5e6f
revision_number: 1
```

`achado.json` copia `boundary_edition`, `track_identity` e `affected`
do informe e engade a revisión humana:

```json
{"boundary_edition": "cnig-2026-07-28", "track_identity": "<hash do trazado>",
 "affected": "<segmento ou punto afectado>", "reviewer": "revisora",
 "reviewed_at": "2026-09-27T09:00:00+02:00", "evidence": "<referencia interna>",
 "rationale": "<xustificación>", "whole_route_in_galicia": true}
```

`duplicado.json` copia o conxunto completo do informe:

```json
{"kind": "distinct_identity", "candidate_route_ids": ["9d0e..."],
 "candidate_revision_ids": [41], "reason": "<xustificación>"}
```

## Arquivo de observacións

`worker observations sync` usa `DATABASE_URL` e non require credenciais de
MeteoGalicia. Despois de aplicar as migracións, prográmao unha vez ao día co
planificador do despregamento. A primeira execución solicita o ano en curso e
os dez anteriores ata onte en UTC. As seguintes retoman dende o último día
consultado con éxito por estación, cun solapamento de 30 días para actualizar revisións.
Un único proceso sincroniza a base á vez. Un fallo devólvese como erro, e o
seguinte intento conserva os lotes que xa remataron.

O detalle horario cárgase automaticamente cando se abre un día no explorador.
A API necesita acceso de saída ao servizo horario público de MeteoGalicia para
consultar xanelas que aínda non están no arquivo. A carga diaria mantén a
retención de 90 días das respostas orixinais, incluídas as horarias.
