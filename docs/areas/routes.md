# Área: catálogo de rutas

[English](../en/areas/routes.md)

O catálogo garda rutas de sendeirismo curadas en Galicia. A importación é privada: só unha revisión validada, aprobada e publicada expresamente (ou admitida pola sincronización de fontes abertas) aparece na API. O catálogo non valora o tempo nin certifica acceso ou seguridade. Para usar o catálogo e a ficha no navegador, consulta [consultar as xanelas dunha ruta](../how-to/consult-route-windows.md).

## Documentos

| Tipo | Documento |
|---|---|
| Titorial | [Primeira ruta publicada nun contorno local](../tutorials/first-route-publication.md) |
| Guía | [Consultar as xanelas dunha ruta](../how-to/consult-route-windows.md), [xestionar o ciclo editorial dunha ruta](../how-to/manage-routes.md), [xerar as páxinas das rutas](../how-to/generate-route-pages.md) |
| Explicación | [Revisións, publicación e recuperación](../explanation/route-lifecycle.md), [detalle dunha ruta](../explanation/route-detail.md), [navegación compartible](../explanation/route-navigation.md), [cartografía](../explanation/route-cartography.md) |
| Referencia | [CLI](../reference/cli.md#revisión-editorial-de-rutas), [API HTTP](../reference/http-api.md), [esquema](../reference/schema.md#catálogo-de-rutas) |
| Referencia | [Glosario](../reference/glossary.md), [mapa de paquetes](../reference/packages.md) |

## Código

- [`internal/routecatalog`](../../internal/routecatalog): tipos do catálogo; `gpx` e `geography` validan a entrada e o trazado completo.
- `drafts`, `readiness`, `duplicates` e `review`: borradores e control editorial.
- `staging`, `publication` e `reconcile`: preparación dos obxectivos, publicación e recuperación das retiradas.
- `publicroute` e `publicapi`: lectura pública e HTTP; `postgres` resolve a persistencia e `adminapp` compón as ordes.
- [`internal/routeexperience`](../../internal/routeexperience): `evaluate` valora unha revisión publicada coherente, `publicapi` preséntaa no contrato público, `publicationtoken` deriva o token de publicación e `availability` responde á garda estática.

O rexistro de predición garda as coordenadas e referencias dos obxectivos; o catálogo garda o significado dos puntos e a súa elixibilidade en Galicia.

## Experiencia web

[`web/app/routeexperience`](../../web/app/routeexperience) consome a API pública desde o navegador.

### Catálogo e filtros

- `RouteCatalogue.vue` e `useRouteCataloguePages.ts` cargan o catálogo completo en bloques de `limit=100` seguindo `nextCursor` baixo un mesmo `AbortController` (sen repetir cursores, tope de 20 bloques).
- A táboa `UiDataTable` (`catalogue-table.ts`) mostra nome, duración editorial exacta (220 min son `3 h 40 min`), distancia, desnivel e orixe. As etapas engaden o seu Camiño xunto ao nome. Busca por nome (o de presentación ou o da fonte), Camiño, código e orixe, ordena as cinco columnas (`aria-sort`) e paxina de 10, 25 ou 50 filas no navegador sen novas peticións. En idiomas distintos do galego usa a tradución revisada ou o galego marcado con `lang="gl"`.
- O selector «Duración máxima» acepta calquera duración ou ata 2, 4, 6 ou 8 h (120, 240, 360, 480 min), filtrando no servidor pola duración editorial sen redondear. Cambialo cancela a carga anterior e recarga desde a primeira páxina mantendo o foco.
- Se falla un bloque posterior, mantén as rutas xa cargadas e ofrece «Reintentar» co cursor exacto (ou «Cargar o resto» se se acadou o tope de bloques). Cada recarga relé a elixibilidade (non é unha instantánea).
- Os filtros `bbox` e `maxDurationMinutes` compártense na URL ([parámetros](../explanation/route-navigation.md)). Un parámetro mal formado anúnciase e retírase con `replaceState`. Volver desde unha ficha na mesma lapela recupera lista, posición e foco sen volver pedir a API ([volver ao catálogo](../explanation/route-navigation.md#volver-ao-catálogo)).
- `RouteCatalogueMap.vue` é pregable e mostra os marcadores aproximados das rutas cargadas coa busca explícita por zona ([cartografía](../explanation/route-cartography.md)).

### Páxinas, armazón e impresión

- As cinco entradas do catálogo (`/rutas/`, `/es/rutas/`, `/en/routes/`, `/fr/itineraires/`, `/de/routen/`) xeran no build xeral unha carcasa sen datos nin ligazóns de rutas (`npm --prefix web run verify-static` compróbao). Na versión con rutas inclúen unha táboa que liga todas as rutas co nome, duración, distancia e desnivel, útil sen JavaScript. A primeira resposta da API ou o primeiro filtro substitúea; se a API falla, móstrase o erro e non a táboa xerada.
- As portadas (`/`, `/es/`, `/en/`, `/fr/`, `/de/`) presentan o servizo con acceso a Rutas, Localizacións, Observacións e metodoloxía, sen redirixir nin consultar a API.
- As fichas (`/rutas/{id}/`, `/es/rutas/{id}/`, `/en/routes/{id}/`, `/fr/itineraires/{id}/`, `/de/routen/{id}/`) declaran título, descrición, canónica, alternativas `gl`, `es`, `en`, `fr`, `de` e `x-default` e Open Graph coa imaxe común do sitio.
- `layouts/default.vue` e `app/sitechrome/site-pages.ts` comparten cabeceira, navegación «Seccións», selector de idioma (funciona sen JS; tras hidratar conserva consulta e fragmento no catálogo e péchase con `Escape` ou clic fóra) e pé.
- `styles/print.css` oculta controis, mapas e navegación ao imprimir, conservando feitos, xanelas e valoración.

### Páxinas territoriais

A versión con rutas engade un índice, unha páxina por provincia con algunha ruta e outra por concello con 3 rutas ou máis, en `/sendeirismo/`, `/es/senderismo/`, `/en/hiking/`, `/fr/randonnee/` e `/de/wandern/`, seguidas de `<provincia>/` e `<provincia>/<concello>/`. Cada unha mostra o número de rutas, os rangos de distancia e duración e as ligazóns (o índice liga as provincias; a provincia, os seus concellos e rutas), e funciona sen JavaScript. Un concello que baixa de 3 rutas perde a páxina na seguinte xeración. A portada e o catálogo enlazan o índice; cada ficha enlaza a provincia do seu concello principal (tamén nas migas), os concellos con páxina e ata 5 rutas desa provincia, as máis próximas polo centro do trazado. Estas ligazóns escríbense ao xerar: unha ruta aínda sen páxina xerada non as ten, e unha veciña retirada pode seguir nomeada ata a seguinte xeración. A construción xeral non inclúe nin as páxinas nin as ligazóns. O código está en `territory.ts`, `detail-territory.ts`, `RouteTerritoryPage.vue` e `RouteTerritoryLinks.vue`.

### Ficha de ruta e valoración

- `RouteDetail.vue` mostra nome, descrición, duración exacta (845 min = `14 h 5 min`, sen tope de publicación), distancia, desnivel, data de revisión de acceso (cando existe) e atribución. Pide unha vez `getRouteEvaluation` ao abrir e substitúe feitos e valoración xuntos se o token coincide ou anuncia a publicación vixente. `400`/`404`/non-UUID mostran a páxina xenérica de non dispoñible; `500`/`503`/rede ofrecen «Reintentar».
- `RouteEvaluationSummary.vue` mostra duración editorial exacta e redondeada á hora superior (220 min → `4 h`), agrupa as xanelas por día de inicio en `Europe/Madrid` (coa diferenza UTC e a data final se cruzan a medianoite) e marca cada categoría con icona e texto (`hikingevaluation/CategoryMark.vue`). Sen execución, horizonte insuficiente ou ruta > 12 h redondeadas, explica a causa sen inventar xanelas.
- O selector «Día» filtra en memoria, actualiza `date` con `replaceState` ([día do detalle](../explanation/route-navigation.md#día-do-detalle)) e anuncia día e número de xanelas.
- `hikingevaluation/CandidateMasterDetail.vue` e `CandidateConditions.vue` (compartidos con Localizacións) presentan `WindowTimeline` e lista compacta co panel de catro indicadores (precipitación, vento, temperatura e luz diúrna) en unidades naturais sen redondeo extra, ausencias explícitas e bloque separado de neve informativa.
- `RouteForecastContext.vue` mostra instante de consulta, execución, antigüidade e «Actualizar predición» (con estado `aria-disabled` mentres carga, conservando o resultado previo ata confirmar).
- `RouteMethodology.vue` é un `<details>` pechado ao inicio que explica `appliedPolicyVersion` (só lista os criterios `hiking-v1` para esa versión), fonte MeteoSIX e a incerteza da predición.

A construción xeral do sitio non inclúe fichas de rutas: `npm --prefix web run build:routes` xéraas xunto coas carcasas nunha versión local (consulta [xerar as páxinas estáticas das rutas](../how-to/generate-route-pages.md)).

## Garda de dispoñibilidade

O servidor estático serve cada ficha ou carga útil só despois de consultar á API se a ruta segue dispoñible. [`deploy/caddy/route-guard.caddy`](../../deploy/caddy/route-guard.caddy) chama a `GET /internal/route-availability?route={id}`, resolto por [`internal/routeexperience/availability`](../../internal/routeexperience/availability) cunha lectura fresca da revisión pública:

- `204` co token de publicación da revisión vixente.
- `404` xenérico se a ruta non existe, está retirada ou o permiso caducou.
- `503` se non pode verificalo ou se esgota o prazo.

A garda serve o artefacto dese token (ou a carcasa se aínda non existe), nunca un artefacto substituído, retirado ou caducado aínda que siga no disco. Unha retirada ou caducidade aplícase na seguinte petición sen rexenerar. O endpoint non forma parte do contrato público: a API só o monta nunha IP literal de loopback, só acepta pares de loopback e a garda bloquea `/internal` desde fóra. Para despregar a garda e o sitio, consulta [despregar e reverter](../how-to/deploy-and-rollback.md).

Volver á [documentación](../README.md).
