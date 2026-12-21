# Executar as probas

Desde a raíz do repositorio, usa o gate completo antes de propoñer un cambio:

```sh
make check
```

A proba interna de admisión compartida entre busca e resolución rexistra a
limpeza antes de iniciar as operacións, detecta unha operación que remata antes
de reter todas as peticións e acouta a espera e a limpeza a cinco segundos
cada unha. Unha regresión en proceso separado comproba o fallo explícito e a
limpeza sen bloquear a suite enteira. Podes executar estas probas con:

```sh
go test -race -count=1 -run 'TestSharedAdmission|TestSearchAndResolutionShareOneOperationLimit' ./internal/locationexperience/resolve
```

O gate non inicia PostgreSQL nin executa as probas de integración. Para estas,
inicia e migra primeiro a base de desenvolvemento:

```sh
make dev-db
make migrate
make test-integration
```

O target executa os paquetes de integración un de cada vez (`go test -p 1`):
todos comparten a mesma base e filas globais, como a execución observada da
predición, e dous paquetes simultáneos romperían as fixtures un do outro.

Para acoutar a suite, `RUN` recibe un patrón de `go test -run`. Aínda usa a
mesma base e os mesmos argumentos fixos que a suite completa:

```sh
make test-integration RUN='TestForecastRead(Current|Exact)'
```

Para probar o ciclo de PR-G 170, define `DATABASE_URL` cunha base
PostgreSQL/PostGIS desbotable, xa migrada e sen esa ruta:

```sh
make test-integration RUN=TestRouteSourcingOSM
```

As probas usan mostras fixadas de OSM e do MDT25 en servidores locais.
Comproban o reintento tras fallar o WCS, a publicación cos tres obxectivos
de predición, a repetición sen cambios, a retirada ao perder a referencia
e o rexeitamento dunha segunda sincronización da mesma fonte.

Para probar o ciclo da etapa Sigüeiro–Santiago da Xunta, usa unha base
nas mesmas condicións e sen esa ruta:

```sh
make test-integration RUN=TestRouteSourcingXunta
```

As probas serven a ficha e o KMZ fixados do conxunto 0049 e a xanela MDT25
desde un servidor local. Comproban que un fallo do WCS non garda nada, a
publicación coa procedencia e os obxectivos de predición, a repetición sen
cambios, que un fallo da ficha conserva a ruta, a retirada cando o inventario
verificado omite a etapa, a reaparición co mesmo identificador e que cada
fonte e conxunto ten o seu propio bloqueo na orde `sync-routes`.
`make test-integration RUN=TestRouteSourcingLimit` comproba co catálogo real
que `--max-new` limita as altas de varios conxuntos, que a copia dunha etapa
nun conxunto posterior é un duplicado que non consome o límite e que unha
execución limitada non retira por ausencia.

As probas `TestLocationExperienceHTTP` executan a consulta dunha localización
coa API real, PostgreSQL/PostGIS e un dobre local de MeteoSIX. Comproban as
xanelas completas de 2, 4 e 6 horas ata o último instante da fixture, as
categorías, os indicadores e as ausencias de luz diúrna cando falla a fonte
solar, ademais da procedencia, caché, saturación e privacidade. As expectativas
saen da fixture e non do proxector de produción. Non chaman ao provedor real:

```sh
make test-integration RUN=TestLocationExperienceHTTP
```

A proba de privacidade da localización no navegador percorre nunha mesma
execución as páxinas xeradas en galego e castelán, en escritorio e nun ancho
estreito con tacto emulado, a través do Caddy fixado, a composición de
produción da API, fontes de nomes e de predición controladas e a base de datos
local. A proba de Go é o seu único punto de entrada: arrinca todo iso, un
receptor TLS propio en loopback para cada servidor externo que contactan as
páxinas (a cartografía do IGN e as ligazóns de atribución) e o proceso de
`web/tests/e2e/location-privacy.mjs`, que non é unha especificación de
Playwright nin entra en `test:e2e`. Dentro dese Chromium os nomes externos
só resolven ao receptor e calquera outro falla, polo que ningunha petición
chega a un servizo real. A proba esixe un informe completo dos catro
escenarios, contrasta as peticións que viu o navegador coas que recibiu o
receptor, as fontes, os rexistros e o almacenamento antes e despois, e falla
se falta un escenario ou un paso, se o proceso remata con erro ou se se
interrompe. Outra proba interrompe o proceso mentres arrinca Chromium e
durante un escenario e comproba que non queda ningún proceso do navegador.
Precisa a saída xerada (`make build`) e o Chromium que fixa Playwright, e
debe executarse en serie coas demais probas de base de datos e navegador:

```sh
make test-integration RUN=TestLocationExperiencePrivacyBrowser
```

É unha proba local e controlada: non demostra a configuración dun despregue,
o tráfico de produción nin a viabilidade do servizo real do IGN.

As probas que arrincan a API como proceso propio, `TestAPIBinary` e as de
navegador, xeran en cada arranque unha clave de sinatura de publicacións
desbotable e pásana só a ese proceso en `ROUTE_PUBLICATION_TOKEN_KEY`. Non
precisas definila para executalas, e unha clave exportada na túa sesión
nunca chega a eses procesos. `TestAPIBinary` e
`TestRouteExperienceEvaluationBinary` pásanlle tamén unha clave sintética en
`METEOSIX_API_KEY`, nunca a túa: a API esíxea para arrincar, pero
ningunha desas probas chama a MeteoSIX. O arnés de navegador xera en cada
arranque unha clave sintética nova para ese proceso, que substitúe tanto a
exportada na túa sesión como a que achegue un escenario; as súas probas
comproban só a súa pegada, nunca a clave, e tampouco chaman a MeteoSIX.

Cada paquete de integración ten un límite propio, `INTEGRATION_TIMEOUT`
(45 minutos por defecto), porque supera os 10 minutos que `go test` aplica
por defecto. O límite aplícase a cada paquete, non á suite: como os paquetes
se executan un tras outro, a suite completa leva máis. O 23 de novembro de
2026, `tests/integration` levou uns 63 minutos co PostGIS emulado, e a suite
completa uns 65. Polo tanto, o valor por defecto non abonda para a suite
completa. Unha proba bloqueada segue fallando nese límite, que se cambia cun
valor de duración de Go:

```sh
make test-integration INTEGRATION_TIMEOUT=90m
```

As probas HTTP da valoración dunha ruta percorren o enrutador xerado, a
composición de produción da API e o caso de uso real, con dobres controlados
só para a publicación da ruta e o avaliador da predición. Validan cada
resposta entregada contra o esquema do seu código no contrato e cobren os
resultados meteorolóxicos, os rexeitamentos antes de ler nada, a privacidade
de corpos e rexistros, e a cancelación e o prazo en cada etapa. Non precisan
PostgreSQL:

```sh
go test -race ./internal/routeexperience/publicapi/...
```

As probas de integración `TestRouteExperienceEvaluation` repiten esa
operación sen dobres: publican rutas reais, promoven unha execución WRF 1 km
propia do ano 2098 sobre os seus puntos e consultan o arquivo real a través
do enrutador xerado. Rexeitan comezar se esa execución xa existe, gardan e
restauran a execución promovida anterior e borran só as súas propias filas,
polo que non se executan en paralelo. As variantes `Binary` compilan a API e
arráncana como proceso propio: comproban que rexeita cada clave de sinatura
inválida antes de escoitar, que segue viva sen base de datos e que o token de
publicación se mantén entre reinicios coa mesma clave e cambia ao rotala.
As variantes `Races` confirman substitucións e retiradas reais, ou fan
caducar o permiso, entre as etapas da valoración: sempre se executan o
lector e o avaliador reais, e só se intercala a acción da proba antes deles.
As variantes `Boundaries` ocupan a única conexión dun pool real para probar
o prazo da petición, a cancelación do cliente e o límite propio de cinco
segundos, que esperan de verdade, e interrompen a petición en cada etapa:
unha cancelación non escribe nada nin rexistra nada, e un prazo esgotado
responde o 500 xenérico sen executar etapas posteriores. As probas de prazo
por etapa, tanto HTTP como de integración, provocan a expiración desde a
etapa elixida cun contexto controlado, sen esperar un temporizador real.
Comproban que a petición chegou viva a esa etapa e que non continuou o
traballo despois de expirar; a espera real consérvase nas probas do pool:

```sh
make test-integration RUN=TestRouteExperienceEvaluation
```

As probas `TestRouteExperienceDuration` publican rutas reais nas bandas de
latitude 7 a 10 da listaxe pública para comprobar a duración máxima do
provedor: o límite incluído en minutos editoriais, a intersección coa área,
o filtro antes da paxinación con rutas curtas e longas alternadas, o cursor
ligado a todos os filtros, a compatibilidade dos cursores anteriores e a
elixibilidade actual entre páxinas tras retiradas, caducidades e
substitucións:

```sh
make test-integration RUN=TestRouteExperienceDuration
```

Ese filtro tamén selecciona as probas `TestRouteExperienceDurationHTTP`, que
repiten os mesmos casos a través do enrutador xerado e do validador do
contrato sobre PostgreSQL real, nas bandas 11 a 14: `maxDurationMinutes`
incluído e con ceros á esquerda, a intersección coa área, páxinas de 2, 2 e
1 rutas, a continuación co mesmo máximo, o 400 xenérico ao cambiar calquera
filtro do cursor ou ao engadir un máximo a un cursor anterior, a
elixibilidade actual entre páxinas e o rexeitamento de valores mal escritos.
Para executalas soas:

```sh
make test-integration RUN=TestRouteExperienceDurationHTTP
```

`TestRouteExperienceCatalogueBrowserSmoke` prepara a proba real de navegador
do catálogo na banda 15, que ningunha outra proba usa. Antes de escribir
comproba co provedor real e coas revisións gardadas que a banda está baleira
e, se non o está, falla nomeando as rutas atopadas sen borrar nada. Despois
publica dúas rutas propias coas ferramentas editoriais e de publicación: unha
bilingüe de 220 minutos e outra só en galego de 250. Comproba a través do
enrutador de produción que a banda serve as dúas e que un máximo de 240
minutos só serve a de 220, e escribe nun ficheiro temporal un manifesto sen
segredos cos identificadores, a zona, as duracións e os nomes. Ao rematar,
tamén tras un fallo, elimina só esas rutas e as súas referencias de
predición e falla se queda algunha fila ou ruta na banda. Mentres as rutas
seguen publicadas, executa a proba de navegador `smoke` mediante
`node web/scripts/run-e2e.mjs --smoke-manifest <ruta>`, un camiño interno que
só arrinca ese escenario e nunca volve chamar a Go. Por iso precisa a saída
xerada (`make build`) e Chromium, e falla sen eles en vez de omitirse. Ten un
límite de cinco minutos: ao esgotalo interrompe o runner, que detén a API, o
proxy e o navegador; se non remata en 30 segundos mátao e informa de que a
limpeza deses procesos queda sen confirmar. Non se debe executar en paralelo
consigo mesma; executala soa é un diagnóstico focalizado:

```sh
make test-integration RUN=TestRouteExperienceCatalogueBrowserSmoke
```

`TestRouteExperienceDetailBrowserSmoke` prepara a proba real de navegador da
ficha de ruta na banda 16 e coa execución WRF 1 km de 2097-06-01T00:00Z, que
ningunha outra proba usa. Antes de escribir comproba que a banda non ten
revisións de ruta nin obxectivos de predición e que esa execución non ten
filas; se algo xa existe, falla nomeándoo sen borrar nada. Publica unha ruta
propia bilingüe e revisada de 220 minutos e, polo camiño das fontes abertas,
dúas rutas sincronizadas sintéticas: unha etapa da Xunta sen descrición, de
idioma non determinado e duración estimada de 720 minutos, e unha ruta de
OpenStreetMap con descrición galega, 120 minutos indicados e só data de
extracción. Garda nos puntos reais das tres
valores horarios de temperatura, vento e precipitación de 49 horas, coa
información solar de cada día como a garda a inxestión, e promove esa
execución despois de anotar a execución promovida anterior. Serve a API real
cun instante de consulta fixo (2097-06-01T05:30Z) e unha clave de sinatura
desbotable, xera as páxinas de rutas a través desa API e sérveas con Caddy, a
garda real e a API pública redirixida a esa mesma API. Comproba por HTTP real que a listaxe da banda, a ficha e a
valoración coinciden na publicación, a duración arredondada a catro horas, a
execución, a política e as 40 xanelas horarias esperadas (23 favorables e 17
desfavorables, derivadas dos valores e das horas solares fixas, sen copiar
as categorías da resposta), que as rutas sincronizadas serven exactamente a
súa procedencia, sen descrición nin revisión do acceso inventadas, cunha
valoración sobre a súa duración, e que Caddy serve
as fichas en galego e en castelán sen datos de predición nin valores privados
da fonte, e a API pública.
Despois escribe o manifesto da versión 1 cos valores públicos esperados, sen
clave nin identificadores internos, e mentres todo segue servido executa a
proba de navegador `detail-smoke` mediante
`node web/scripts/run-detail-e2e.mjs --smoke-manifest <ruta>`; esixe a liña
`Detail smoke browser run verified: detail-smoke 4 tests.`. Ao rematar, tamén tras un fallo, borra só as súas
filas, restaura a execución promovida anterior só se aínda apunta á súa e,
se outra execución a cambiou mentres tanto, falla informando do conflito sen
sobrescribila; finalmente falla se queda algunha fila súa ou da banda. A aceptación completa executa o binario de probas directamente: SIGINT ou
SIGTERM cancelan o contexto do propietario e este agarda polo peche do navegador
e pola limpeza antes de saír. O binario ten un límite duro de doce minutos,
separado dos dez minutos de traballo, para permitir o peche do navegador e das
filas propias. Ante unha interrupción externa o runner agarda ata 30 segundos; se precisa
forzar a parada do grupo de procesos, informa da limpeza non confirmada.
Unha saída abrupta do propietario tamén deixa a limpeza sen confirmar polo
runner e require consultar os seus diagnósticos. Non
se debe executar en paralelo con outras probas que modifiquen o arquivo de
predicións. Precisa a saída xerada (`make build`) e Chromium, e falla sen
eles en vez de omitirse. O límite de dez minutos cobre tamén o navegador: ao
esgotalo interrompe o runner e, se non remata en 30 segundos, mátao e informa
de que a limpeza dos seus procesos queda sen confirmar:

```sh
make test-integration RUN=TestRouteExperienceDetailBrowserSmoke
```

A serialización desa consulta no cliente TypeScript xerado próbase en
`web/tests/route-list-client.test.ts` cun `fetch` simulado, sen rede, dentro
de `npm --prefix web test`.

O catálogo web próbase en tres niveis. `web/tests/route-catalogue.test.ts`
cobre co cliente xerado simulado os estados de carga, baleiro, éxito e erro,
o reintento, a cancelación ao desmontar, o formato dos feitos, o idioma dos
nomes e o selector de duración máxima, incluídas as respostas obsoletas que
chegan fóra de orde. `web/tests/route-catalogue-pagination.test.ts` cobre
a carga automática, os cursores, a última páxina baleira, o reintento, as activacións
repetidas, foco e respostas obsoletas tras cambiar a duración. Ambas entran en
`npm --prefix web test`. Despois de `make check`, que xera a
web, `npm --prefix web run verify-static` comproba que as portadas, os
catálogos, as entradas de localizacións e as catro páxinas de confianza levan
os metadatos do seu idioma e o armazón exacto do sitio, cuxas dúas navegacións
son as únicas admitidas; que as portadas non prometen seguridade nin levan
feitos de rutas e que as carcasas do catálogo non conteñen feitos nin ligazóns
de rutas. Tamén comproba que `/localizacions/` leva o seu idioma, canónica,
alternativa, política de referente, explicación, metodoloxía e aviso
`<noscript>`, sen controis de consulta na saída xerada. A continuación
`web/scripts/verify-seo.mjs` revisa na portada, no catálogo de rutas, nas entradas de Localizacións e Observacións e nas páxinas de confianza o
título e a descrición únicos, a canónica, as alternativas `gl`, `es` e
`x-default`, o Open Graph básico sen imaxe, un único `h1` sen saltos de
encabezado e os datos `WebSite` só na portada; ademais, que `robots.txt`
permite rastrexar e nomea o sitemap, que `sitemap.xml` lista exactamente as
dezaseis páxinas de sección xeradas, que ningunha outra páxina HTML do
artefacto queda fóra desta revisión (agás `200.html` e `404.html`, as reservas
de cliente de Nuxt) e que non existe o manifesto `_nuxt/builds`.
Debe executarse despois de `make check`, porque esa orde executa as probas
antes da compilación final. As súas propias probas,
`web/scripts/verify-static.test.mjs` e `web/scripts/seo-rules.test.mjs`,
constrúen artefactos ou documentos temporais e entran en `npm --prefix web
test` co resto de `web/scripts/*.test.mjs`; non dependen dunha compilación
previa:

```sh
node --test web/scripts/verify-static.test.mjs web/scripts/seo-rules.test.mjs
```

### Auditoría Lighthouse

`npm --prefix web run audit:lighthouse` audita coa saída de `npm --prefix web
run build` a portada, as entradas de Rutas, Localizacións e Observacións e as
catro páxinas de confianza nos cinco idiomas publicados (`gl`, `es`, `en`,
`fr` e `de`), en móbil e escritorio. Imprime
as puntuacións de rendemento, accesibilidade, boas prácticas e SEO e, debaixo,
as auditorías con peso que deixaron unha categoría por baixo de 100. Serve
`web/.output/public` en loopback e usa o Chromium de Playwright. Reenvía `/api/`
a unha API de fixtures en loopback (`web/scripts/audit-fixture-api.mjs`) que
responde só ás peticións que esas páxinas fan ao cargar: dispoñibilidade, estado
da predición, o primeiro bloque de 100 rutas do catálogo, o inventario de estacións e o día
arquivado que Observacións precarga, coas súas horas e comparacións. Así o
catálogo, Observacións e o estado do servizo audítanse xa cargados, sen base de
datos nin provedor. Os mapas do catálogo e de Localizacións cargan ao hidratar
e piden a cartografía real do IGN, polo que esas páxinas precisan rede e o
arranque de MapLibre pesa no seu rendemento. `SAEFORA_AUDIT_API_ORIGIN` envía `/api/` a outra API, por
exemplo unha local. As puntuacións varían entre execucións, así que a auditoría
queda fóra de `make check` e só falla cando non pode executarse:

```sh
npm --prefix web run build
npm --prefix web run audit:lighthouse
```

A proba de navegador usa a saída xerada real tras un proxy da mesma
orixe e a API compilada:

```sh
make dev-db
make migrate
DATABASE_URL='postgres://saefora:development-only@127.0.0.1:55432/saefora?sslmode=disable' npm --prefix web run test:e2e
```

Playwright só descobre os ficheiros nomeados en `testMatch` de
`web/playwright.config.ts`: `web/tests/e2e/foundation.spec.ts` (entradas,
metadatos, carcasa sen JavaScript e API non dispoñible) e
`web/tests/e2e/route-catalogue.spec.ts` (o catálogo interactivo),
`web/tests/e2e/route-catalogue-map.spec.ts` (o mapa do catálogo),
`web/tests/e2e/route-catalogue-smoke.spec.ts` (a proba real do catálogo),
`web/tests/e2e/route-detail.spec.ts` (a ficha de ruta),
`web/tests/e2e/route-detail-states.spec.ts` (os estados da ficha),
`web/tests/e2e/route-detail-navigation.spec.ts` (datas e navegación),
`web/tests/e2e/route-detail-refresh.spec.ts` (actualización e metodoloxía),
`web/tests/e2e/route-detail-map.spec.ts` (o mapa da ficha) e
`web/tests/e2e/route-detail-smoke.spec.ts` (a proba real da ficha),
`web/tests/e2e/trust-and-methodology.spec.ts` (as páxinas de confianza),
`web/tests/e2e/visual-system.spec.ts` (enlace para saltar ao contido, fontes
propias e temas claro e escuro) e `web/tests/e2e/locales.spec.ts` (nos cinco
idiomas: seccións con Axe nos dous temas a 320 px e 640 px, cambio de idioma
por teclado conservando consulta e fragmento, e sen JavaScript). Os demais módulos dese
directorio pertencen a outros harnesses. Cada proba leva a etiqueta do seu
escenario (`@ready`, `@unavailable`, `@smoke`, `@detail-ready` ou `@detail-smoke`) e a configuración
selecciona as do escenario en curso antes de executalas, polo que ningunha
aparece como omitida.

Sen argumentos, `test:e2e` é unha execución completa: cada escenario escribe
un informe JSON de Playwright, sen reintentos, e o runner compárao co
inventario explícito de identidades de `web/scripts/e2e-execution.mjs`
(proxecto, ficheiro, bloques e título). Unha proba que falte, sobre, se repita,
se omita, falle, se interrompa, esgote o tempo ou precise un reintento fai
fallar a execución, igual que un escenario sen probas; a mensaxe nomea o
escenario e as probas. Despois dos escenarios `ready` e `unavailable`
executa o escenario determinista da ficha, `detail-ready`, co runner da
ficha descrito máis abaixo, e o escenario `location`, co runner de
localización tamén descrito máis abaixo, que debe executar todas as probas
do seu inventario. Despois, por orde, a execución completa lanza
unha soa vez
`go test -v -run '^TestRouteExperienceCatalogueBrowserSmoke$' ./tests/integration/`,
que publica as rutas propias e executa a proba real `smoke`, e unha soa vez
`go test -c -tags=integration` para compilar un binario temporal e executalo
directamente con `-test.run=^TestRouteExperienceDetailBrowserSmoke$`,
que executa a proba real `detail-smoke`, e por último compila do mesmo xeito
`./internal/platform/app` e executa directamente
`-test.run=^TestLocationExperienceBrowserSmoke$`, que executa a proba real
`location-smoke`. De cada un esixe, xa rematada a súa limpeza, un único
`--- PASS` dese test e a súa liña verificada,
`Smoke browser run verified: smoke 2 tests.`,
`Detail smoke browser run verified: detail-smoke 4 tests.` ou
`Location smoke browser run verified: location-smoke 4 tests.`, polo que un
test omitido ou inexistente non pasa; para `location-smoke` o número debe ser
ademais o tamaño do seu inventario, catro. Calquera fallo detén a execución
antes do paso seguinte. Ao rematar imprime `Full browser run verified:` co
número de probas de cada escenario, incluídos `detail-ready`, `location`,
`smoke`, `detail-smoke` e `location-smoke`. Engadir, renomear ou retirar unha proba de navegador obriga a
actualizar ese inventario no mesmo cambio. Interromper o comando (Ctrl+C ou
SIGTERM) detén o proceso en curso e os procesos xestionados antes de saír con
erro.

Os argumentos tras `--` pásanse a Playwright e converten a execución nunha
execución focalizada, que nunca conta como aceptación completa:

```sh
npm --prefix web run test:e2e -- --grep duration
```

Cada escenario acepta entón calquera subconxunto de probas coñecidas que
pasen, incluído ningún, pero a execución falla se os filtros non executan
ningunha proba en total. Os filtros tamén se aplican a `detail-ready` e a
`location`, polo que unha execución focalizada pode limitarse á ficha (por
exemplo `npm --prefix web run test:e2e -- tests/e2e/route-detail.spec.ts`) ou
á localización (por exemplo `-- --grep 'es:'`). Como `location` rexeita as
opcións que substitúen a súa configuración, informe, reintentos ou límites
(`--config`, `--reporter`, `--retries`, `--repeat-each`, `--timeout`, entre
outras), pásalle a `test:e2e` só filtros. Unha
execución focalizada non lanza ningunha proba real de Go. Remata con `Focused browser run:` e a advertencia de
que non é a aceptación completa. Non pases `--reporter`: o runner precisa o
seu informe JSON e falla se non o atopa.

A ficha de ruta ten o seu propio runner, `web/scripts/run-detail-e2e.mjs`,
con dous escenarios. `detail-ready` usa o arnés da ficha: unha API de proba
que só responde á xeración e á comprobación de dispoñibilidade da garda,
unha xeración real e Caddy. Unha vez xeradas as páxinas, as probas de
navegador responden elas mesmas á API pública, e calquera outra petición que
chegue á API de proba fai fallar a execución. `detail-smoke` só se executa
mediante `--smoke-manifest <ruta absoluta>`, o camiño interno do seu
propietario en Go, e só ese escenario acepta `E2E_DETAIL_SMOKE_MANIFEST`.
Valida antes de abrir o navegador a versión 1 do
manifesto, que non leve campos descoñecidos, a orixe http de loopback que
serve a publicación, os feitos da ruta, a duración arredondada, a execución,
a consulta e as xanelas cronolóxicas en dous días de Europe/Madrid. Non
acepta argumentos de Playwright nin arrinca outra API, arnés ou proba de Go.
Os dous escenarios comparan o seu informe co inventario de
`web/scripts/e2e-execution.mjs`. Mentres ese inventario non rexistre probas
dun escenario, o runner falla antes de arrincar nada en vez de declarar unha
aceptación sen probas. `detail-smoke` rexistra exactamente catro probas en
escritorio: por idioma, unha da ruta manual e outra das sincronizadas.
`test:e2e` executa `detail-ready` e o
propietario de `detail-smoke`; para executar só a ficha, despois de
`make build` e sen ningunha outra xeración en curso:

```sh
node web/scripts/run-detail-e2e.mjs
```

Remata con `Detail browser run verified: detail-ready 144 tests.`. Os
argumentos pásanse directamente a Playwright (por exemplo
`node web/scripts/run-detail-e2e.mjs --grep catalogue`) e converten a
execución nunha execución focalizada, que nunca conta como aceptación.

A páxina de localización ten o seu propio runner,
`web/scripts/run-location-e2e.mjs`, que non precisa base de datos, API, Go
nin xerador. Precisa Chromium (`make bootstrap`) e a saída xerada xa
existente en `web/.output/public` (`make build`); non compila nada ao
arrincar. Pódese executar desde calquera directorio:

```sh
node web/scripts/run-location-e2e.mjs
```

Un servidor estático propio en loopback serve esa saída despois de comprobar
que `/localizacions/` e `/es/localizaciones/` responden, e rexeita e rexistra
calquera petición á API que escape dos fixtures do navegador; o runner falla
se houbo algunha. Ten 5 000 ms para estar listo e outros 5 000 ms para
pecharse; Playwright usa `web/playwright.location.config.ts`, un único
proxecto Chromium sen reintentos nin service workers, con 30 000 ms por
proba e 180 000 ms para todo o paso. Cada proba fixa o reloxo do navegador
en `2026-10-21T07:00:00Z` (09:00 en Europe/Madrid), responde a API desde
guións ordenados de `web/tests/support/location-fixtures.ts` e só serve o
estilo de mapa configurado, cun fondo local para o MapLibre real; calquera
outra petición externa abórtase e fai fallar a proba. Polo tanto non proba
teselas, relevo, a dispoñibilidade real do IGN, outros navegadores nin
dispositivos táctiles físicos (os 375 px son emulados).

O inventario explícito, en
`web/tests/support/location-browser-inventory.mjs`, é a lista obrigatoria:
unha execución completa debe executar e pasar unha vez cada identidade
rexistrada, sen ningunha omitida, duplicada ou allea, e remata con
`Location browser run verified: location N tests.`, onde N é o tamaño do
inventario. Agora ten sesenta e dúas identidades: oito dos percorridos de
conexión e confirmación (galego e castelán en `desktop`, 1280 px, e `375 px`),
seis de condicións e dispoñibilidade, tres de calendario local, catro de
substitución e actualización, cinco de ligazóns e navegación, seis de
teclado, Axe e HTML sen JavaScript, catro do percorrido esencial por nome,
catro das súas alternativas e fallos, catro da propiedade das súas peticións,
catro do percorrido esencial do mapa, oito das súas transicións e fallos, dúas
do foco do teclado no mapa e catro da consulta por nome só co teclado co mapa non dispoñible, coa
distribución descrita máis abaixo.
`web/tests/e2e/location-fixtures.spec.ts` proba a conexión dos fixtures
(`gl: /localizacions/ confirms a scripted coordinate and loads only local cartography`
e o seu equivalente `es: /es/localizaciones/`).
`web/tests/e2e/location-coordinate.spec.ts` proba o percorrido esencial C1
(`C1 gl: /localizacions/ consults a confirmed coordinate for 2, 4 and 6 hours and its days without the map`
e o seu equivalente `C1 es: /es/localizaciones/`): sen ningunha petición
antes de confirmar, introduce decimais con coma e con punto, confirma, ve o
punto e a carga antes de liberar a resposta retida, cambia a 4 e 6 horas
conservando o día escollido mentres ten xanelas e volvendo ao primeiro
cando o perde, comproba filas, horas con desprazamento UTC, o fragmento
`#lat=…&lon=…&durationHours=…&date=…` (unha entrada nova só ao confirmar),
abre as condicións dunha xanela e a metodoloxía, e non usa o mapa, que
carga sobre un estilo en branco.
`web/tests/e2e/location-availability.spec.ts` engade seis casos independentes:
S1 (galego, desktop) conserva as catro categorías dunha execución antiga e
parcial, as ausencias e coordenadas seleccionada, consultada e efectivas;
comproba detalles independentes, sen limitantes inventados, e o seu peche ao
cambiar día ou duración, así como os límites da política, acceso e neve.
S2 (castelán, 375 px) mantén as xanelas cando ningunha é favorable.
S3 (galego, 375 px) distingue a falta dunha execución utilizable; S4 (castelán,
desktop), o horizonte esgotado. Ambos conservan punto e duración e permiten
actualizar. S5 (galego, desktop) recupera xanelas reducindo unha duración que
non cabe no horizonte. S6 (castelán, 375 px) distingue fallo temporal e servizo
ocupado e recupera o resultado mediante reintento explícito. Cada caso deixa o
mapa sen usar e mantén a comprobación estrita de peticións e erros.
`web/tests/e2e/location-calendar.spec.ts` fixa o reloxo do navegador antes de
navegar e usa un fuso horario do navegador distinto de Europe/Madrid, para
probar que días, orde e desprazamentos dependen só da hora de Madrid. T1
(galego, 375 px) agrupa xanelas arredor da medianoite local e nomea a data
final dunha xanela que remata ao día seguinte; T2 (castelán, desktop) mantén
como dous instantes distintos, con UTC+02:00 e UTC+01:00, a hora repetida do
25/10/2026; T3 (galego, desktop) omite a hora inexistente do 29/3/2026 sen
inventala. Cada caso comproba tamén os instantes UTC das súas horas.
`web/tests/e2e/location-concurrency.spec.ts` retén respostas para observar a
carga antes de liberalas e o resultado final despois de que se resolva a
consulta substituída. R1 (galego, desktop) confirma o punto B mentres A está
pendente e a resposta tardía de A non substitúe B; R2 (castelán, 375 px) fai
fallar B e reinténtao sen que o tempo de A apareza baixo B; R3 (galego,
375 px) rexeita a resposta da duración anterior; R4 (castelán, desktop)
conserva o resultado previo e a súa hora de consulta durante unha
actualización e tras o seu fallo temporal, non admite unha segunda
actualización pendente, substitúeo ao reintentar ou actualizar con éxito,
mesmo sen xanelas, e cede ante un punto novo confirmado. A páxina cancela a
petición substituída, polo que o navegador pode non entregar a súa resposta:
cada caso espera esa cancelación pola petición concreta, e as respostas
tardías ao propietario da consulta seguen probadas nas probas de compoñentes.
`web/tests/e2e/location-navigation.spec.ts` proba ligazóns e historial. N1
(galego, desktop) abre unha ligazón directa co seu día e copia a ligazón do
día amosado; o portapapeis substitúese por un controlado pola proba, que
despois rexeita a escritura para comprobar o campo de copia manual. N2
(castelán, 375 px) comproba que confirmar engade unha entrada, que día e
duración a substitúen, que Atrás e Adiante piden de novo a valoración e que
a entrada sen selección non recupera nada, nin sequera unha resposta
pendente cancelada. N3 (galego, 375 px) non fai ningunha petición con
coordenadas ausentes ou non válidas e explica e repara unha duración e unha
data non válidas sen engadir entradas. N4 (castelán, desktop) volve ao
primeiro día cando o da ligazón non ten xanelas e non inventa data cando
non hai ningunha. N5 (castelán, desktop) comproba que a navegación de
seccións conserva o idioma sen levar a selección, as ligazóns canónica e
`hreflang` e que a entrada principal segue levando ao catálogo de rutas,
lida como HTML estático para non abrir páxinas de rutas.
`web/tests/e2e/location-accessibility.spec.ts` proba K1 nos dous idiomas e
anchos: só co teclado, nun percorrido de tabulación limitado, chega á
latitude, confirma baleiro e comproba o aviso, o erro do campo e o foco nel;
escribe o punto, confirma e mantén o foco no botón durante a carga e co
resultado; escolle o segundo día por escritura anticipada no selector, abre
as condicións dunha xanela e a metodoloxía, e actualiza cun fallo temporal
que conserva o resultado anterior e o foco antes de reintentar. Comproba o
texto das rexións `status` e que a categoría se le como texto. Axe analiza a
entrada, o erro de validación e o resultado coas divulgacións abertas coas
etiquetas WCAG 2.0/2.1/2.2 A e AA, axunta o informe completo e non admite
ningunha infracción. H1 (galego, desktop) e H2 (castelán, 375 px) abren a
páxina nun contexto propio coa execución de JavaScript desactivada antes de
crear a páxina: comproban idioma, encabezado, navegación de seccións,
metodoloxía e o texto do aviso que pide JavaScript, sen ningún control de
consulta nin petición á API ou a outra orixe; os únicos erros de carga
permitidos son os scripts `/_nuxt/*.js` bloqueados. Chromium emulado
mantén o contido de `<noscript>` como texto sen renderizar, así que se
proba o texto servido, non a súa presentación. Son comprobacións
automáticas en Chromium emulado: non substitúen unha revisión manual con
lector de pantalla nin certifican a conformidade WCAG.
`web/tests/e2e/location-search.spec.ts` proba o percorrido esencial Q1 por
nome
(`Q1 gl: /localizacions/ searches a name on submission, resolves the chosen result and consults it only after confirmation`
e o seu equivalente `Q1 es: /es/localizaciones/`) nos dous idiomas e
anchos: comproba o aviso de tratamento e as ligazóns de atribución de
CartoCiudad e do NGBE antes de ningunha petición, escribe o nome sen que se
envíe nada, busca só ao enviar (co botón en `desktop` e con Intro a
`375 px`), ve a carga antes de liberar a resposta retida e os resultados de
poboación e de entidade xeográfica sen ningún escollido; escolle o segundo,
que se resolve pola súa fonte e identificador exactos baixo unha resposta
retida sen encher antes as coordenadas, revisa o nome, o concello actual e o
aviso do punto representativo, e só consulta o tempo ao confirmar as
coordenadas preparadas, coa súa procedencia e o fragmento do punto. O foco
segue no control usado, e ningunha URL leva o nome nin se pide
xeolocalización nin mapa. As respostas son guións do navegador: que o
servidor admita só as clases permitidas do NGBE e protexa a privacidade
próbano as probas de `internal/locationexperience/search` e
`ngbeclassification` e as de privacidade da API, non esta spec.
`web/tests/e2e/location-search-failures.spec.ts` proba as alternativas e os
fallos da busca por nome nun idioma e ancho por caso: Q2 (galego, `desktop`)
distingue dez resultados co mesmo nome polo tipo, a fonte e o concello, sen
ningún escollido, cos avisos de lista limitada e de busca incompleta, e
refina só ao escribir e enviar outro texto, cun identificador NGBE que
conserva os ceros á esquerda; Q3 (castelán, `375 px`) diferencia a busca
baleira completa da incompleta e mantén dispoñibles a busca e a consulta por
coordenadas; Q4 (galego, `375 px`) recupera unha busca ocupada e outra sen
fontes só con «Buscar de novo» ou un novo envío, mentres escribir non
reintenta nin consulta e o tempo confirmado, a duración e o día seguen
iguais; Q5 (castelán, `desktop`) mostra que un resultado xa non dispoñible
non inventa coordenadas e que un fallo da fonte se reintenta antes de
preparar o punto, sen tocar o tempo nin as coordenadas anteriores ata o
éxito. As negativas son respostas guionizadas da API: a súa admisión e o
comportamento dos provedores seguen probándoos as probas do servidor
citadas.
`web/tests/e2e/location-name-concurrency.spec.ts` proba quen manda nas
peticións por nome, con respostas retidas que serían éxitos tardíos: Q6
(galego, `desktop`) mostra que escribir revoga a busca A pendente e que a
súa resposta tardía non substitúe a busca B; Q7 (castelán, `375 px`) mostra
que escoller B substitúe a resolución pendente de A e que só B prepara o
punto, sen consultar o tempo; Q8 (galego, `375 px`) mostra que editar unha
coordenada retira a resolución pendente sen que a resposta tardía sobrescriba
os campos e que só se consulta o punto editado ao confirmalo; Q9 (castelán,
`desktop`) mostra que editar o texto da busca retira a escolla, a resolución
pendente e a asociación co nome, conservando os campos preparados e o tempo
confirmado. A páxina cancela cada petición substituída, que se declara
abortada pola súa identidade; as regresións de liquidacións tardías en
memoria seguen nas probas dos composables e compoñentes.
`web/tests/e2e/location-map.spec.ts` proba o percorrido esencial M1 do mapa
(`M1 gl: /localizacions/ prepares a point on the map loaded on opening and consults it only after confirmation`
e o seu equivalente `M1 es: /es/localizaciones/`) nos dous idiomas e anchos:
le o aviso da conexión co IGN, a explicación da preparación, a lenda das
dúas marcas e o crédito coas súas ligazóns protexidas; espera, sen premer
nada, o MapLibre real cargado ao abrir sobre
Galicia, sen marcas e cos seus controis localizados; preme (`desktop`) ou
toca (`375 px`) o lenzo no píxel de Santiago de Compostela e comproba que
só se enchen os campos de coordenadas e aparece a marca pendente, cadrada e
descontinua, nese píxel, sen confirmar, consultar nin mover o foco aos
campos; ao confirmar, a valoración leva exactamente os valores dos campos e
a marca confirmada, circular, queda soa no centro do mapa. O punto esperado
calcúlase á parte, coa vista inicial revisada e a proxección de
`web/tests/support/location-map-input.ts`, e admítese un píxel CSS de
diferenza polo arredondamento da posición do rato ou do dedo. Só se pide
unha vez o estilo local, sen xeolocalización nin outras orixes, e cada
proba axunta capturas das dúas marcas e da páxina. O estilo é un fondo
local: proba a selección e as marcas, non teselas, relevo nin o IGN real, e
o toque é emulado.
`web/tests/e2e/location-map-transitions.spec.ts` proba o mapa activo nas
transicións: M2 (galego, `desktop`) mostra que cada punto confirmado, tamén
ao abrilo con Atrás e Adiante, volve centrar o mesmo mapa, que a entrada sen
punto mostra Galicia e que cambiar a duración ou o día conserva a vista
arrastrada; M3 (galego, `375 px`) mostra que só un borrador válido, escrito
ou resolto dun nome, move a marca pendente sen mover a vista nin consultar,
e que un borrador igual ao punto confirmado deixa unha soa marca; M4
(castelán, `desktop`) arrastra co rato, usa o control de zoom e fai dobre
clic, e comproba que cambia a vista sen preparar nin consultar nada e que a
roda segue desprazando a páxina; M5 (castelán, `375 px`) move e achega o
mapa con dous dedos sen preparar nada, e mostra que un toque retira a
resolución pendente dun nome e prepara o punto tocado, que a resposta tardía
non substitúe. A vista non se le do mapa: dedúcese de onde aparecen as dúas
marcas, e despois de cada xesto espérase máis ca os 500 ms da selección.
`web/tests/e2e/location-map-failures.spec.ts` proba as negativas e os fallos
do mapa: M6 (galego, `desktop`) prepara no mapa un punto de fóra de Galicia,
e a negativa mostra ese mesmo punto, sen trasladalo nin conservar o tempo
anterior, ata corrixilo; M7 (castelán, `375 px`) distingue a comprobación
non dispoñible, que conserva o punto e a duración e se reintenta; M8
(galego, `375 px`) fai fallar o estilo cun 500 e comproba que os borradores
e a consulta seguen funcionando e que o mapa só se reintenta ao pedilo,
sobre o último punto confirmado; M9 (castelán, `desktop`) perde o contexto
WebGL do lenzo real coa extensión `WEBGL_lose_context` e comproba que se
retira o mapa, que o foco só volve ao control se estaba dentro e que os
borradores, o tempo e a confirmación seguen dispoñibles. As negativas son
respostas guionizadas, cuxa admisión xeográfica proba o servidor, e os dous
dedos son entrada táctil emulada de Chromium.
`web/tests/e2e/location-map-focus.spec.ts` proba M10 (galego, `desktop`, e
castelán, `375 px`): desde o título do mapa pasa co tabulador ao lenzo e
comproba que a franxa de píxeles arredor do mapa cambia mentres o lenzo ten o
foco do teclado e volve ao estado inicial ao saír con Maiús+Tab; o anel
queda dentro da xanela e contrasta polo menos 3:1 co fondo. Arrastrar o
mapa co rato tamén lle dá o foco ao lenzo, pero non debuxa o anel.
`web/tests/e2e/location-name-accessibility.spec.ts` proba K2 nos dous idiomas
e anchos: a consulta por nome só co teclado mentres o mapa non está
dispoñible. Pide o mapa desde o seu control, que falla co 500 do estilo, e
comproba o aviso e que o foco segue no control; volve ao campo do nome,
escribe sen que se envíe nada e envía con Intro unha busca que a API rexeita
por ocupada; reinténtaa co seu botón, que anuncia a carga e conserva o foco;
chega aos resultados sen que o foco escolla ningún, escolle o segundo coa
frecha e a súa resolución falla; reinténtaa co botón seguinte, que prepara
as coordenadas sen consultar, e só o botón de confirmación pide o tempo. En
cada paso comproba o texto da rexión `status` e o control enfocado. Axe
analiza o erro da busca, os resultados, o erro da resolución e o punto
revisado coas etiquetas WCAG 2.0/2.1/2.2 A e AA, axunta cada informe e non
admite ningunha infracción. O mapa non se reintenta só e o estilo pídese
unha única vez. As negativas son respostas guionizadas, e estas
comprobacións automáticas en Chromium emulado non substitúen unha revisión
manual con lector de pantalla nin certifican a conformidade WCAG.
A execución completa remata con
`Location browser run verified: location 62 tests.`. Cada proba de
localización que se engada rexístrase nese inventario no mesmo cambio e pasa
a ser obrigatoria. Os argumentos pásanse a
Playwright como filtros (por exemplo
`node web/scripts/run-location-e2e.mjs --grep 'gl'`) e converten a execución
nunha execución focalizada, que debe executar polo menos unha proba coñecida
e nunca conta como aceptación. Interromper o comando detén o navegador e o
servidor e borra o informe temporal. `test:e2e` executa este mesmo paso,
coa súa mesma saída xerada, despois de `detail-ready`.

A proba real da localización, `TestLocationExperienceBrowserSmoke` (con
etiqueta `integration` en `internal/platform/app`), leva Chromium pola API e
a base de datos reais en vez de por guións. O seu propietario Go compón as
dependencias de produción sobre PostgreSQL/PostGIS con fontes meteorolóxicas
e de nomes controladas, serve a API e as páxinas xeradas tras Caddy, reserva
en exclusiva unha execución propia e escribe dous ficheiros temporais: o
manifesto público coas expectativas revisadas (día, xanelas de 2, 4 e 6 horas
coas súas categorías, execución, política e coordenadas escollida,
normalizada e efectiva de cada variable), e o ficheiro de control, só
lexible polo seu dono (0600), coa orixe e o token dunha canle local de
control. Despois executa `web/scripts/run-location-smoke-e2e.mjs`, que
valida os dous ficheiros e as dúas páxinas e corre
`web/playwright.location-smoke.config.ts` cun só traballador, sen reintentos,
90 segundos por proba e oito minutos en total. O inventario
`web/tests/support/location-smoke-inventory.mjs` rexistra hoxe catro
percorridos, en galego e en castelán a 1280 px e só co teclado. Os dous L1 de
`web/tests/e2e/location-smoke-coordinate.spec.ts` escriben un punto fóra da
grella. Os dous L2 de `web/tests/e2e/location-smoke-name.spec.ts` envían co
Intro a busca do manifesto tras o aviso de privacidade e unha pausa de 1,1 s
sen peticións mentres o texto segue sen enviar, escollen coas frechas
o resultado NGBE explícito, que non é o primeiro, revisan o punto preparado e
só entón o consultan co seu botón; os clientes reais de CartoCiudad e do NGBE
reciben respostas controladas. Desde aí, todos consultan 2 horas, escollen o
día completo do manifesto, cambian a 4 e 6 horas e Actualizan, comparando as
xanelas, as categorías e a procedencia visibles co manifesto. Cada fase
avísase á canle de control, e o propietario comproba que a cela se enche unha
soa vez, que as demais consultas reutilizan a caché sen novas peticións á
fonte e que as fontes de nomes reciben só a busca e a resolución do percorrido
antes da primeira consulta. O propietario verifica as filas e os puntos
efectivos da caché e comproba que o texto gardado, os diagnósticos e as
peticións ás fontes non levan datos de proba fóra do destino permitido.
No L1 galego, despois de Actualizar, o
propietario borra a xeración propia da cela e fai fallar a fonte numérica,
de modo que unha segunda Actualización non pode servirse da caché: a API
real responde o seu fallo temporal seguro tras os tres intentos á fonte, sen
gardar nada, e a páxina conserva o resultado anterior co seu aviso, a hora de
consulta, o día, a duración, as xanelas e o foco. Coa fonte restaurada,
Reintentar volve encher a cela cunha consulta nova. Fan fallar a proba
calquera petición a outra orixe ou á API fóra da busca, a resolución e a
avaliación, unha chamada á xeolocalización, unha resposta da API sen
`Cache-Control: no-store`, un erro HTTP ou de consola, unha fase desordenada ou sen consumir e unha
execución que non remate con `Location smoke browser run verified: location-smoke 4 tests.`.
Ao rematar, tamén tras un fallo, restaura a base de datos. Precisa a saída
xerada (`make build`), a base de datos local e Chromium, non se omite sen
eles e non debe executarse en paralelo con outras probas que usen a base de
datos. A execución completa de `test:e2e` lánzaa unha vez ao final, como se
describe arriba; as execucións focalizadas non a lanzan. Para executala soa:

```sh
make test-integration RUN='^TestLocationExperienceBrowserSmoke$' INTEGRATION_TIMEOUT=90m
```

Cada caso das cinco specs da ficha execútase en galego e castelán, a 1280 e
a 320 px de ancho. Cada proba recibe o fixture de
`web/tests/support/detail-fixtures.ts`, instalado antes de navegar: responde
cada petición da API do navegador desde guións ordenados (a lista por
consulta exacta e a valoración por ruta), aborta e fai fallar calquera outra
e só libera as respostas retidas explicitamente. Só tolera as respostas e
cancelacións que unha proba provoca, pola súa URL exacta. As respostas, coa
forma do contrato público, están en `web/tests/support/detail-evaluations.ts`,
e `web/tests/detail-fixtures.test.ts` proba o fixture sen navegador dentro de
`npm --prefix web test`. En `route-detail.spec.ts`, os casos comproban que a
ligazón do catálogo e o URL directo abren a mesma ruta cos mesmos feitos;
que sen JavaScript a páxina xerada ten feitos, metodoloxía, idioma,
`canonical` e `hreflang` sen consulta nin datos de predición, e que o texto
só en galego vai marcado como galego na interface castelá tanto sen
JavaScript como tras hidratar; que os feitos
seguen visibles mentres a valoración carga; que as catro categorías se
amosan separadas e en orde cronolóxica, coa condición limitante só cando a
resposta a trae e os catro indicadores en orde fixa; e que as condicións se
abren con Intro e Espazo sen mover o foco nin consultar de novo, coa neve á
parte, e se pechan ao cambiar de día. `route-detail-states.spec.ts` comproba
as valoracións sen execución promovida, sen horizonte e cun horizonte máis curto ca ruta;
unha ruta de máis de 12 horas redondeadas, que conserva os seus feitos e as
dúas duracións sen valorar unha xanela máis curta; o fallo temporal da
valoración e o fallo da consulta inicial, cos seus reintentos por teclado e
o foco resultante; que sen ningunha xanela favorable se amosan todas; unha
execución antiga e parcial co seu aviso, a súa consulta e as ausencias; unha
ruta retirada despois da xeración, xenérica e sen estado editorial; a
páxina xenérica dunha ruta non publicada; e que saír ao catálogo cancela a
consulta pendente sen que a súa resposta tardía chegue á páxina. `route-detail-navigation.spec.ts` comproba que os días se agrupan
en Europe/Madrid, que unha xanela que cruza a medianoite nomea a data final,
que as dúas 02:00 do cambio de hora de outono quedan separadas polo seu
desprazamento UTC e que o cambio de día por teclado mantén o foco, substitúe
a entrada do historial e non consulta de novo; o día válido dunha ligazón, o
día caducado ou mal formado substituído polo primeiro día cunha explicación,
e o día dunha ligazón sen xanelas; que Atrás e a ligazón visible restauran o
catálogo filtrado na terceira páxina da táboa, co desprazamento e o foco na
ruta aberta. A paxinación local non volve pedir a lista. Unha ligazón
compartida e unha recarga descargan todas as páxinas da API. Unha ficha aberta directamente
volve ao catálogo inicial do seu idioma. `route-detail-refresh.spec.ts`
comproba que, mentres unha actualización por teclado está retida, segue
amosándose a consulta anterior, o control queda desactivado sen crear outra
consulta e despois cambian a consulta e a execución, sen consultar de novo
tras unha hora de reloxo simulado; que unha actualización fallida conserva o
día, as condicións abertas, a metodoloxía e a execución explicada e ofrece
reintentar; que unha nova publicación substitúe xuntos os feitos, o título e
as xanelas e anúnciase; que unha retirada elimina feitos e resultados e leva
o foco ao estado da ruta, salvo que a persoa o movese antes; que a
metodoloxía se abre por teclado coa política aplicada, os seus límites, a
fonte, a execución, a regra de todos os puntos e toda a xanela e as
limitacións, sen desbordar a páxina a 320 px; e que a resposta tardía dunha
actualización abandonada ao saír ao catálogo non chega á páxina.
`route-detail-map.spec.ts` usa o MapLibre real coa URL de estilo do IGN que
levan as páxinas xeradas; `web/tests/support/detail-map-fixtures.ts`
responde ese estilo cun fondo sen fontes de teselas, polo que non hai
teselas canceladas nin erros de relevo que tolerar, e calquera outra
petición externa fai fallar a proba. Como os mapas cargan ao abrir, os
fixtures do catálogo e da ficha responden ese estilo cun fondo en branco en
todas as probas e só admiten como fallo de rede previsto que o navegador
abandone (`net::ERR_ABORTED`) un pedido aos servidores de cartografía do IGN
ao saír da páxina. Comproba que o mapa pide o estilo unha
soa vez ao abrir, sen botón previo, e debuxa o trazado completo co crédito do
IGN xunto aos datos da ruta, en dúas columnas a 1280 px e nunha a 320 px; compara a extensión dos píxeles do trazado antes
e despois de achegar co teclado para comprobar que cambia a escala. Comproba
tamén que se pode saír co teclado e que a roda despraza a páxina, sen
xeolocalización, sen desbordamento a 320 px e sen que o identificador nin o
token da ruta aparezan nos URL nin no `Referer`; que un estilo fallido deixa usables os feitos, o día, as
condicións, a metodoloxía e a actualización e que o reintento por teclado
debuxa o trazado; que saír ao catálogo retira o mapa da ruta, deixando só o
do catálogo, sen engadir workers; e
que unha actualización da mesma publicación conserva o mapa, mentres que
unha publicación nova o retira e carga outro co seu propio trazado.
A eliminación interna do mapa ao desmontalo próbase en
`web/tests/route-detail-map.test.ts`. A maioría
dos casos pasa Axe no estado que proba, e todos fallan con calquera erro de
consola, de páxina ou de rede non previsto.

Límites da aceptación da ficha: só se executa en Chromium, a 1280 e a 320 px,
sen outros motores, lectores de pantalla nin ampliación do navegador. O mapa
usa sempre recursos deterministas e a proba real da ficha responde o seu
estilo cun fondo en branco; a
cartografía oficial do IGN só se proba coa proba opcional fóra do gate
descrita máis abaixo. Axe cobre unha parte de WCAG, polo que estas probas
non substitúen a revisión manual de teclado en galego e castelán nin unha
avaliación completa WCAG.

No escenario dispoñible, `route-catalogue.spec.ts` responde as páxinas da
lista desde `web/tests/support/catalogue-fixtures.ts`, polo que non precisa
rutas sementadas. Cada proba recibe o seu propio fixture, instalado antes de
navegar: cada petición da lista debe coincidir exactamente coa seguinte
consulta prevista (filtros, límite de 100 rutas e cursor) e calquera outra se
aborta e fai fallar a proba. As respostas retidas só se liberan
explicitamente, sen esperas temporizadas, e o fixture libéraas e retira as
súas rutas ao rematar cada proba. Nos dous idiomas comproba a carga e o
catálogo baleiro; as filas da táboa, os metadatos de idioma, a consulta inicial de
toda Galicia e que a duración é o único filtro de tempo, coas opcións calquera, 2, 4, 6
e 8 horas; a orde do teclado a través do mapa; o reintento dunha
primeira páxina fallida, tamén cunha duración aplicada que se conserva; o
cambio de duración co teclado, que conserva o foco e volve á primeira páxina
sen cursor tamén despois de engadir páxinas; a carga automática cunha
soa petición por páxina, o reintento do mesmo cursor, o foco na primeira ruta
nova só se o control aínda o tiña e na mensaxe final; que unha primeira
páxina ou unha continuación obsoleta, abortada ao cambiar a duración, non
cambia filas, estado nin foco; e que abandonar a páxina cara ao outro
idioma cunha petición pendente non afecta á nova. Axe analiza os estados de
éxito, baleiro e erro. No escenario sen base de datos comproba o erro xenérico
da lista. Calquera erro de páxina, de consola, petición fallida ou resposta
HTTP non inducida explicitamente polo caso fai fallar a proba. Para un HTTP
500 inducido só se tolera o diagnóstico de carga de Chromium co mesmo
recurso e estado; outro erro de consola nesa URL tamén fai fallar a proba.
A comprobación repítese tras liberar as respostas retidas e agardar polos
handlers, tamén se falla unha aserción. Calquera petición de detalle ou
valoración dunha ruta desde estes escenarios do catálogo fai fallar a
proba, mesmo se responde 200: os marcadores só usan os resumos cargados.
O ciclo do fixture ten un límite de dez segundos; os erros tardíos tamén impiden a aceptación.

`route-catalogue-map.spec.ts` usa o MapLibre real coa mesma cartografía
determinista das probas estáticas do mapa: estilo e teselas interceptados nos
servidores do IGN, sen rede, e `web/tests/support/catalogue-map-fixtures.ts`
responde as peticións da lista cunha zona, cuxa caixa depende da vista e se
valida (válida e nova nunha busca, idéntica á aplicada despois). Nos dous
idiomas, en escritorio e a 320 px sen desbordamento horizontal, comproba que
o mapa carga ao abrir sen pedir xeolocalización, coa atribución visible, un marcador por ruta cargada
que se engade ao cargar máis e o aviso das páxinas restantes, a selección dun
marcador co teclado, que destaca a súa fila sen abrir o detalle nin mover o
foco, que achegar o mapa só deixa a vista pendente, «Buscar nesta zona» coa
caixa visible e sen cursor, a duración sobre a zona aplicada e non sobre a
pendente, «Ver toda Galicia» conservando a duración, o reintento dunha busca
fallida cos filtros aplicados, a retirada dunha zona ligada desde os
controles da zona, e que un mapa fallido mantén a duración, a zona, as ligazóns e a
paxinación usables ata que se reintenta. Axe analiza o mapa cargado e o
fallido. Só se toleran as peticións de cartografía que o propio mapa cancela.

`web/tests/e2e/route-catalogue-smoke.spec.ts` é a proba real do catálogo no
escenario `smoke`: sen interceptar a lista, e co estilo do mapa respondido
cun fondo en branco, abre nos dous
idiomas o catálogo ligado á zona das rutas que publicou
`TestRouteExperienceCatalogueBrowserSmoke`, comproba que mostra exactamente
esas dúas rutas coa súa duración e o nome galego como reserva no castelán,
aplica catro horas co teclado, que deixa só a de 220 minutos, e volve a
calquera duración; todas as respostas da API deben ser 200 e non pode haber
erros de páxina, consola ou rede. Le o manifesto desa proba de Go desde
`E2E_SMOKE_MANIFEST`, unha variable só para probas que a configuración acepta
unicamente no escenario `smoke`, cunha ruta absoluta e contra unha orixe
loopback; o manifesto valídase e nunca chega ao sitio xerado.

`web/tests/e2e/route-detail-smoke.spec.ts` é a proba real da ficha no
escenario `detail-smoke`, en escritorio e nos dous idiomas: sen interceptar
ningunha petición da API, e co estilo do mapa respondido cun fondo en branco,
abre o catálogo ligado á zona da ruta
que publicou `TestRouteExperienceDetailBrowserSmoke`, selecciona a ruta co
teclado e comproba o nome, o desnivel, a duración prevista e a valorada, a
consulta e a execución, e as xanelas do primeiro día local fronte ao
manifesto. Despois cambia ao segundo día, abre co teclado as condicións da
primeira xanela e a metodoloxía coa súa política e execución, analiza Axe e
actualiza a predición co teclado: esixe unha segunda valoración real con
resposta 200, a mesma consulta e execución baixo o reloxo fixo, o día e as
xanelas escollidos e os mesmos feitos da ruta. A única petición á listaxe é
a do catálogo e non pode haber erros de páxina, consola ou rede. Outra proba
por idioma abre co teclado, desde o mesmo catálogo, as dúas rutas sincronizadas
que publicou o propietario. Comproba que as dúas filas indican a orixe
aberta e a outra indica a orixe manual. En cada ficha verifica o idioma
do nome, a descrición ou a súa ausencia, os
feitos, a procedencia con cada enlace, os avisos, a valoración real e Axe. Eses
feitos están escritos a man na proba, porque o manifesto só leva a ruta manual.
As carreiras entre revisións e o mapa quedan nas probas deterministas da ficha.

Volver a «calquera duración» faise con `selectOption`: Chromium une nunha
única busca as teclas escritas en menos dun segundo e en macOS as frechas e
Inicio abren o selector, polo que ningunha tecla volve de forma determinista
á primeira opción. Estas probas cobren o catálogo; non substitúen a
aceptación do detalle no navegador, a revisión manual de teclado nin unha
avaliación completa WCAG, que Axe só cobre en parte.

Cando cambies código concorrente, executa os tests unitarios de Go co detector
de carreiras. O gate de CI usa esa opción:

```sh
make test GO_TEST_FLAGS=-race
```

`make check` tamén executa a proba do garda de rutas de Caddy,
[`deploy/caddy/route-guard.caddy`](../../deploy/caddy/route-guard.caddy). Non
precisa PostgreSQL nin instalar Caddy: usa a versión fixada en `tools/caddy/go.mod`, que Go compila e garda na
caché a primeira vez. A proba arrinca Caddy como proceso nativo en portos de
loopback, substitúe a comprobación de dispoñibilidade de Go por un stub e
comproba que ningunha ruta retirada, caducada ou substituída se serve. Para
executala soa:

```sh
go test -count=1 ./deploy/caddy/
```

`make test` comproba tamén a configuración do servidor de produción en
`deploy/`. [`deploy/host-config.test.sh`](../../deploy/host-config.test.sh)
verifica o contrato das unidades e temporizadores `systemd`, da política
`nftables`, do endurecemento de `sshd`, `sysctl`, actualizacións automáticas e
`sudoers`, das plantillas de ambiente sen segredos, da conta restrinxida de
copias e da unidade de copias da máquina de copias externa;
[`deploy/systemd/notify-failure.test.sh`](../../deploy/systemd/notify-failure.test.sh)
proba o aviso a Telegram con dobres de `systemctl` e `curl`, sen rede nin
segredos expostos. Os validadores de Linux precisan a release instalada e
permisos de root, polo que só se executan cando se piden nese servidor:

```sh
SAEFORA_HOST_VERIFY=1 deploy/host-config.test.sh
```

Nese modo usa as ferramentas de Debian 13 (`openssh-server`, `sudo`, `apt`,
`nftables`, `util-linux` e `systemd`): `sshd -T` comproba a configuración
efectiva de cada conta sobre o `sshd_config` do sistema, `visudo -cf` a regra
de `sudoers`, `apt-config` a política de actualizacións, e a política
`nftables` cárgase dúas veces nun espazo de rede illado. Non instala nin
carga nada no cortalumes, `sshd` nin núcleo do servidor.

Tamén proba os scripts de despregamento sen servidor nin base de datos.
[`deploy/scripts/deploy.test.sh`](../../deploy/scripts/deploy.test.sh) usa
dobres de `go`, `ssh` e `rsync` para comprobar que a versión se compila para
Linux, leva todo o que precisan as unidades e Caddy e só se activa despois
dunha subida completa.
[`deploy/scripts/activate.test.sh`](../../deploy/scripts/activate.test.sh)
usa dobres de `systemctl`, `curl`, `goose`, `caddy` e das ferramentas de
PostgreSQL para probar o corte con e sen migracións pendentes, o volcado
previo, a volta automática á versión anterior, a restauración da base que só
se fai con `--confirm-db-restore` e que o contrasinal da base non aparece en
argumentos nin mensaxes.
[`deploy/backup/backup.test.sh`](../../deploy/backup/backup.test.sh) usa
dobres de `ssh`, `restic`, `curl` e das ferramentas de PostgreSQL para probar
a cadea de copias: o comando forzado do servidor rexeita calquera orde ou
argumento antes de tocar a base, a extracción da máquina de copias externa aplica a
retención 7/5/12 e `restic check` e avisa por Telegram da etapa que falla, e a
restauración só se fai con `--confirm-restore`, sobre unha base nova, e
comproba a versión do esquema.
[`deploy/bootstrap/provision-vps.test.sh`](../../deploy/bootstrap/provision-vps.test.sh)
executa a preparación do servidor sobre unha raíz temporal
(`SAEFORA_PROVISION_PREFIX`) con dobres de `apt-get`, das contas, `install`,
PostgreSQL, `systemd`, `nft`, `sshd`, `visudo` e `ssh-keygen`: rexeita un
sistema que non é Debian 13, unha execución sen root e calquera clave que
deixaría fóra o administrador ou as contas antes de cambiar nada; comproba a
orde segura (`sysctl` antes de `sudoers`, as claves antes de `sshd`, cada
validador antes de instalar), que unha segunda pasada non recrea contas nin
cambia segredos, que un `saefora.env` existente se conserva e que o
contrasinal xerado non aparece en argumentos nin mensaxes. Para probalo con
`dash`:

```sh
TEST_SHELL=dash dash deploy/bootstrap/provision-vps.test.sh
```

O ensaio real da preparación faise nun contedor desbotable de Debian 13 con
`systemd` como proceso 1 e `openssh-server`, como un servidor recén
instalado: `docker run --privileged --cgroupns=host -v
/sys/fs/cgroup:/sys/fs/cgroup:rw` cun administrador de clave `ed25519` e o
porto 22 publicado só en loopback. Dentro, `provision-vps.sh` execútase dúas
veces seguidas; despois, desde a máquina de operación, `deploy.sh
--cold-start` contra ese porto (con `GOARCH` da arquitectura do contedor e un
`caddy.env` de `http://localhost` con `SAEFORA_TLS_POLICY=plain_http`), unha
terceira execución que xa verifica as unidades e `deploy.sh --auto-web`.
Descarga paquetes de Debian e PGDG; borra o contedor ao rematar.

As probas `TestRouteExperienceAvailability` usan PostgreSQL real e o mesmo
Caddy fixado, mediante o paquete de probas
[`deploy/caddy/caddytest`](../../deploy/caddy/caddytest). Comproban a
comprobación interna de Go coa lectura real do provedor: ruta ausente,
borrador aprobado, publicada, substituída, retirada e caducidade exacta do
permiso, o mesmo token que a valoración pública, e o 503 cando a base de
datos falla ou se esgota o prazo propio de cinco segundos, que esperan de
verdade. Despois arrincan Caddy contra o transporte real de Go en loopback e
comproban nos dous idiomas, con GET e HEAD, alias `index.html`, cargas útiles,
camiños codificados ou mal formados, tokens antigos e cabeceiras falsificadas,
que só se serve o artefacto da revisión vixente e que `/internal` segue negado.
Un fallo de Go, o seu prazo ou un Go inaccesible non serven ningún ficheiro,
e o 503 de Go distínguese do erro de transporte de Caddy. O prazo de Caddy
non é un límite garantido de cinco segundos de extremo a extremo:

```sh
make test-integration RUN=TestRouteExperienceAvailability
```

`TestRouteExperienceGeneratedDetail` xera de verdade as páxinas de ruta:
publica rutas en PostgreSQL, serve a API coa valoración e a comprobación
interna en loopback e executa `web/scripts/build-routes.mjs` dúas veces, sen
pasarlle a clave de sinatura. Comproba que as dúas versións só difiren no
identificador de construción e no instante de prerenderizado de Nuxt e que o
sitio público, as carcasas e os documentos de erro non levan identificadores,
tokens nin textos das rutas. Despois substitúe, retira e publica rutas, fai
fallar unha xeración contra unha API ausente sen cambiar a versión activa e
serve `current` co Caddy fixado e os fragmentos de garda e de erros: HTML con
feitos, idioma, canónica e `hreflang` sen JavaScript, a duración de 14 h 5 min,
carcasas para a ruta substituída e a nova, 404 localizado para a retirada, a
caducada e as cargas útiles antigas, GET e HEAD, alias e camiños codificados,
`no-store` e o erro temporal localizado cando Go non responde. Precisa Node e
as dependencias de `web`; non a executes ao mesmo tempo que `make build`,
porque comparten a caché de Nuxt:

```sh
make test-integration RUN=TestRouteExperienceGeneratedDetail
```

A proba de navegador das páxinas de ruta xeradas é independente da base de
datos. Arrinca unha API de proba en loopback que tamén responde a comprobación
interna, xera unha versión real con `build:routes`, comproba que ningún
ficheiro xerado contén datos da predición nin o instante de consulta, cambia despois as publicacións e
serve a versión co Caddy fixado, os dous fragmentos e un proxy de `/api/`. Os
fixtures de publicacións e respostas da valoración están en
`web/tests/e2e/route-detail-evaluation-fixtures.mjs`; as localizacións e
asercións de páxina compartidas, en `route-detail-page.mjs`, e os escenarios
da metodoloxía, en `route-detail-methodology-scenarios.mjs`, e os da
navegación, en `route-navigation-scenarios.mjs`, que executa o mesmo ciclo de
vida. Para as peticións da lista con `bbox`, `maxDurationMinutes` ou `cursor`
a API de proba serve un catálogo filtrado de 45 rutas en tres páxinas, coa
ruta estática na segunda, e rexeita unha continuación que non repita a zona e
a duración. A proba percorre 38 escenarios en Chromium. Ao volver coa opción
Atrás en galego ou coa ligazón da ficha en castelán, a táboa recupera a
terceira páxina, o desprazamento, o foco na ruta e a duración escollida.
Pasar ás dúas páxinas seguintes non xera peticións. A ligazón da ficha non
engade entradas ao historial. A ligazón filtrada compartida e a súa recarga
piden as tres páxinas cos mesmos filtros, con canónica e alternativa sen consulta;
unha zona mal formada anúnciase en castelán e retírase da URL conservando a
duración e as claves alleas, sen mover o foco nin engadir entradas; unha zona
sen rutas explícase; cambiar o día do detalle substitúe a URL sen engadir
entradas nin outra consulta e Atrás volve ao catálogo co foco na ligazón; un
día caducado nunha ligazón castelá cae no primeiro día cunha explicación e
canónica sen consulta; sen xanelas, un día válido consérvase explicado e un
mal formado retírase; e unha lapela aberta con modificador e unha entrada
directa non herdan a orixe e levan ao catálogo inicial cunha soa petición.
Ademais, en galego e
en castelán, o despregable «Como valoramos as condicións» («Cómo valoramos las
condiciones»), cuxa páxina xerada só describe a política documentada e que,
na valoración en directo con `hiking-v1`, comeza pechado, chégase por teclado
con foco visible, ábrese e péchase con Intro e Espazo mantendo o foco, amosa
os límites exactos, a fonte, a execución amosada e a incerteza, segue aberto
ao cambiar de día e tras unha actualización fallida coa execución anterior, e
péchase coa actualización correcta, que explica a nova execución, con tres
consultas en total; a 320 px de ancho a páxina non se despraza en horizontal
e a táboa conserva as súas doce celas, e Axe analiza o despregable aberto a
ese ancho; en galego e en castelán, a
actualización manual dunha
execución antiga, que amosa a consulta, a antigüidade e o aviso subministrado;
«Actualizar predición» («Actualizar predicción») por teclado falla unha vez e
conserva a consulta, o aviso, o día escollido e o despregable aberto, co foco
no mesmo botón, agora «Reintentar», e o reintento substitúe todo o resultado
cunha nova consulta, unha execución máis recente sen aviso e o anuncio da
publicación vixente, pecha o despregable e mantén o día e o foco, con tres
consultas en total; en galego e en castelán, a actualización dunha ruta
retirada despois de abrila, que retira feitos e valoración e move o foco á
mensaxe de ruta non dispoñible; o HTML estático galego con feitos e a metodoloxía documentada, sen xanelas,
antes de JavaScript e despois
o resumo en directo coas xanelas do primeiro día; en galego e en castelán, os
botóns de día alcanzados por teclado, que ofrecen só os dous días con xanelas,
filtran ao momento as do día escollido sen outra consulta, manteñen o foco e
anuncian o día e o número de xanelas; en galego e en castelán, as
liñas das xanelas no Master-Detail, que se escollen por teclado con Intro e
Espazo mantendo o foco, e a liña temporal, cunha soa parada de tabulación na
barra escollida e frechas que moven a escolla; o panel único amosa a peor
observación, o aviso informativo de neve, a condición limitante principal e a
ausencia dun dato coa súa causa, e ao cambiar de día e volver ao anterior
escóllese de novo a primeira xanela, cunha soa consulta en total; Axe analiza
a páxina coa xanela incompleta escollida; a páxina estática castelá dunha
publicación substituída, que anuncia a vixente e actualiza o título; o
«Reintentar» por teclado dunha valoración con fallo temporal, que move o foco
ao título do resumo; a falta de execución promovida nunha páxina estática; a
falta de horizonte na carcasa castelá; a ligazón do catálogo galego á páxina
estática; a URL directa castelá co texto galego marcado; a carcasa dunha ruta
nova cuxo «Reintentar» recupera a ruta e move o foco ao título; outra cuxo
reintento remata en ruta non dispoñible co foco na mensaxe; a ligazón do
catálogo castelán a unha ruta nova; e a URL dunha ruta retirada.

Catro escenarios máis usan o MapLibre real en Chromium coa URL do estilo do
IGN que levan as páxinas xeradas, pero interceptan os seus servidores cun
estilo mínimo determinista, teselas vectoriais baleiras e teselas de relevo
de tamaños distintos que reproducen os erros do relevo oficial; calquera outro
pedido externo fai fallar o escenario. Proban que o mapa carga unha vez ao hidratar, sen botón previo, e debuxa o
trazado enteiro dentro do mapa, a 1280 px en galego e a 320 px en castelán sen
desbordamento horizontal, que o botón de achegar está localizado, que o
teclado sae do mapa, que a roda despraza a páxina, que non se pide
xeolocalización e que ningún pedido de cartografía leva o identificador nin o
token da ruta, tampouco na cabeceira `Referer`. Un estilo que responde 500 deixa a ruta utilizable e
«Reintentar mapa» recupérao sen consultar de novo a ruta. Ao saír ao catálogo
desaparece o mapa da ruta, só queda o do catálogo e os pedidos de cartografía
cesan cando este está listo; volver, co mapa cargado de novo, non engade
traballadores. Neses escenarios admítense só as cancelacións
(`net::ERR_ABORTED`) de pedidos de cartografía que MapLibre deixa de
necesitar ao encadrar ou facer zoom, porque o seu número depende do tempo.

Outros catro escenarios, en `route-catalogue-map-scenarios.mjs`, usan a mesma
cartografía interceptada no mapa do catálogo e responden eles mesmos as
peticións da lista con `bbox` coa primeira ruta do catálogo, para que calquera
zona visible sexa determinista. En galego a 1280 px e en castelán a 320 px,
sen desbordamento horizontal, o mapa carga ao abrir, hai un marcador por ruta
cargada, a roda despraza a páxina, un marcador activado por teclado resalta a
súa fila e lévaa á vista sen quitarlle o foco, e achegar só marca a zona
como pendente, sen pedir rutas. «Buscar nesta zona» pide unha soa primeira
páxina cunha área válida, escríbea na URL e conserva o foco; «Ver toda
Galicia» retira a área e tamén o conserva. Non se pide xeolocalización e o
`Referer` da cartografía non pasa da orixe do sitio. En castelán, un estilo
que responde 500 deixa retirar por teclado a zona dunha ligazón filtrada e
«Reintentar mapa» recupera o mapa cos seus marcadores. En galego, Atrás desde
unha ruta seguida co mapa listo recrea o mapa na mesma vista, coa selección,
a lista, o desprazamento e o foco na ligazón seguida, sen pedir a lista de
novo.

Cada escenario pasa Axe e falla con calquera erro de consola ou resposta non
satisfactoria que non estea prevista: as respostas 503 e 404 provocadas e a
carga útil da propia carcasa no camiño marcador, que a garda responde con 404.
Imprime os escenarios executados e falla se non se executaron os trinta e
oito. Non substitúe a revisión manual de teclado nin a aceptación WCAG
completa:

```sh
npm --prefix web run test:detail-static
```

O arnés `web/tests/support/detail-harness.mjs` crea para cada execución a súa
propia API de proba, xeración e Caddy; importalo non arranca nada. Ao
rematar, fallar, esgotar os 240 segundos ou recibir SIGINT ou SIGTERM, a
proba pecha o navegador, a API e Caddy (con SIGKILL se Caddy non para en
cinco segundos) e borra o directorio temporal antes de saír con erro. A
cancelación da xeración agarda a saída do xerador antes de pechar a API e
borrar os seus ficheiros; se non remata en cinco segundos, forza
SIGKILL sen repetir SIGTERM durante a limpeza cooperativa. Un
fallo de limpeza tamén fai fallar a execución. `npm --prefix web test`
comproba ese ciclo de vida con procesos simulados. Antes dos escenarios, a
proba aplica as regras de `web/scripts/seo-rules.mjs` ás fichas xeradas en
cada idioma publicado: idioma, título e descrición únicos, canónica,
alternativas dos cinco idiomas e `x-default`, Open Graph e un único `h1`.

`SAEFORA_MAP_OFFICIAL_SMOKE=1` engade un escenario sen interceptar contra a
cartografía oficial do IGN: estilo, teselas, iconas, tipos de letra e
terreo reais, trazado enteiro e recoñecemento visible. Depende da rede e do
servizo externo, así que queda fóra do gate e un fallo do provedor non é unha
regresión determinista:

```sh
SAEFORA_MAP_OFFICIAL_SMOKE=1 npm --prefix web run test:detail-static
```

A proba real de MeteoSIX é manual e queda fóra do gate. Execútaa só cunha
clave propia no ambiente; sen `METEOSIX_API_KEY` omítese antes da chamada á
rede:

```sh
go test -count=1 -tags=live ./tests/provider/...
```

Consulta [Make e os gates](../reference/make-and-quality.md) para escoller
unha comprobación individual.
