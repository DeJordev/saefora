# Xerar as páxinas estáticas das rutas

A xeración de rutas produce, nun directorio local, o HTML e a carga útil de
cada ruta publicada nos cinco idiomas (`gl`, `es`, `en`, `fr` e `de`). En `en`,
`fr` e `de`, o nome e a descrición da ruta móstranse en galego. É independente da construción xeral
do sitio, que non contén datos de rutas. Non recibe a clave de sinatura nin
desprega nada: a programación, o cambio da raíz web e o despregamento quedan
fóra desta guía.

## Xerar

Coa API local en marcha e unha base con rutas publicadas, desde a raíz do
repositorio:

```sh
npm --prefix web run build:routes -- --api-base http://127.0.0.1:8080 --output "$ROUTE_PAGES_DIR"
```

`ROUTE_PAGES_DIR` é un directorio absoluto fóra de `web`. A variable opcional
`SAEFORA_SITE_ORIGIN` fixa a orixe pública de `robots.txt` e `sitemap.xml`
(por defecto `https://saefora.com`); debe ser unha orixe `http` ou `https` sen
ruta, barra final, credenciais, consulta nin fragmento, e un valor inválido
fai fallar a orde antes de ler a entrada ou tocar o directorio de saída. Só
cambia eses dous ficheiros: as ligazóns canónicas e alternativas das páxinas
seguen apuntando a `https://saefora.com`. A orde le a entrada,
executa `nuxt generate` con todas as páxinas de ruta, ordena a saída e activa a
versión; remata con `activated <versión> with <n> routes`. Ctrl+C cancela e
conserva a versión anterior. A limpeza agarda a que remate o proceso de
xeración; se non remata nun segundo tras a cancelación, termínase á forza.
Non a executes ao mesmo tempo que `make build`,
porque as dúas comparten a caché de construción de Nuxt.

Sen API, por exemplo para o primeiro despregamento, `--empty-catalog`
substitúe a `--api-base`:

```sh
npm --prefix web run build:routes -- --empty-catalog --output "$ROUTE_PAGES_DIR"
```

Non abre ningunha conexión e produce unha versión completa sen rutas: o
sitio, as carcasas, os documentos de erro e un `sitemap.xml` coas dezaseis
páxinas de sección. As dúas opcións son excluíntes e a orde precisa
exactamente unha.

## Entrada pública

[`web/scripts/route-detail-input.mjs`](../../web/scripts/route-detail-input.mjs)
le a entrada dunha API local (orixe HTTP de loopback sen ruta, por exemplo
`http://127.0.0.1:8080`). Percorre todas as páxinas de `listRoutes` de 20 en
20, sen duración nin área, co cursor exacto de cada resposta, e despois pide
`getRouteEvaluation` para cada ruta. As peticións son secuenciais, cada unha
ten un límite de 10 segundos e ningunha se reintenta.

Só se conservan a ruta e o seu token de publicación; a valoración, o instante
da consulta e a execución descártanse. Cada ruta queda en `{id}.json` con
claves ordenadas, polo que a mesma publicación produce os mesmos bytes. Unha
ruta listada que xa responde 404 omítese por non ser elixible. Un cursor ou
identificador repetido, unha páxina ou publicación mal formada, unha resposta
distinta de 200 ou 404, un fallo de transporte ou un tempo esgotado fan fallar
toda a xeración. O percorrido le o catálogo vixente, non unha instantánea
transaccional: os cambios posteriores resólveos a garda estática ao servir.

## Directorio de saída

[`web/scripts/build-routes.mjs`](../../web/scripts/build-routes.mjs) só escribe
nunha ruta absoluta que non sexa a raíz do sistema, o directorio persoal nin o
proxecto `web` ou un dos seus antecesores. Un directorio existente debe estar
baleiro ou levar a marca `.saefora-route-pages`:

```text
.saefora-route-pages        marca de propiedade
releases/<nome>/            versións completas e validadas
current -> releases/<nome>  versión activa
staging-*/                  traballo en curso
```

Cada xeración traballa nun `staging-*` propio do mesmo sistema de ficheiros.
Só cando a xeración remata completa móvese a versión a `releases/` e
substitúese `current` cunha ligazón nova renomeada sobre a anterior, unha
operación atómica. Se falla a lectura, a xeración ou a activación, ou se se
cancela, `current` segue apuntando á versión anterior e o `staging-*`
elimínase. A entrada pública nunca forma parte dunha versión. As versións
anteriores consérvanse; borralas é unha decisión de operación.

## Contido dunha versión

```text
public/                                  sitio xeral, sen datos de rutas
                                         agás os URL de sitemap.xml
artifacts/routes/[<lingua>/]<id>/<token>/  index.html e _payload.json da ruta
artifacts/shell/[<lingua>/]index.html      carcasa de carga de cada idioma
```

Nuxt escribe as páxinas de ruta dentro do sitio público; a xeración móveas a
`artifacts` e falla se falta algunha páxina ou carga útil, se sobra algún
ficheiro ou unha páxina dunha ruta non listada, ou se o identificador, o token,
o nome, a descrición ou a atribución dalgunha ruta aparecen no sitio público ou
nas carcasas, mesmo escapados en JSON ou HTML. Os textos que xa existen
nos recursos xenéricos da interface non se consideran unha fuga pola súa
coincidencia cun texto editorial; os identificadores e tokens compróbanse
sempre. Por iso o manifesto público de
Nuxt (`experimental.appManifest`) está desactivado: listaría os identificadores
das rutas xeradas. A carcasa sae de prerenderizar
`/rutas/00000000-0000-0000-0000-000000000000/` sen entrada e non contén datos
de ningunha ruta.

Só despois desa comprobación escríbense `public/robots.txt` e
`public/sitemap.xml` para a orixe configurada, substituíndo os xenéricos de
`web/public/`. O mapa lista as corenta páxinas de sección e, ordenadas por
identificador, o detalle de cada ruta da entrada nos cinco idiomas
(`/rutas/<id>/`, `/es/rutas/<id>/`, `/en/routes/<id>/`,
`/fr/itineraires/<id>/` e `/de/routen/<id>/`), con alternativas `gl`, `es`,
`en`, `fr`, `de` e `x-default`; nunca leva tokens nin consultas. É o
único ficheiro público que pode nomear unha ruta. Os ficheiros xenéricos de
`web/public/` coinciden byte a byte co que xera
[`web/scripts/sitemap.mjs`](../../web/scripts/sitemap.mjs) para a orixe por
defecto e sen rutas, e unha proba fállao se diverxen.

Cada versión leva tamén `errors/404.html`, `errors/error.html` e as súas
versións en `errors/es/`, `errors/en/`, `errors/fr/` e `errors/de/` (`<lingua>`
é `es`, `en`, `fr` ou `de`; o galego non leva prefixo), xerados desde os textos da interface: unha páxina
xenérica de ruta non dispoñible e outra de erro temporal, cunha ligazón ao
catálogo do idioma e, no erro temporal, «Reintentar», que recarga a mesma URL.
Non levan JavaScript nin datos de rutas.

Para servir a versión activa coa [garda de rutas](../areas/routes.md#garda-de-dispoñibilidade),
a raíz do sitio é `current/public` e a raíz de artefactos é
`current/artifacts`. Despois da garda, o sitio importa
[`deploy/caddy/route-errors.caddy`](../../deploy/caddy/route-errors.caddy) con
`current/errors` e `current/public`: os erros do espazo de rutas
de cada idioma responden co documento do seu idioma (404 ou erro temporal) e
todos os erros levan `Cache-Control: no-store`; os demais 404 usan o
`404.html` do sitio. Un erro antes de entregar o HTML non se pode reparar
desde a páxina, por iso o reintento é unha ligazón que volve pedila. Coa mesma entrada, dúas xeracións producen os mesmos
ficheiros co mesmo contido salvo o identificador de construción de Nuxt e o
instante de prerenderizado que Nuxt engade a cada páxina e carga útil.

Volver ás [guías](README.md).
