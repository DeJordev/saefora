# Executar as probas

[English](../en/how-to/run-tests.md)

Esta guía reúne o gate completo, as probas de integración, a suite web e de navegador, as probas da infraestrutura e as comprobacións manuais contra servizos reais. Para elixir unha comprobación puntual, consulta [Make e os gates](../reference/make-and-quality.md).

## Gate completo e probas unitarias

Desde a raíz do repositorio, pasa o gate completo antes de propoñer un cambio:

```sh
make check
```

Cando toques código concorrente, executa os tests unitarios de Go co detector de carreiras (o mesmo que usa CI):

```sh
make test GO_TEST_FLAGS=-race
```

A proba interna de admisión compartida entre busca e resolución de nomes rexistra a limpeza antes de arrincar, detecta se unha operación remata antes de reter todas as peticións e limita espera e limpeza a cinco segundos cada unha (con regresión en proceso separado):

```sh
go test -race -count=1 -run 'TestSharedAdmission|TestSearchAndResolutionShareOneOperationLimit' ./internal/locationexperience/resolve
```

## Probas de integración (PostgreSQL/PostGIS)

`make check` non inicia PostgreSQL nin executa probas de integración. Prepara primeiro a base local e despois lanza a suite:

```sh
make dev-db
make migrate
make test-integration
```

O target executa os paquetes un tras outro (`go test -p 1`) porque comparten a mesma base e filas globais (como a execución observada da predición).

`INTEGRATION_TIMEOUT` fixa o límite por paquete (45 minutos por defecto). Como os paquetes corren en serie, a suite completa tarda máis: o 23 de novembro de 2026, `tests/integration` levou uns 63 minutos co PostGIS emulado e a suite completa uns 65. Axústao cunha duración de Go:

```sh
make test-integration INTEGRATION_TIMEOUT=90m
```

Para executar só un subconxunto, pasa un patrón de `go test -run` en `RUN` (usa a mesma base e argumentos):

```sh
make test-integration RUN='TestForecastRead(Current|Exact)'
```

### Claves sintéticas nos procesos lanzados polas probas

As probas que arrincan a API como proceso propio (`TestAPIBinary`, `TestRouteExperienceEvaluationBinary` e as de navegador) xeran en cada arranque unha `ROUTE_PUBLICATION_TOKEN_KEY` desbotable e unha `METEOSIX_API_KEY` sintética. As claves exportadas na túa sesión nunca chegan a eses procesos; tampouco chaman a MeteoSIX (o arnés de navegador só comproba a pegada da clave).

### Rutas e fontes abertas

Usa unha base PostgreSQL/PostGIS desbotable, migrada e sen a ruta correspondente:

- **PR-G 170 (OSM):** `make test-integration RUN=TestRouteSourcingOSM` — usa mostras fixadas de OSM e MDT25 en servidores locais; proba o reintento tras fallo do WCS, a publicación cos tres obxectivos de predición, a repetición idempotente, a retirada ao perder a referencia e o rexeitamento dunha segunda sincronización da mesma fonte.
- **Sigüeiro–Santiago (Xunta):** `make test-integration RUN=TestRouteSourcingXunta` — serve ficha e KMZ fixados do conxunto `0049` e a xanela MDT25 en local; proba fallo do WCS sen gardar nada, publicación con procedencia e obxectivos, repetición sen cambios, fallo de ficha conservando a ruta, retirada por inventario verificado, reaparición co mesmo ID e bloqueo por fonte e conxunto en `sync-routes`.
- **Límite `--max-new`:** `make test-integration RUN=TestRouteSourcingLimit` — comproba co catálogo real que `--max-new` limita altas entre varios conxuntos, que unha etapa duplicada nun conxunto posterior non consome o límite e que unha execución limitada non retira por ausencia.

### Valoración de rutas e duración máxima

As probas HTTP sen base de datos cobren o enrutador xerado, a composición de produción, validación contra o contrato, privacidade e cancelación/prazo por etapa (con dobres só para publicación e avaliador):

```sh
go test -race ./internal/routeexperience/publicapi/...
```

Contra PostgreSQL real:

- `make test-integration RUN=TestRouteExperienceEvaluation` — publica rutas reais, promove unha execución WRF 1 km de 2098 (rexeita comezar se xa existe, restaura a anterior e borra só as súas filas). Inclúe `Binary` (rexeita claves inválidas antes de escoitar, vive sen base, estabilidade e rotación do token), `Races` (substitucións, retiradas e caducidade reais entre etapas) e `Boundaries` (pool dunha conexión, espera real do prazo da petición, cancelación e límite de 5 s; nas probas por etapa o prazo expira con contexto controlado sen esperar reloxo real).
- `make test-integration RUN=TestRouteExperienceDuration` — publica rutas nas bandas 7 a 10 para probar o límite incluído en minutos editoriais, intersección con área, filtro antes de paxinar, cursor ligado a filtros, compatibilidade de cursores anteriores e elixibilidade entre páxinas.
- `make test-integration RUN=TestRouteExperienceDurationHTTP` — repite os mesmos casos polo enrutador xerado e o validador de contrato nas bandas 11 a 14 (`maxDurationMinutes` con ceros á esquerda, páxinas de 2/2/1, `400` xenérico ao alterar filtros ou cursores antigos).

### Consulta de localización e privacidade

- `make test-integration RUN=TestLocationExperienceHTTP` — API real, PostgreSQL/PostGIS e dobre local de MeteoSIX (sen chamadas externas); proba xanelas de 2, 4 e 6 h ata o último instante da fixture, categorías, indicadores, ausencias solares, procedencia, caché, saturación e privacidade.
- `make test-integration RUN=TestLocationExperiencePrivacyBrowser` — percorre páxinas xeradas en galego e castelán (escritorio e ancho estreito táctil) co Caddy fixado, a API de produción, fontes controladas, base local, receptores TLS en loopback para todo host externo (cartografía do IGN e atribución) e `web/tests/e2e/location-privacy.mjs` (fóra de `test:e2e`). Exixe os catro escenarios completos, contrasta peticións vistas polo navegador e recibidas polo receptor, rexistros e almacenamento, e proba que unha interrupción durante o arranque ou un escenario non deixa Chromium vivo. Require `make build` e Chromium; execútase en serie. É unha proba local e non demostra o tráfico nin o servizo real do IGN.

### Gardas de Caddy e xeración de páxinas de rutas

- `make test-integration RUN=TestRouteExperienceAvailability` — usa PostgreSQL real e o Caddy fixado mediante [`deploy/caddy/caddytest`](../../deploy/caddy/caddytest) para validar a comprobación interna (ruta ausente, borrador aprobado, publicada, substituída, retirada, caducidade exacta, token compartido e `503` tras fallo ou espera real de 5 s) e o bloqueo de `/internal`, alias, camiños codificados e cabeceiras falsas con GET e HEAD nos dous idiomas. O prazo de Caddy non garante un tope extremo a extremo de cinco segundos.
- `make test-integration RUN=TestRouteExperienceGeneratedDetail` — xera de verdade as páxinas dúas veces con `web/scripts/build-routes.mjs` (sen pasar a clave de sinatura), verifica que só difiren no identificador de construción e instante de prerenderizado, que os tokens non saen dos artefactos e que os IDs e nomes só aparecen ademais nos listados dos cinco catálogos, que ligan cada ruta. Substitúe, retira e publica rutas, provoca un fallo sen cambiar `current` e proba co Caddy fixado feitos sen JS, `14 h 5 min`, carcasas, `404` localizado, `no-store` e erro temporal localizado. Require Node e as dependencias de `web`; non a executes xunto con `make build` porque comparten a caché de Nuxt.

### Probas reais de navegador lanzadas desde Go

Execútaas en serie; requiren `make build` e Chromium (fallan se faltan en vez de omitirse) e nunca deben ir en paralelo con probas que modifiquen a base ou o arquivo:

- **Catálogo (`TestRouteExperienceCatalogueBrowserSmoke`):** usa a banda 15 (falla sen borrar se non está baleira), publica unha ruta bilingüe de 220 min e outra galega de 250 min, escribe un manifesto sen segredos e lanza `node web/scripts/run-e2e.mjs --smoke-manifest <ruta>` (límite de 5 min; graza de 30 s tras interrupción). Comproba que limpa as súas filas e que a banda queda baleira.

  ```sh
  make test-integration RUN=TestRouteExperienceCatalogueBrowserSmoke
  ```

- **Ficha (`TestRouteExperienceDetailBrowserSmoke`):** usa a banda 16 e a execución WRF 1 km `2097-06-01T00:00Z` cun reloxo fixo en `2097-06-01T05:30Z`. Publica unha ruta manual bilingüe de 220 min e dúas sincronizadas sintéticas (Xunta de 720 min estimados sen descrición e OSM de 120 min con descrición galega), carga 49 h de datos con información solar e verifica por HTTP as 40 xanelas (23 favorables, 17 desfavorables), a duración arredondada a 4 h e a ausencia de datos privados nas páxinas xeradas servidas por Caddy. Escribe un manifesto v1 e lanza `node web/scripts/run-detail-e2e.mjs --smoke-manifest <ruta>`, esixindo `Detail smoke browser run verified: detail-smoke 4 tests.`. Límite de 10 min de traballo / 12 min duro (30 s de graza). Restaura a execución promovida anterior só se aínda apunta á súa (se non, informa conflito).

  ```sh
  make test-integration RUN=TestRouteExperienceDetailBrowserSmoke
  ```

- **Localización (`TestLocationExperienceBrowserSmoke`, en `internal/platform/app`):** compón a API real e PostgreSQL/PostGIS con fontes controladas e Caddy, reserva unha execución propia e escribe o manifesto público e un ficheiro de control `0600`. Lanza `web/scripts/run-location-smoke-e2e.mjs` (`web/playwright.location-smoke.config.ts`, un traballador, sen reintentos, 90 s por proba, 8 min total) sobre o inventario `web/tests/support/location-smoke-inventory.mjs`: catro percorridos en galego e castelán a 1280 px só con teclado (L1 en `location-smoke-coordinate.spec.ts` e L2 en `location-smoke-name.spec.ts`, con pausa de 1,1 s antes do envío con Intro). Comproba reutilización de caché, `Cache-Control: no-store`, puntos efectivos e ausencia de fugas; no L1 galego provoca ademais un fallo real da fonte tras borrar a xeración da cela, esixe fallo temporal seguro conservando o resultado anterior e recupera con Reintentar. Esixe `Location smoke browser run verified: location-smoke 4 tests.`.

  ```sh
  make test-integration RUN='^TestLocationExperienceBrowserSmoke$' INTEGRATION_TIMEOUT=90m
  ```

## Probas web, estáticas, SEO e Lighthouse

`npm --prefix web test` inclúe, sen rede nin navegador:

- `web/tests/route-list-client.test.ts` (serialización no cliente xerado con `fetch` simulado)
- `web/tests/route-catalogue.test.ts` (carga, baleiro, éxito, erro, reintento, cancelación, idioma, duración máxima e respostas fóra de orde)
- `web/tests/route-catalogue-pagination.test.ts` (carga automática, cursores, última páxina baleira, reintentos, foco e respostas obsoletas)
- `web/tests/detail-fixtures.test.ts` e `web/tests/route-detail-map.test.ts`
- `web/scripts/verify-static.test.mjs` e `web/scripts/seo-rules.test.mjs` (tamén executábeis con `node --test`)

```sh
node --test web/scripts/verify-static.test.mjs web/scripts/seo-rules.test.mjs
```

Despois de `make check` (que xera a web despois de correr as probas unitarias), verifica o artefacto estático e o SEO:

```sh
npm --prefix web run verify-static
node web/scripts/verify-seo.mjs
```

`verify-static` comproba idiomas, armazón, portadas sen promesas de seguridade nin feitos de rutas, carcasas sen ligazóns de rutas e `/localizacions/` sen controis de consulta e con `<noscript>`, e que `share-image.png` sexa un PNG de 1200×630. `verify-seo.mjs` revisa título e descrición únicos, canónica, alternativas dos cinco idiomas publicados (`gl`, `es`, `en`, `fr`, `de`) e `x-default`, Open Graph básico coa imaxe para compartir, as súas dimensións e texto alternativo, un único `h1` sen saltos, datos `WebSite` só na portada, `robots.txt`, que `sitemap.xml` liste exactamente as 40 páxinas de sección xeradas, que ningunha outra páxina HTML quede sen revisar (agás `200.html` e `404.html`) e que non exista `_nuxt/builds`.

### Auditoría Lighthouse

Audita coa saída de `npm --prefix web run build` a portada, Rutas, Localizacións, Observacións e as catro páxinas de confianza nos cinco idiomas publicados (`gl`, `es`, `en`, `fr` e `de`), en móbil e escritorio. Usa o Chromium de Playwright e unha API de fixtures en loopback (`web/scripts/audit-fixture-api.mjs`), salvo que `SAEFORA_AUDIT_API_ORIGIN` indique outra orixe. Os mapas do catálogo e de Localizacións piden a cartografía real do IGN ao hidratar, así que precisan rede e o arranque de MapLibre pesa no rendemento. Como as puntuacións varían entre pasadas, queda fóra de `make check`:

```sh
npm --prefix web run build
npm --prefix web run audit:lighthouse
```

## Suite completa de navegador (Playwright)

Executa a saída xerada real tras un proxy da mesma orixe e a API compilada:

```sh
make dev-db
make migrate
DATABASE_URL='postgres://saefora:development-only@127.0.0.1:55432/saefora?sslmode=disable' npm --prefix web run test:e2e
```

Playwright só descobre os ficheiros listados en `testMatch` de `web/playwright.config.ts`:

- `foundation.spec.ts`, `trust-and-methodology.spec.ts`, `visual-system.spec.ts`, `locales.spec.ts` (nos cinco idiomas: Axe en temas claro e escuro a 320 e 640 px, cambio de idioma con teclado e sen JS)
- `route-catalogue.spec.ts`, `route-catalogue-map.spec.ts`, `route-catalogue-smoke.spec.ts`
- `route-detail.spec.ts`, `route-detail-states.spec.ts`, `route-detail-navigation.spec.ts`, `route-detail-refresh.spec.ts`, `route-detail-map.spec.ts`, `route-detail-smoke.spec.ts`

Cada proba leva etiqueta de escenario (`@ready`, `@unavailable`, `@smoke`, `@detail-ready` ou `@detail-smoke`). Sen argumentos, `test:e2e` fai unha **execución completa**: compara o informe JSON de cada escenario (sen reintentos) co inventario de `web/scripts/e2e-execution.mjs`, executa `ready`, `unavailable`, `detail-ready` e `location`, e logo lanza por orde:

1. `go test -v -run '^TestRouteExperienceCatalogueBrowserSmoke$' ./tests/integration/` (`Smoke browser run verified: smoke 2 tests.`)
2. Binario temporal de `go test -c -tags=integration` con `-test.run=^TestRouteExperienceDetailBrowserSmoke$` (`Detail smoke browser run verified: detail-smoke 4 tests.`)
3. Binario temporal de `./internal/platform/app` con `-test.run=^TestLocationExperienceBrowserSmoke$` (`Location smoke browser run verified: location-smoke 4 tests.`)

Ao rematar imprime `Full browser run verified:` cos recontos de cada escenario. Calquera proba que falte, sobre, se repita, se omita ou necesite reintento fai fallar a execución. Interromper (Ctrl+C ou SIGTERM) para os procesos xestionados antes de saír.

Engadir, renomear ou retirar unha proba obriga a actualizar `web/scripts/e2e-execution.mjs` no mesmo cambio.

### Execucións focalizadas

Os argumentos despois de `--` pásanse a Playwright e converten a pasada nunha execución focalizada (non lanza probas de Go nin conta como aceptación completa; imprime `Focused browser run:`):

```sh
npm --prefix web run test:e2e -- --grep duration
npm --prefix web run test:e2e -- tests/e2e/route-detail.spec.ts
```

Non pases `--reporter` (o runner necesita o informe JSON). O runner de `location` rexeita opcións que cambien configuración, informe, reintentos ou límites (`--config`, `--reporter`, `--retries`, `--repeat-each`, `--timeout`, entre outras), así que pasa só filtros como `-- --grep 'es:'`.

### Runner da ficha (`run-detail-e2e.mjs`)

Despois de `make build` e sen outra xeración en curso:

```sh
node web/scripts/run-detail-e2e.mjs
```

- `detail-ready` (144 probas): levanta unha API de proba que só serve a xeración e a garda, xera páxinas reais e sírveas con Caddy; despois as probas responden á API pública. Termina con `Detail browser run verified: detail-ready 144 tests.`. Pasar argumentos (por exemplo `--grep catalogue`) fai unha execución focalizada.
- `detail-smoke` (4 probas en escritorio): só mediante `--smoke-manifest <ruta absoluta>` desde o seu propietario Go (`E2E_DETAIL_SMOKE_MANIFEST` v1, sen campos descoñecidos nin argumentos de Playwright).

As cinco specs da ficha (`route-detail.spec.ts`, `route-detail-states.spec.ts`, `route-detail-navigation.spec.ts`, `route-detail-refresh.spec.ts` e `route-detail-map.spec.ts`) corren en galego e castelán a 1280 e 320 px usando `web/tests/support/detail-fixtures.ts`, `detail-evaluations.ts` e `detail-map-fixtures.ts` (estilo de mapa en branco; só tolera `net::ERR_ABORTED` do IGN ao saír). Cobren HTML sen JS, lingua galega marcada en castelán, catro categorías, condicións e neve, estados sen execución/horizonte/duración > 12 h, retiradas, cancelación ao saír, fuso `Europe/Madrid` e cambio de hora de outono, restauración de catálogo e páxina desde Atrás, actualización manual/reintento/nova publicación, metodoloxía a 320 px, mapa MapLibre sen `Referer` filtrado, retirada ao desmontar e Axe.

### Runner de localización (`run-location-e2e.mjs`)

Non precisa base de datos, API, Go nin xerador; só Chromium (`make bootstrap`) e `web/.output/public` (`make build`):

```sh
node web/scripts/run-location-e2e.mjs
```

Serve a saída desde loopback (5 000 ms para arrincar e pechar), fixa o reloxo en `2026-10-21T07:00:00Z` (09:00 en `Europe/Madrid`), responde desde `web/tests/support/location-fixtures.ts` e usa `web/playwright.location.config.ts` (un proxecto Chromium, sen reintentos nin service workers, 30 000 ms por proba, 180 000 ms total). Podes filtrar con `--grep 'gl'` para unha execución focalizada.

O inventario `web/tests/support/location-browser-inventory.mjs` rexistra 62 identidades obrigatorias e remata con `Location browser run verified: location 62 tests.`:

- **Conexión e percorrido esencial por coordenadas (8):** `location-fixtures.spec.ts` (2) e `location-coordinate.spec.ts` C1 (2) en gl/es × `desktop` (1280 px) e `375 px`, incluídos os demais percorridos base.
- **Condicións e dispoñibilidade (6):** `location-availability.spec.ts` S1–S6 (execución antiga e parcial, sen favorables, sen execución, horizonte esgotado, duración reducida, fallo temporal e servizo ocupado).
- **Calendario local (3):** `location-calendar.spec.ts` T1–T3 (cruce de medianoite, hora repetida do 25/10/2026 e hora inexistente do 29/3/2026 en `Europe/Madrid`).
- **Substitución e actualización (4):** `location-concurrency.spec.ts` R1–R4 (respostas retidas e cancelacións ao cambiar punto, reintentar, cambiar duración ou actualizar).
- **Ligazóns e navegación (5):** `location-navigation.spec.ts` N1–N5 (ligazón directa e copia manual, Atrás/Adiante, validación de parámetros, día sen xanelas e navegación de seccións).
- **Teclado, Axe e sen JS (6):** `location-accessibility.spec.ts` K1 e H1/H2 (WCAG 2.0/2.1/2.2 A e AA en Chromium emulado).
- **Busca e resolución por nome (12):** `location-search.spec.ts` Q1 (4), `location-search-failures.spec.ts` Q2–Q5 (4) e `location-name-concurrency.spec.ts` Q6–Q9 (4).
- **Mapa e accesibilidade por nome sen mapa (18):** `location-map.spec.ts` M1 (4, proxección con `web/tests/support/location-map-input.ts`), `location-map-transitions.spec.ts` M2–M5 (4), `location-map-failures.spec.ts` M6–M9 (4, inclúe `WEBGL_lose_context`), `location-map-focus.spec.ts` M10 (2, contraste 3:1 do anel) e `location-name-accessibility.spec.ts` K2 (4).

### Detalles do catálogo, smoke e páxinas estáticas de ruta

- **`route-catalogue.spec.ts` e `route-catalogue-map.spec.ts`:** usan `web/tests/support/catalogue-fixtures.ts` e `catalogue-map-fixtures.ts` (sen rutas sementadas nin chamadas a detalle). Proban carga, baleiro, filtros de duración (calquera, 2, 4, 6, 8 h), carga automática, cursores, respostas obsoletas, mapa ao abrir, «Buscar nesta zona», «Ver toda Galicia», reintento e Axe.
- **`route-catalogue-smoke.spec.ts`:** le `E2E_SMOKE_MANIFEST` (só no escenario `smoke`, ruta absoluta, orixe loopback), valida as dúas rutas publicadas e usa `selectOption` para volver a «calquera duración» (porque en Chromium/macOS as teclas non son deterministas).
- **`route-detail-smoke.spec.ts`:** le `E2E_DETAIL_SMOKE_MANIFEST`, verifica en escritorio (gl/es) a ruta manual e as dúas sincronizadas, o cambio de día, condicións, metodoloxía, actualización real e Axe.

### Proba estática da ficha (`test:detail-static`)

Independente da base de datos: `web/tests/support/detail-harness.mjs` levanta API de proba, xeración `build:routes` e Caddy (límite 240 s, SIGKILL tras 5 s). Antes dos escenarios aplica `web/scripts/seo-rules.mjs` nos cinco idiomas publicados. Percorre 40 escenarios (`route-detail-evaluation-fixtures.mjs`, `route-detail-page.mjs`, `route-detail-methodology-scenarios.mjs`, `route-navigation-scenarios.mjs`, `route-catalogue-map-scenarios.mjs` e `route-catalogue-listing-scenarios.mjs`), incluíndo 45 rutas en tres páxinas filtradas, metodoloxía, actualización, retiradas, catro escenarios de mapa da ruta, catro de mapa do catálogo e dous do listado xerado (sen JavaScript e coa API fallida):

```sh
npm --prefix web run test:detail-static
```

Para incluír un escenario sen interceptar contra a cartografía oficial do IGN (fóra do gate porque depende de rede externa):

```sh
SAEFORA_MAP_OFFICIAL_SMOKE=1 npm --prefix web run test:detail-static
```

**Límites das probas de navegador:** só se executan en Chromium (1280 px, 375 px e 320 px emulados), sen outros motores, lectores de pantalla nin dispositivos táctiles físicos. A cartografía é determinista agás en `SAEFORA_MAP_OFFICIAL_SMOKE=1`. Axe cobre só unha parte de WCAG, así que non substitúe a revisión manual.

## Gardas de Caddy e infraestrutura de produción

`make check` executa a proba do garda de rutas ([`deploy/caddy/route-guard.caddy`](../../deploy/caddy/route-guard.caddy)) co Caddy fixado en `tools/caddy/go.mod`, sen PostgreSQL nin instalación global:

```sh
go test -count=1 ./deploy/caddy/
```

`make test` executa ademais as probas shell da configuración e dos scripts de `deploy/` sen servidor nin base de datos:

- [`deploy/host-config.test.sh`](../../deploy/host-config.test.sh) — contrato de `systemd`, `nftables`, `sshd`, `sysctl`, actualizacións automáticas, `sudoers`, plantillas de ambiente e conta/unidade de copias.
- [`deploy/systemd/notify-failure.test.sh`](../../deploy/systemd/notify-failure.test.sh) — aviso a Telegram con dobres de `systemctl` e `curl`.
- [`deploy/scripts/deploy.test.sh`](../../deploy/scripts/deploy.test.sh) e [`deploy/scripts/activate.test.sh`](../../deploy/scripts/activate.test.sh) — compilación Linux, subida, corte con/sen migracións, volcado previo, volta automática, `--confirm-db-restore` e non exposición do contrasinal.
- [`deploy/backup/backup.test.sh`](../../deploy/backup/backup.test.sh) — comando forzado, retención `7/5/12`, `restic check`, avisos por etapa e `--confirm-restore`.
- [`deploy/bootstrap/provision-vps.test.sh`](../../deploy/bootstrap/provision-vps.test.sh) — simulación con `SAEFORA_PROVISION_PREFIX` (rexeita non-Debian 13, non-root, claves inválidas; orde segura e idempotencia). Para probala con `dash`:

  ```sh
  TEST_SHELL=dash dash deploy/bootstrap/provision-vps.test.sh
  ```

No servidor de produción con Debian 13 e root (usa `openssh-server`, `sudo`, `apt`, `nftables`, `util-linux` e `systemd` sen tocar a configuración activa):

```sh
SAEFORA_HOST_VERIFY=1 deploy/host-config.test.sh
```

Para un ensaio real da preparación, usa un contedor Debian 13 desbotable con `systemd` como proceso 1 e `openssh-server`: `docker run --privileged --cgroupns=host -v /sys/fs/cgroup:/sys/fs/cgroup:rw`, cun administrador con clave `ed25519` e porto 22 só en loopback. Executa `provision-vps.sh` dúas veces, despois `deploy.sh --cold-start` (con `GOARCH` do contedor e `caddy.env` de `http://localhost` e `SAEFORA_TLS_POLICY=plain_http`), unha terceira pasada de `provision-vps.sh` para validar as unidades e `deploy.sh --auto-web`. Borra o contedor ao rematar.

## Proba real de MeteoSIX (manual)

Queda fóra do gate. Sen `METEOSIX_API_KEY` omítese antes de abrir rede:

```sh
go test -count=1 -tags=live ./tests/provider/...
```

Volver ás [guías](README.md).
