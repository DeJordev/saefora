# Referencia da liña de comandos

[English](../en/reference/cli.md)

Executa as ordes desde a raíz do repositorio con `go run ./cmd/admin` ou `go run ./cmd/worker`. Cada nivel acepta `--help` sen conectar á base de datos.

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
| `worker observations sync` | Sen argumentos | `DATABASE_URL` |

`--latitude` e `--longitude` usan WGS 84 en graos decimais (`[-90, 90]` e `[-180, 180]`). `--source-capability` indica a procedencia e `--source-reference` o identificador propio desa procedencia. Repetir `register` coa mesma referencia e coordenada é idempotente; cambiar a coordenada abre unha revisión nova. `deactivate` e `reactivate` tamén son idempotentes. `list --state all` inclúe asociacións inactivas.

## Estado e saída

`admin forecast target` escribe unha referencia por liña en stdout; sen resultados, `list` imprime `no forecast targets found`. `status` mostra `run:`, `last_completed:`, `last_successful:`, `archive_gaps:` e o último `prune` (máis `unfinished:` e `last_successful_prune:` cando existen). Os punteiros de execución distinguen `observed` e `promoted`; `-` indica que non hai punteiro. Os traballos mostran resultado, categoría de fallo segura, instantes UTC e contadores (reintentos e ocos incluídos).

`point` imprime `outcome`, modelo/malla, execución, horizonte e centro da cela, seguidos de `effective_point`, `value`, `absence`, `solar` e `solar_absence` segundo o que haxa. Os resultados posibles son `cache_hit`, `cache_filled`, `uncached_no_run`, `uncached_stale_run` e `uncached_solar_failed`.

`admin hiking evaluate` valora de 1 a 5 puntos de revisións monitorizadas na orde indicada. Podes repetir unha revisión con altitudes distintas; cada aparición conta como un punto propio. `--duration` vai en horas enteiras; a altitude opcional é un número finito de metros entre `-500` e `9000` (descoñecida se se omite). Só le a execución WRF de 1 km promovida e non pide `METEOSIX_API_KEY`. A saída está pensada para persoas, non para scripts: mostra política, modelo, malla, execución, antigüidade, puntos solicitados e efectivos e, por xanela, indicadores, condición limitante, ausencias e avisos (instantes en UTC e valores con unidades). Un horizonte baleiro imprime `no_horizon` ou `horizon_shorter_than_duration`.

Na forma por coordenadas, a consulta é puntual e non garda a entrada. Imprime `cell_center` (centro da cela normalizada), nunca `requested` nin a coordenada orixinal. Calquera resposta con valores numéricos valórase, aínda que non saia da caché. Sen valores devolve `no_usable_run` e código `1`; con valores pero sen xanelas posibles, mostra o motivo do horizonte baleiro e código `0`. As dúas formas son excluíntes e a de coordenadas precisa `METEOSIX_API_KEY` (nunca se imprime nin se rexistra).

Nesta orde, `unknown_target_revision` devolve código `2` e `no_promoted_run` devolve `1`. Os fallos operativos devolven `1` cunha mensaxe segura, sen mostrar nunca a URL da base de datos nin a coordenada de entrada.

`admin route import` importa un borrador privado desde un GPX local (máximo 10 MiB) cunha descrición de fonte non baleira. En stdout imprime `route_id` (UUID), `revision_id` (interno) e `revision_number` (`1`). Non imprime GPX, coordenadas nin ligazóns públicas.

`admin route inspect` le unha revisión exacta dun borrador polo seu UUID e número de revisión (enteiro positivo en rango `INTEGER`). Imprime en stdout `route_id`, `revision_id`, `revision_number`, `status: draft`, a descrición da fonte nunha soa liña cos controis escapados, a distancia en metros, o ascenso (ou `absent`), o número de puntos e a data UTC de creación. Omite GPX, coordenadas, evidencias privadas e ligazóns públicas.

En `import` e `inspect`, un GPX maior de 10 MiB, un erro de lectura, un GPX inválido, argumentos erróneos ou a ausencia do borrador devolven código `2` sen filtrar rutas locais nin contido GPX. A falta ou mala configuración de `DATABASE_URL` devolve `2`; os fallos de conexión ou persistencia devolven `1` sen detalles SQL nin internos de PostgreSQL.

`sync`, `prune` e `point` escriben un resumo JSON operativo en stderr; axudas e resultados van a stdout e erros a stderr. Ningún resumo inclúe a clave nin a URL autenticada. Códigos de saída: `0` éxito ou axuda, `2` argumentos ou configuración non válidos e `1` fallo operativo. Con `go run`, Go pode engadir `exit status N` en stderr; para automatizar, compila o binario e le o seu código directamente.

Consulta as [variables de ambiente](environment.md) e os [resultados persistidos](schema.md#valores-controlados).

A comprobación en vivo de MeteoSIX é manual e queda fóra do gate: `go test -count=1 -tags=live ./tests/provider/...`. Sen `METEOSIX_API_KEY` omítese antes de facer ningunha chamada de rede, e nunca imprime a clave nin a URL autenticada.

## Revisión editorial de rutas

As ordes editoriais de `admin route` actúan sobre unha revisión exacta (`--route-id` e `--revision`). Ningunha publica a ruta: unha revisión aprobada segue privada e `current_public_revision_id` non cambia. Non fan falta SQL directo nin `METEOSIX_API_KEY`.

`resolve-duplicate`, `validate`, `approve` e `reject` rexistran unha decisión auditada co `--actor` indicado (non baleiro nin só espazos) e coa hora UTC capturada unha vez por invocación. A orde non reintenta: se perdes a conexión e dubidas do resultado, revisa primeiro con `inspect` ou `readiness` antes de repetir, porque cada chamada é unha petición nova coa súa hora. `reject` conserva a orde dos `--reason` (ningún baleiro).

### Ficheiros JSON

`--file`, `--decision` e `--finding` len un ficheiro local regular de ata 1 MiB cun único obxecto JSON (non aceptan stdin nin JSON en liña). Un ficheiro ausente, ilexible, demasiado grande, mal formado ou con datos extra devolve código `2`. Unha clave descoñecida ou un tipo incorrecto devolve `2` nomeando só a clave. Os erros nunca mostran a ruta nin o contido do ficheiro. As datas usan RFC 3339 con desprazamento explícito (por exemplo `2026-09-27T09:00:00+02:00`) e gárdanse en UTC.

O ficheiro de `edit` é unha actualización parcial: o omitido consérvase e `null` borra un campo opcional. Un obxecto baleiro rexéitase.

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

`points` substitúe toda a selección (`gpx_index` empeza en `0`; `[]` bóraa). `spanish_reviewed` só marca o castelán xa gardado: se o mesmo ficheiro cambia `name_es` ou `short_description_es`, a revisión do castelán queda pendente e hai que marcala noutra edición posterior. Os índices, a orde e os valores permitidos compróbanse ao gardar.

Un borrador edítase na mesma revisión. Editar unha revisión validada, aprobada, pública ou a última revisión pública dunha ruta retirada crea un borrador novo ligado a ela e deixa a orixinal conxelada (a saída mostra o novo número). Unha revisión rexeitada corríxese con `correct`. A revisión pública non cambia ata publicar outra.

O ficheiro de `resolve-duplicate` inclúe `kind`, `candidate_route_ids` e `candidate_revision_ids`, copiados do informe completo de `duplicates`. Con `kind: "existing_route"` engade `target_route_id` (ten que estar entre os candidatos) e omite `reason`. Con `kind: "distinct_identity"` engade un `reason` non baleiro e omite `target_route_id`. A orixe, o actor e a hora saen sempre da orde. Se os candidatos cambiaron, devolve `2` e pide repetir `duplicates`. Sen candidatos non fai falta resolución.

O ficheiro de `--finding` inclúe `boundary_edition`, `track_identity`, `affected`, `reviewer`, `reviewed_at`, `evidence`, `rationale` e `whole_route_in_galicia`, todos obrigatorios. Os tres primeiros cópianse de `readiness` desa mesma revisión. `reviewed_at` é a data da revisión humana (distinta da hora da decisión). `validate` só admite un achado afirmativo, completo e coincidente para un trazado na banda de 40 m; non pode anular unha saída clara de Galicia, e un achado desfasado ou innecesario bloquea a validación. `approve` volve comprobar o achado gardado e non acepta outro ficheiro.

### Saída e privacidade

As saídas exitosas van a stdout como liñas `etiqueta: valor`:

- **`edit`**: `route_id`, `revision_id`, `revision_number` e `state: draft`.
- **`readiness`**: `route_id`, `revision_number`, `ready`, `evaluated_at`, `geographic_status`, `geographic_reason`, `boundary_edition`, `track_identity` e `affected` (`absent` cando falta un valor). Despois, unha liña `blocker: field=... code=... message=...` por bloqueo, ou `blockers: none`. Un informe con bloqueos devolve código `0` e non cambia o estado.
- **`duplicates`**: unha liña `candidate:` por ruta coincidente en orde estable (UUID, `kind=exact|likely`, `published`, `revision_ids`, `revision_numbers`), ou `candidates: none`. Unha busca incompleta ou fallida devolve `1`, nunca unha lista baleira. Só queda incompleta cando máis de 100 revisións doutras rutas poden coincidir (a menos de 100 m e ata un 15 % de diferenza de lonxitude); as veciñas que non poden coincidir non contan.
- **`resolve-duplicate`**: `decision_id` e `decision`. Con `existing_route` engade a ruta e revisión privadas novas máis a orixe (`source_route_id`, `source_revision_number`); con `distinct_identity`, a ruta e revisión conservadas.
- **`validate`, `approve` e `reject`**: `route_id`, `revision_number`, `state` e `decision_id`.
- **`correct`**: `route_id`, `source_revision_number`, o `revision_number` do borrador novo e `state: draft`.

Se `validate` ou `approve` teñen bloqueos, escriben `route revision has unresolved blockers; no decision was recorded` cos bloqueos en stderr e devolven `2` sen gardar decisión.

Ningunha orde imprime o GPX orixinal, a xeometría, a referencia de evidencia de permisos, a evidencia nin xustificación dun achado, os motivos de rexeitamento, a xustificación dunha identidade distinta, os títulos privados nin o historial de auditoría (tampouco codificados). Os valores dinámicos escápanse para que ningún carácter de control poida falsificar liñas.

Códigos de saída:

- **0**: completada ou axuda.
- **2**: entrada ou configuración non válida, revisión inexistente, transición non permitida, candidatos desfasados, conflito cunha decisión gardada ou bloqueo editorial corrixible.
- **1**: fallo operativo (base de datos, avaliación xeográfica, busca de duplicados ou datos corruptos).

Un `DATABASE_URL` ausente ou mal formado devolve `2`; un fallo de conexión cunha URL válida devolve `1`.

### Exemplo: rexeitamento e corrección

Os identificadores son ilustrativos e `$ROUTE` é o UUID devolto por `import`.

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

A revisión 1 segue rexeitada cos seus motivos. A 2 pasa todas as comprobacións antes de quedar aprobada e privada.

### Publicación, substitución e restauración

`admin route publish` rexistra os 3–5 obxectivos de predición dunha revisión aprobada e publícaa só cando todos están preparados. Esixe `--route-id`, `--revision` e `--actor` non baleiro, sen `METEOSIX_API_KEY` nin chamadas ao provedor. Unha revisión só validada, rexeitada, con permiso caducado ou cun rexistro pechado non se publica.

A mesma orde fai a primeira publicación, substitúe a revisión pública por outra aprobada e restaura unha ruta retirada co mesmo identificador. Para corrixir unha ruta publicada, edita a revisión pública (crea un borrador novo), valídaa e apróbaa: a anterior segue servindo mentres se preparan os novos obxectivos. Unha ruta retirada só volve cunha revisión nova aprobada; non se pode republicar a revisión retirada nin unha substituída.

A orde le o estado público antes de preparar os obxectivos. Se outra decisión o cambia mentres tanto, remata con `2` sen tocar a revisión pública e deixa os obxectivos da nova revisión preparados en privado (o erro indícao). Podes repetir a orde contra o novo estado.

En éxito imprime `route_id`, `revision_number`, `state: published`, `decision_id` e unha liña `target_revision_id` por punto na orde editorial. Ao substituír ou restaurar engade `replaced_revision_number` e `replaced_target_retirement` (`retired` ou `pending`). Despois retira as referencias da revisión anterior sen tocar as da nova aínda que compartan coordenadas. Se algunha retirada falla, a publicación mantense, sae con `0`, marca `pending` e avisa en stderr; repetir a orde retoma só as retiradas pendentes.

Non mostra GPX, coordenadas nin evidencias privadas. Repetila para a mesma revisión pública devolve a decisión orixinal (mesmo con outro actor). Un fallo antes de confirmar non imprime éxito; o rexistro parcial queda recuperable e o estado público anterior mantense. Repite a orde para retomar ou detectar unha confirmación perdida. Transicións non permitidas ou conflitos devolven `2`; fallos operativos ou datos corruptos devolven `1`.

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

`admin route withdraw` retira unha ruta do catálogo público. Esixe `--route-id`, `--revision`, `--actor` non baleiro e `--reason` non baleiro. O actor non pode empezar por `sync:` (reservado ás fontes; devolve `2` sen cambiar nada). A revisión ten que ser a pública actual; se non o é, nunca foi pública ou non existe, devolve `2`. Un permiso caducado non impide retirala, e non require `METEOSIX_API_KEY`.

Tras confirmar, a ruta deixa de saír en calquera lectura pública futura, pero conserva identificador, revisión pública, historial e arquivo de predicións. As demais revisións quedan intactas. Despois retira as referencias de predición desa revisión sen tocar outras revisións, rutas ou capacidades que compartan coordenada. Se algunha retirada falla, a retirada da ruta mantense, sae con `0`, marca `target_retirement: pending` e avisa en stderr.

Repetir unha retirada manual (mesmo con outro actor ou motivo) devolve a decisión orixinal e retoma só as referencias pendentes. Para restaurar a ruta fai falta publicar unha revisión nova aprobada con `admin route publish`.

Se a ruta ten identidade de orixe, a mesma transacción crea un bloqueo de republicación: ningunha revisión sincronizada pode publicarse mentres estea activo. Repetir a retirada non duplica o bloqueo, e as rutas manuais non se bloquean. Se a fonte xa retirou a revisión, devolve `2` (esa retirada de fonte permite restaurar cunha revisión sincronizada posterior).

En éxito imprime `route_id`, `revision_number`, `state: withdrawn`, `decision_id` e `target_retirement` (`retired` ou `pending`). O motivo só vai á auditoría, nunca á saída (tampouco GPX, coordenadas nin evidencias privadas). Os fallos operativos devolven `1` cunha mensaxe segura para repetir a orde.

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

`admin route lift-sync-block` esixe `--route-id`, a `--revision` que orixinou o bloqueo, un `--actor` sen prefixo `sync:` e un `--reason`. Garda actor, motivo e hora na auditoría sen cambiar a visibilidade da ruta. Repetila devolve o levantamento orixinal (mesmo con outro actor ou motivo). Unha revisión sincronizada admitida antes do levantamento segue bloqueada.

Código `0` confirma e imprime `route_id`, `revision_number`, `sync_block: lifted`, `lifted_at` en UTC e `lifted_through_revision` (maior número de revisión nese momento). Falta de bloqueo, revisión equivocada ou argumentos inválidos devolven `2`; fallo operativo, `1`. A axuda funciona sen conexión.

### Reconciliación

`admin route reconcile [--limit <number>]` executa unha pasada acoutada (manual ou desde un planificador), sen daemon, sen reintento inmediato e sen `METEOSIX_API_KEY`. `--limit` é un enteiro decimal de `1` a `100` (por defecto `100`); fóra dese rango devolve `2` antes de abrir a base de datos.

Unha ruta deixa de ser elixible no instante en que caduca o permiso (`permission_expires_at <= instante`), sen esperar á orde. `reconcile` só **rexistra** esa caducidade (`route_permission_expiries`, sen actor) e retira as súas referencias de predición. Non toca o punteiro público, o historial nin o arquivo. Unha ruta xa retirada ou substituída non recibe rexistro de caducidade.

Na mesma pasada e orzamento pecha os borradores preparados en privado con permiso caducado e retoma retiradas pendentes (caducidade, cancelación, retirada ou substitución), cun único instante capturado para todas as caducidades. Unha cancelación de contexto para a pasada conservando o xa feito. Procesa ata `--limit` revisións distintas, sen repetir ningunha, nunha cola compartida (primeiro as nunca intentadas e logo as do intento máis antigo). O intento gárdase antes de executar para que un fallo non bloquee as demais; se non se pode gardar o intento, a pasada detense. Retíranse só as referencias da propia revisión.

Imprime unha liña por revisión procesada e os totais:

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

`category` é `public_expiry`, `private_expiry`, `cancelled` ou `released` (retirada ou substituída). `expiry_recorded` indica que esta pasada gardou a caducidade ou o peche. `target_retirement` é `retired` ou `pending`, e `problem` só sae en fallos seguros: `retirement_pending`, `storage_failure` ou `failure`. Os totais poden solaparse.

Despois, a mesma orde asigna os concellos que falten ás revisións públicas, con outro orzamento de `--limit` revisións. Cada revisión pertence aos concellos que reúnen polo menos o 10 % da súa lonxitude, ou só ao de maior lonxitude se ningún chega. Se había revisións pendentes, imprime `territory_pending` e `territory_assigned`. Unha ruta sen concello segue publicada; un fallo devolve `1` e reinténtase na seguinte pasada.

Código `0`: pasada baleira ou traballo resolto (`limit_reached: true` non é un erro: lanza outra pasada). Código `1`: algún fallo ou retirada pendente (stderr conta cantos), ou erro/cancelación da base de datos; o xa gardado consérvase e repetir retoma sen duplicar. Non mostra evidencias de permiso, GPX, coordenadas, motivos nin referencias do rexistro.

### Sincronización de rutas

`admin route sync-routes [--source osm|xunta] [--dataset NNNN] [--max-new N]` descarga as fontes abertas e aplícaas ao catálogo usando a elevación MDT25 do WCS do IGN. Sen `--source` procesa primeiro Xunta e despois OSM; un fallo nunha fonte ou conxunto non impide seguir co seguinte.

- `--source xunta` descarga do portal aberto da Xunta a ficha e o KMZ dos conxuntos `0004`, `0049`, `0076`, `0255`, `0256`, `0258`, `0259`, `0390` e `0391` (nesa orde e por código de etapa). Unha etapa só se publica se a súa lonxitude está entre o 85 % e o 115 % (ambos incluídos) da lonxitude oficial fixada de caminodesantiago.gal; sen ela omítese como `unverified_length`, e fóra de banda como `length_out_of_range`. Unha etapa repetida nun conxunto posterior omítese como `duplicate`. Só `0049`, `0256` e `0390` enumeran etapas na ficha: se ficha e KMZ coinciden, márcanse `complete: true` e unha etapa ausente retírase (ou descártase se nunca foi pública). Os demais conxuntos, ou unha ficha non recoñecida, achegan altas e cambios pero nunca retiran por ausencia. Unha captura fallida ou xeometría inválida conserva a revisión vixente.
- `--source osm` pide a Overpass (`overpass-api.de`) o inventario de relacións `type=route` con `route=hiking` ou `foot` en Galicia e descarga da API oficial de OSM (por ID ascendente) as que teñen unha única referencia `PR-G`, `GR` ou `SL-G`. Ambas APIs reciben `User-Agent: saefora/1.0 (+https://github.com/DeJordev/saefora)` (`overpass-api.de` devolve `406` sen contacto). O inventario é `complete: true` se non trae `remark`, empeza pola área de Galicia, cadra o reconto final sen IDs repetidos, a base de datos ten como moito 48 h e mantén polo menos o 80 % das relacións do último inventario completo arquivado. Se non, marca `incomplete: inventory_incomplete` ou `incomplete: inventory_drop`, actualiza igual o recibido e non retira nada por ausencia. Cun inventario completo e sen `--max-new`, cada ruta ausente compárase na API de OSM: `410` ou `404` retíraa; se perdeu a referencia admitida tamén; se segue admitida omítese como `inventory_discrepancy`; se a consulta falla márcase como fallo. Unha relación descargada que perde a referencia retírase (ou descártase se nunca foi pública); se falla a descarga, conserva a revisión vixente.

`--dataset` require `--source xunta`. `--max-new N` (`1`–`10000`) limita as rutas novas de toda a execución: as xa coñecidas actualízanse igual e, esgotado o límite, as novas válidas omítense como `deferred_max_new` sen erro. Con `--max-new` desactívanse as retiradas por ausencia (`absence_withdrawals: disabled_by_max_new`, `absence_disabled_by_max_new`, e OSM non consulta ausencias). Unha selección inválida devolve `2` antes de abrir a base de datos.

Só corre unha sincronización por fonte e conxunto á vez. Cada ámbito mantén un bloqueo durante captura e aplicación; se outro proceso o ten, omítese esa fonte avisando en stderr e continúase coa seguinte.

Imprime o ámbito, unha liña por identidade, as notas da captura e os totais:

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

`outcome` é `added`, `changed`, `unchanged`, `withdrawn`, `discarded`, `omitted` ou `failed`. `omission` explica o motivo (`ref_not_admitted`, `missing_name`, `invalid_track`, `discontinuous_track`, `unverified_length`, `length_out_of_range`, `elevation_unavailable`, `deferred_max_new`, `absence_disabled_by_max_new`, `inventory_discrepancy`, `duplicate` con `conflict_route_id`, `withdrawn` ou `sync_blocked`). `problem` usa só categorías seguras (`relation_gone`, `relation_not_found`, `osm_unavailable`, `osm_inventory_unavailable`, `elevation_service_unavailable`, `retirement_pending`, `conflict`, `canceled`, `storage_failure`, `target_registry_failure` ou `error`). As notas recollen axustes como ramais podados ou tramos unidos. Cada ámbito da Xunta engade `dataset`, e `scope_error` aparece se falla o ámbito (os erros da Xunta saen como `error`).

Código `0`: sen fallos nin traballo pendente (as omisións non son erros). Código `1`: algunha entrada fallou ou ten retirada pendente, fallou o ámbito, outra sincronización está en curso, fallou a base de datos ou unha cancelación deixou unha fonte sen iniciar (a última liña de stderr conta entradas e ámbitos pendentes, p. ex. `error: 1 scopes failed; repeat the command to retry`). Repetir reintenta sen duplicar rutas; sen cambios nas fontes devolve `unchanged`. Código `2`: argumentos inválidos ou `DATABASE_URL` ausente/inválido.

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

`achado.json` copia `boundary_edition`, `track_identity` e `affected` do informe e engade a revisión humana:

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

`worker observations sync` usa `DATABASE_URL` e non precisa credenciais de MeteoGalicia. Tras aplicar as migracións, prográmao unha vez ao día no planificador. A primeira pasada pide o ano en curso e os dez anteriores ata onte (UTC); as seguintes retoman desde o último día exitoso por estación cun solapamento de 30 días para recoller revisións. Só corre un proceso á vez; se falla, devolve erro e o seguinte intento conserva os lotes rematados.

O detalle horario cárgase ao abrir un día no explorador. A API precisa saída ao servizo horario público de MeteoGalicia para pedir xanelas aínda non arquivadas. A carga diaria mantén a retención de 90 días das respostas orixinais, incluídas as horarias.
