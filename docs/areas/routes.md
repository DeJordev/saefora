# Área: catálogo de rutas

O catálogo conserva rutas de sendeirismo curadas en Galicia. A importación é
privada; só unha revisión validada, aprobada e publicada expresamente pode
aparecer na API. O catálogo non valora o tempo nin certifica acceso ou seguridade.
Para usar o catálogo e o detalle no navegador, consulta a guía para
[consultar as xanelas dunha ruta](../how-to/consult-route-windows.md).

## Documentos

| Tipo | Documento |
|---|---|
| Titorial | [Primeira ruta publicada nun contorno local](../tutorials/first-route-publication.md) |
| Guía | [Consultar as xanelas dunha ruta](../how-to/consult-route-windows.md), para visitantes; [xestionar o ciclo editorial dunha ruta](../how-to/manage-routes.md) |
| Explicación | [Revisións, publicación e recuperación](../explanation/route-lifecycle.md), [detalle dunha ruta](../explanation/route-detail.md), [navegación compartible](../explanation/route-navigation.md) |
| Referencia | [CLI](../reference/cli.md#revisión-editorial-de-rutas), [API HTTP](../reference/http-api.md), [esquema](../reference/schema.md#catálogo-de-rutas) |
| Referencia | [Glosario](../reference/glossary.md), [mapa de paquetes](../reference/packages.md) |

## Código

- [`internal/routecatalog`](../../internal/routecatalog): tipos do catálogo;
  `gpx` e `geography` validan a entrada e a liña completa.
- `drafts`, `readiness`, `duplicates` e `review`: borradores e control editorial.
- `staging`, `publication` e `reconcile`: preparación dos obxectivos,
  publicación e recuperación das retiradas.
- `publicroute` e `publicapi`: lectura pública e HTTP; `postgres` resolve a
  persistencia e `adminapp` compón as ordes.
- [`internal/routeexperience`](../../internal/routeexperience): `evaluate`
  valora unha revisión publicada coherente, `publicapi` preséntaa no contrato
  público, `publicationtoken` deriva o token de publicación e `availability`
  responde á garda estática.

O rexistro de obxectivos de predición conserva as coordenadas e as referencias;
o catálogo conserva o significado dos puntos e a súa elixibilidade en Galicia.
A experiencia web e a valoración meteorolóxica non forman parte destas lecturas.

## Experiencia web

[`web/app/routeexperience`](../../web/app/routeexperience) consome a API
pública desde o navegador. `RouteCatalogue.vue` carga o catálogo completo
coa zona e a duración aplicadas se as hai a través de
`useRouteCataloguePages.ts`, dono das rutas cargadas e da única cadea de
peticións en curso. Pide bloques de `limit=100` e encadea `nextCursor`
automaticamente baixo o mesmo `AbortController`, sen repetir cursores e cunha
cota defensiva de 20 bloques. As rutas amósanse nunha `UiDataTable` a ancho
completo (`catalogue-table.ts`) co nome, a duración editorial exacta (220
minutos son 3 h 40 min), a distancia, o desnivel e a orixe. Na interface en
castelán usa o nome revisado en castelán ou, se non existe, o galego marcado
con `lang="gl"`. A táboa busca polo nome, o código e a orixe, ordena as cinco
columnas (`aria-sort` nas cabeceiras) e pagina de 10 en 10, ampliable a 25 ou
50, todo no navegador e sen novas peticións. Anuncia a carga, o catálogo
baleiro e un erro xenérico con reintento; a confirmación de carga correcta só
chega aos lectores de pantalla. Ao desmontarse cancela a petición en curso.

Un selector nativo etiquetado «Duración máxima» ofrece calquera duración
(predeterminada, sen `maxDurationMinutes`) ou ata 2, 4, 6 ou 8 horas (120, 240,
360 ou 480 minutos). O cambio aplícase de inmediato: cancela a cadea
anterior, retira a táboa, anuncia a carga e volve cargar o catálogo desde a
primeira petición sen cursor, mantendo o foco no selector. O servidor filtra a
duración editorial sen redondear, polo que ata 4 h inclúe 3 h 40 min e exclúe
4 h 10 min. Cun límite activo, un resultado baleiro indica que ningunha ruta
se axusta á duración escollida. Un erro conserva o límite e o reintento pídeo
de novo; unha resposta ou reintento obsoletos non cambian o resultado, o
estado nin o foco.

Se falla un bloque posterior ao primeiro, as rutas xa recibidas quedan na
táboa, anúnciase que non chegaron todas e debaixo aparece «Reintentar», que
retoma a cadea co cursor opaco exacto do bloque fallido; se se alcanza a
cota de bloques, o mesmo botón chámase «Cargar o resto». Se o foco estaba no
botón cando chega o seguinte bloque, a táboa vai á páxina da primeira ruta
nova e o foco pasa á súa ligazón ou, se non hai rutas novas, á liña de
estado, que anuncia «Xa están todas as rutas». Un bloque
adicional baleiro remata o catálogo aínda que traia cursor. Cambiar a duración
cancela a carga pendente e volve empezar; unha resposta obsoleta non engade
rutas nin move o foco. Cada carga relé a elixibilidade, polo que o catálogo
non é unha instantánea inmutable.

As páxinas `/rutas/` (galego, canónica), `/es/rutas/`, `/en/routes/`, `/fr/itineraires/` e `/de/routen/` montan o compoñente.
A xeración estática produce para elas só unha carcasa de carga xenérica, co
selector na opción predeterminada e sen datos de rutas nin peticións á API; as rutas chegan no navegador, polo que a
táboa require JavaScript. Pasan ao catálogo o estilo de cartografía
configurado, así que antes da táboa aparece o mapa opcional e pregable
`RouteCatalogueMap.vue`, cos marcadores aproximados de todas as rutas
cargadas e a busca explícita por zona
([cartografía](../explanation/route-cartography.md)). Premer un marcador
leva a táboa á páxina desa ruta, borra a busca se a ocultaba, destaca a fila
e desprázaa á vista (`block: 'nearest'`). As cinco páxinas declaran
a cabeceira HTML común de `sitechrome/site-head.ts` coa súa descrición.

O detalle dunha ruta publicada declara a mesma cabeceira común: título co
nome amosado, descrición traducida co nome, canónica, alternativas `gl`, `es`, `en`, `fr`, `de`
e `x-default` e Open Graph sen imaxe. A carcasa xenérica segue sen canónica
nin alternativas. Ao imprimir, `styles/print.css` retira o armazón
interactivo, os botóns, os mapas e a ligazón de volta ao catálogo, e conserva
os feitos, as xanelas e a súa valoración.

O catálogo e o detalle dunha ruta, incluída a carcasa de carga xenérica,
levan o armazón común do sitio que compón `layouts/default.vue`: unha cabeceira
coa marca enlazada á portada, a navegación «Seccións» («Secciones») con
ligazóns ordinarias a Rutas, Localizacións e Observacións no mesmo idioma e o
selector de idioma, e un pé coa navegación «Sobre o servizo» («Sobre el
servicio»). `app/sitechrome/site-pages.ts` recoñece pola ruta, con segmentos
completos, o catálogo e o detalle de cada idioma; Rutas leva
`aria-current="page"` no catálogo e `aria-current="location"` no detalle, que
non é a páxina do catálogo. As ligazóns das navegacións abren a entrada de cada
sección sen copiar consulta, fragmento nin ruta, funcionan sen JavaScript e non
substitúen a ligazón de volta ao catálogo do detalle. O selector de idioma do
detalle leva á mesma ruta no idioma elixido (`/rutas/`, `/es/rutas/`,
`/en/routes/`, `/fr/itineraires/` ou `/de/routen/`); no catálogo, despois da hidratación,
conserva tamén a consulta e o fragmento do enderezo actual. O menú ábrese sen
JavaScript; despois da hidratación péchase tamén con `Escape` ou ao premer fóra.

Os filtros aplicados compártense na URL do catálogo con `bbox` e
`maxDurationMinutes` ([parámetros](../explanation/route-navigation.md)). Despois
da hidratación, e antes da primeira petición, o compoñente le eses parámetros,
envíaos en cada páxina xunto co cursor e mostra a duración no selector; a
carcasa xerada nunca depende da consulta. Un parámetro mal formado non se
aplica, anúnciase cun aviso propio e retírase da URL substituíndo a entrada
actual do historial, sen perder o outro filtro nin as claves alleas e sen
mover o foco. Cada cambio de duración tamén substitúe a entrada actual, polo
que Atrás non percorre as escollas. Cunha zona aplicada, un resultado baleiro
indica que non hai rutas nesa zona, coa duración escollida se a hai. A
recarga ou unha ligazón compartida volven cargar o catálogo completo. Ao volver
dunha ruta aberta desde o catálogo na mesma lapela, tanto co botón Atrás
como coa ligazón visible do detalle, reaparecen as rutas cargadas, a
continuación pendente e a posición sen pedir nada
([volver ao catálogo](../explanation/route-navigation.md#volver-ao-catálogo)).
`npm --prefix web run verify-static` comproba os metadatos de idioma e que a
carcasa non contén feitos nin ligazóns de rutas. A única excepción admitida é
o armazón exacto do sitio no idioma do catálogo: a cabeceira, con Rutas
marcada como páxina actual e o selector cara ao catálogo dos demais idiomas publicados, e o
pé. As súas dúas navegacións son as únicas permitidas: calquera outra, outra
lingua ou unha ligazón engadida fai fallar a comprobación, e o resto do
documento segue sen poder levar listas, feitos nin ligazóns de detalle.

As portadas `/`, `/es/`, `/en/`, `/fr/` e `/de/` son páxinas propias con canónica propia: presentan o
servizo, ofrecen «Escoller unha ruta» e «Consultar un punto», un acceso
secundario a Observacións e unha nota enlazada á metodoloxía. Non redirixen nin
consultan a API.

`RouteDetail.vue` amosa os feitos editoriais dunha ruta: nome, descrición,
duración exacta (845 minutos son 14 h 5 min, sen redondear nin substituír as
rutas de máis de 12 horas), distancia, desnivel, data rexistrada da última
revisión do acceso (`5/9/2026`, sen desprazamento horario) e atribución
pública, sempre como texto e cunha ligazón ao catálogo do seu idioma. A data
de revisión non garante o acceso actual nin a seguridade. Despois dos feitos
monta `RouteEvaluationSummary.vue`. Unha publicación estática da mesma ruta
móstrase antes de JavaScript; en todos os casos pide unha soa vez
`getRouteEvaluation` ao abrir e só amosa a ruta se a resposta trae xuntos a
ruta pedida e un token de publicación válido, que substitúen á vez os feitos e
a valoración. Se o token difire do amosado, a liña de estado indica que se
cargou a publicación vixente. Unha valoración con `temporary_failure` ou
inválida non impide amosar a ruta e ofrece o seu propio reintento. Un
identificador que non é UUID, 400 ou 404 producen a mesma páxina xenérica de
ruta non dispoñible; 500, 503, un fallo de transporte ou unha resposta
inválida ofrecen «Reintentar», sen detalles. O reintento é explícito, mantén
o foco no botón mentres carga e despois pásao ao título da ruta ou á mensaxe
de non dispoñible só se o visitante segue no botón; a carga inicial nunca
move o foco. Cambiar de ruta ou desmontar cancela a petición, retira os feitos
anteriores e fai inertes as respostas e movementos de foco atrasados.

`RouteEvaluationSummary.vue` presenta, baixo o seu propio título e cunha liña
de estado propia, unha valoración xa recoñecida pola páxina que o monta. Cando
hai valoración, amosa por separado a duración editorial exacta e a duración
valorada, o teito en horas (220 minutos son 3 h 40 min e 4 h). Con `ready`
agrupa as xanelas candidatas polo día do seu inicio en Europe/Madrid e lista
as do día escollido, cada unha por separado e na orde do seu inicio, coa data e a hora en Europe/Madrid e a súa diferenza con UTC
(`domingo, 25/10/2026, 02:00 (UTC+01:00)`), a data do final se remata noutro
día, a categoría en texto e a condición limitante principal só se a resposta
a trae. Se ningunha é favorable anúnciao e segue amosándoas todas; unha
valoración incompleta indica que faltan datos necesarios, non mal tempo. Sen
execución, sen horizonte, con horizonte insuficiente ou cunha duración de
máis de 12 horas redondeadas explica a causa sen xanelas nin reintento, e
nunca substitúe a ruta por unha xanela máis curta. Un fallo temporal da
valoración ou unha valoración inválida ofrecen «Reintentar»: o compoñente só
emite a petición, e mentres o reintento está pendente o botón segue montado
e enfocable, anuncia a carga e non emite de novo. Quen o monta fai a consulta
e decide o foco. As categorías enténdense sen cor: `hikingevaluation/CategoryMark.vue`
acompaña cada etiqueta vixente dunha icona e unha forma propias (círculo
recheo para Favorable, rombo medio recheo para Mixta, cadrado con aspa para
Desfavorable e contorno descontinuo para a valoración incompleta), que tamén
usan os indicadores das condicións. As xanelas do día escollido van baixo un
encabezado `h3` coa data e, unha soa vez, a diferenza con UTC, para que a
lectura e a impresión comecen polas xanelas e a súa categoría antes do panel
de condicións.

Un selector nativo co rótulo «Día» ofrece só as datas con xanelas, tamén cando
hai unha soa, e escolle inicialmente o día válido da ligazón ou, se non o hai ou non
ten xanelas, o primeiro, sen mover o foco. Cambiar o día filtra ao momento a
valoración actual, sen consulta nin estado de carga, escribe o día en `date`
substituíndo a entrada actual do historial
([día do detalle](../explanation/route-navigation.md#día-do-detalle)), deixa o
foco no selector e anuncia nunha liña de estado propia o día e o
número de xanelas amosadas. O aviso de que ningunha xanela é favorable
refírese sempre á valoración completa. Unha nova valoración conserva o día
escollido se aínda ten xanelas; se non, amosa o primeiro e anuncia que o
anterior xa non as ten. Sen xanelas desaparecen o selector e a lista.

`hikingevaluation/CandidateMasterDetail.vue`, compartido con Localizacións,
compón as xanelas do día como Master-Detail: `WindowTimeline` (un grupo de
botóns de opción con frechas, Inicio e Fin) e unha lista compacta de botóns
cunha liña por xanela (horas sen data, marca de categoría e condición limitante
principal se existe) escollen a única xanela detallada. Inicialmente escóllese
a primeira favorable ou, se non hai, a primeira do día; unha nova valoración
volve á escolla inicial. Escoller non fai ningunha consulta nin move o foco, e
sen JavaScript o HTML conserva a lista e o detalle da xanela inicial.
`CandidateConditions.vue` é ese panel, nomeado polas horas da xanela, e amosa
nunha grella de dúas por dúas os catro indicadores de condición sempre na orde
precipitación, vento, temperatura e luz diurna, coa súa categoría en texto e
o valor principal da peor observación destacado se a resposta a trae; a
categoría cos datos dispoñibles só aparece cando falta algún dato nese
indicador ou a súa categoría é incompleta. Se non hai peor observación, dio,
sen inventar valor, punto nin instante. Os valores van en mm de precipitación
horaria, km/h coa dirección en graos se existe, e °C, co formato numérico do
idioma e ata 17 cifras significativas para conservar os valores de dobre precisión,
sen redondeo nin conversión adicionais; cero e temperaturas negativas
son valores reais. Cada punto nómease pola súa orde editorial («punto 1») e
cada instante en forma breve na hora de Europe/Madrid (`ás 13:00 · punto 2`),
sen repetir a data nin a diferenza con UTC do día; na luz diurna
amósanse o instante valorado, a saída e a posta do sol, ou, se a xanela
remata na data UTC seguinte sen información solar do día de inicio, ese
motivo en lugar das horas do sol. Cada ausencia aparece
xunto ao seu indicador co punto, o instante (ou a data solar UTC na luz
diurna, sen convertela nun día local) e a causa subministrada, descrita como
dato non dispoñible e nunca como mal tempo. A condición limitante principal
só aparece, coa súa evidencia, se a resposta a trae; os indicadores empatados
seguen visibles coa súa categoría. Un bloque separado de neve amosa as cotas,
as cotas non dispoñibles e os avisos informativos de cota próxima ao punto,
explica que non cambian a categoría e que a falta de avisos non quere dicir
que non haxa neve; se non hai lecturas, cotas non dispoñibles nin avisos, ocupa
unha soa liña discreta sen inventar ningún achado.

`RouteForecastContext.vue` indica que consulta e que execución produciron a
valoración amosada. Sempre amosa o instante da consulta e, só cando o
resultado avaliou unha execución, o modelo, a malla, o instante de referencia
da execución e a súa antigüidade no momento da consulta, en horas, minutos e
segundos (estes poden levar decimais truncados, nunca arredondados cara
arriba). Os instantes van en Europe/Madrid con data, hora e diferenza con
UTC. A antigüidade é a que deu o servidor e non avanza mentres a páxina está
aberta; o aviso de execución antiga só aparece se a resposta o trae, coa súa
propia antigüidade. Se non houbo execución, dio en lugar de tomar a doutra
valoración. O botón «Actualizar predición» («Actualizar predicción») só emite
a petición: mentres se actualiza segue montado e enfocable, con
`aria-disabled`, non emite de novo e anuncia que se amosa a consulta anterior;
despois anuncia o éxito ou o fallo, e tras un fallo o mesmo botón ofrece
«Reintentar». Quen o monta fai a consulta e decide o foco; pode retirar o
botón cando outro reintento xa cobre o resultado.
`RouteMethodology.vue` é un despregable nativo, pechado ao comezo, titulado
«Como valoramos as condicións» («Cómo valoramos las condiciones»). Indica a
política de `appliedPolicyVersion` e, só para `hiking-v1`, unha táboa cos
límites exactos de precipitación, vento, temperatura e luz diúrna, a
conversión e o redondeo do vento, a data solar UTC, a valoración de toda a
xanela en todos os puntos, a precedencia das categorías e o carácter
informativo dos avisos. Unha versión descoñecida conserva o seu identificador
e indica que os seus criterios non están dispoñibles, sen atribuírlle os de
`hiking-v1`. Sen política aplicada, describe a política documentada sen
afirmar que se usase. Identifica MeteoGalicia (MeteoSIX) e só a execución da
valoración amosada, e lembra sempre que a predición é unha estimación incerta
que non certifica a seguridade nin o acceso actual. Abrilo non fai peticións
nin anuncia o contido; quen o monta controla o estado con `v-model:open`.
A táboa desprázase dentro da súa propia rexión etiquetada e enfocable, de modo
que a 320 px conserva todas as celas sen desprazar a páxina en horizontal.
`npm --prefix web run test:detail-static` próbao en Chromium sobre a saída
xerada: o resumo chega despois da hidratación tanto nas páxinas estáticas
coma nas carcasas, e a saída xerada nunca contén datos da predición.

As ligazóns de detalle apuntan a `/rutas/{id}/`, `/es/rutas/{id}/`, `/en/routes/{id}/`, `/fr/itineraires/{id}/` e `/de/routen/{id}/`, cuxas
páxinas montan `RouteDetailPage.vue`, que toma o identificador da URL e presenta `RouteDetail.vue`; véxase
[detalle dunha ruta](../explanation/route-detail.md). A construción xeral do
sitio non as xera; `npm --prefix web run build:routes` produce as páxinas de
todas as rutas publicadas e as carcasas de carga nunha versión local, como
explica [xerar as páxinas estáticas das rutas](../how-to/generate-route-pages.md).

## Garda de dispoñibilidade

O servidor estático serve cada documento ou carga útil de detalle só despois
de preguntar á API se a ruta segue dispoñible.
[`deploy/caddy/route-guard.caddy`](../../deploy/caddy/route-guard.caddy)
chama a `GET /internal/route-availability?route={id}`, que
[`internal/routeexperience/availability`](../../internal/routeexperience/availability)
responde cunha lectura fresca da revisión pública: 204 co token de publicación
da revisión vixente, 404 xenérico se a ruta non existe, está retirada ou o seu
permiso caducou, e 503 se non pode verificalo.
O prazo esgotado antes da resposta produce 503 mesmo se a lectura devolveu
que a ruta non está dispoñible.
A garda serve o artefacto dese token; se aínda non existe serve a carcasa de carga, e nunca serve o
artefacto dunha revisión substituída, retirada ou caducada aínda que siga no
disco. Unha substitución, retirada ou caducidade aplícase na seguinte petición,
sen rexenerar nin reconciliar. O punto non pertence ao contrato público: a API
só o monta se `HTTP_ADDR` é unha IP literal de loopback, só responde a pares de
loopback e a garda nega `/internal` desde fóra. A xeración dos artefactos
explícase en [xerar as páxinas estáticas das rutas](../how-to/generate-route-pages.md);
o repositorio non inclúe un procedemento de despregamento da garda nin do sitio.

Volver á [documentación](../README.md).
