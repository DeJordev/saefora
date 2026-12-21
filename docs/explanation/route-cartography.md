# Cartografía das rutas

O detalle dunha ruta pode mostrar o trazado completo sobre a cartografía
oficial do Instituto Geográfico Nacional (IGN), e o catálogo, marcadores
aproximados das rutas cargadas e unha busca explícita por zona. Os mapas son
unha axuda: toda a información necesaria para escoller unha ruta e unha
xanela segue dispoñible en HTML aínda que non carguen.

## Biblioteca e estilo

O cliente usa [MapLibre GL JS](https://maplibre.org/maplibre-gl-js/docs/)
`6.12.0`, fixada exactamente en `web/package.json`, coa súa folla de estilos e
os seus tipos. A licenza é BSD-3-Clause e as dependencias que engade son MIT,
ISC ou BSD.

O estilo por defecto é o Mapa Ciudadano en cor publicado polo IGN entre os
seus [estilos de teselas vectoriais](https://www.ign.es/web/estilos-de-los-servicios-de-teselas-vectoriales):

```text
https://vt-mapabase.idee.es/files/styles/mapaBase_scn_color1_CNIG.json
```

O estilo descarga teselas vectoriais, iconas e tipos de letra de
`vt-mapabase.idee.es` e un modelo dixital do terreo de `xyz-mdt.idee.es`. A
ruta debúxase como unha capa propia por riba do estilo, que se usa sen
modificar.

## Trazado

O mapa usa a xeometría `track` que xa trae o detalle publicado, sen pedir
outra. `web/app/routeexperience/route-map-track.ts` recoñéceo antes de
debuxalo: ten que ser un `LineString` con polo menos dúas posicións
`[lonxitude, latitude]` finitas, con lonxitudes entre −180 e 180 e latitudes
entre −90 e 90. Consérvanse todos os vértices na súa orde, coa tolerancia de
simplificación da fonte GeoJSON de MapLibre fixada a cero, e
a extensión calcúlase con todos eles, tamén cando o trazado non ten largura nun
eixe. Se o trazado non é válido, o mapa non está dispoñible e non se fai ningún
pedido de cartografía, pero os datos da ruta e as xanelas seguen igual: este
recoñecemento non forma parte do da publicación.

## Carga ao abrir

`web/app/routeexperience/RouteDetailMap.vue` mostra o bloque «Mapa da ruta».
O HTML xerado xa trae o aviso de que o mapa contacta cos servidores do IGN, o
recoñecemento e o espazo do mapa coa súa altura reservada, así que a carga non
despraza a páxina; sen JavaScript, un `<noscript>` indica que o mapa o
necesita e que toda a información segue no texto. Ao hidratar, o mapa carga
só, unha vez, sen botón previo. Unha liña de estado educada anuncia a carga, o
mapa listo ou o fallo; reserva o alto desas mensaxes de carga e de mapa listo,
para que tampouco despracen a páxina. Se falla, aparece o botón «Reintentar mapa», que abre
unha sesión nova; non hai reintentos automáticos. Desde ese primeiro fallo o
botón queda no mesmo sitio, marcado con `aria-disabled` mentres carga, así que
só hai un intento á vez e non perde o foco. Nin a carga nin o fallo
automáticos moven o foco.

Na pantalla ancha o detalle colócase en dúas columnas: os datos da ruta á
esquerda e o mapa á dereita; en pantallas estreitas van un tras outro.

O mapa pertence á publicación que se mostra. Unha publicación co mesmo token
consérvao coa súa vista; outro token ou outra ruta elimínao e carga un novo,
para que un trazado anterior nunca quede xunto a datos novos. Se o fallo ou a
substitución eliminan un control do mapa que tiña o foco, o foco vai ao botón
de reintento se existe ou, se non, ao título do bloque, pero nunca se lle
quita a outro control. O recoñecemento do
IGN vai en HTML fóra do mapa: «© Instituto Geográfico Nacional, CC BY 4.0
scne.es», con ligazóns a scne.es e á política de datos.

## Carga, erro e liberación

`web/app/routeexperience/route-map.ts` abre unha sesión de mapa. Por medio de
`web/app/cartography/map-library.ts`, a fronteira de MapLibre que comparten
todos os mapas do sitio, importa MapLibre e a súa folla de estilos só nese momento, crea o mapa centrado en
Galicia e, cando o estilo carga, engade o trazado como unha fonte GeoJSON
propia cunha liña de cor intensa sobre un bordo claro. Despois encádrao todo
de vez, sen animación. A sesión só se dá por lista cando a ruta xa está
debuxada, os seus datos cargaron e o mapa renderizou. Non agarda a que carguen
todas as fontes do estilo: as teselas de relevo con tamaños distintos poden
impedir que MapLibre as dea por cargadas.

O mapa non xira nin se inclina e a roda do rato despraza a páxina, non o
mapa. Nos dispositivos táctiles o xesto é cooperativo: un dedo despraza a
páxina e fan falta dous para mover o mapa.

Hai un límite de 15 segundos desde o inicio da carga, importación incluída. Se a
importación ou a creación do mapa fallan (por exemplo, sen WebGL), se un
recurso da cartografía dá erro, se se perde o contexto WebGL ou se se esgota
o tempo, a sesión elimina o mapa e comunica só unha categoría de fallo, nunca a
mensaxe nin a URL do servidor. Un erro posterior a estar listo tamén elimina o
mapa. Non hai reintentos automáticos.

A excepción son os erros das fontes de relevo (`raster-dem`) do estilo,
recoñecidas polo tipo e non polo nome. O relevo oficial do IGN emite erros
como «dem dimension mismatch» entre teselas veciñas que non impiden ver o
mapa nin o trazado, así que non fan fallar a sesión. O documento do estilo, as
teselas vectoriais, as iconas, os tipos de letra e a propia ruta seguen sendo
obrigatorios.

Pechar a sesión elimina o mapa unha soa vez xunto coas súas subscricións e o
temporizador, e MapLibre libera o seu observador de tamaño. O seu único
traballador compartido segue vivo mentres dura a páxina unha vez cargada a
biblioteca, porque o xestor de texto de dereita a esquerda de MapLibre retén o
grupo de traballadores; queda inactivo, sen pedidos, e abrir outro mapa
reutilízao. Unha petición xa enviada pode completarse igual. O traballador
impórtase con `?worker&url`, como indica MapLibre para Vite: depende dun
módulo irmán que unha copia simple do ficheiro deixaría fóra. A
importación dinámica non se pode cancelar, pero se remata despois de pechar a
sesión non crea ningún mapa.

## Sesión do mapa do catálogo

`web/app/routeexperience/catalogue-map.ts` abre a sesión do mapa do catálogo
coa mesma biblioteca, o mesmo estilo e a mesma interacción, sen copias do
mundo. Comeza sobre Galicia ou, se hai unha área aplicada, encádraa unha vez
sen animación. Está lista cando o estilo cargou e o mapa renderizou, aínda que
non haxa rutas; os fallos, o límite de 15 segundos, a tolerancia ao relevo e a
liberación seguen as regras do detalle, e liberar a sesión elimina tamén os
marcadores.

Cada ruta das páxinas xa cargadas ten un marcador aproximado no punto medio da
caixa do seu trazado completo, `[(oeste + leste) / 2, (sur + norte) / 2]`
segundo `catalogue-map-geometry.ts`. Ese punto pode non estar sobre a ruta nin
dentro da zona buscada, aínda que o trazado a cruce. Unha caixa degradada nun
eixe ou nos dous segue tendo marcador; unha caixa non finita, fóra de rango ou
invertida non o ten, e a súa fila da táboa consérvase. Non se piden detalles nin
trazados das rutas.

Os marcadores son botóns HTML co nome da ruta como texto no seu idioma e unha
nota de posición aproximada; nunca se insire o nome como marcado. Os marcadores
coincidentes seguen sendo botóns separados na orde das rutas. Activar un só
avisa ao catálogo, que leva a táboa á páxina desa ruta e destaca a súa fila;
a selección amósase con `aria-pressed`, e nin seleccionar nin cargar máis
bloques move o mapa.

A sesión só comunica os movementos que fai a persoa, non os propios. A zona
visible convértese nunha área de petición oeste, sur, leste e norte sen
redondear, limitada aos rangos ±180° e ±90°; se non é finita, non ten extensión
positiva ou cruza o antimeridiano, non hai área válida. A sesión nunca pide
rutas por si mesma.

## Bloque do mapa do catálogo

`RouteCatalogueMap.vue` presenta o mapa do catálogo coas mesmas regras de
carga ao abrir, aviso, espazo reservado, foco, reintento e recoñecemento do
IGN ca o mapa do detalle. Cando está activo explica en HTML que os marcadores son aproximados e
que só representan as rutas cargadas, avisa se quedan páxinas por cargar e se
algunha ruta cargada non ten posición aproximada.

Mover ou achegar o mapa non cambia os resultados: só indica que o mapa mostra
unha zona distinta da usada para eles. «Buscar nesta zona» («Buscar en esta
zona») aplica a zona visible; se esa vista non forma unha área válida, explícao
e conserva os resultados. Mentres non se aplica ningunha zona, o bloque indica
que os resultados inclúen todas as rutas, non só as visibles. «Ver toda
Galicia» devolve o mapa á vista inicial e, se había unha zona aplicada,
quítaa, tamén se a biblioteca aínda está cargando; segue dispoñible sen o mapa sempre que haxa unha zona aplicada. Os dous
controis seguen montados mentres a súa petición se resolve, así que conservan o
foco. Cada marcador é un obxectivo de 44 × 44 px co punto visible no centro;
un marcador seleccionado ten o punto máis grande e un anel escuro, non só outra
cor.

Os dous mapas teñen unha altura acotada e previsible, a roda do rato despraza
a páxina e os botóns de achegar e afastar miden 44 × 44 px, levan as cores e o
foco do sitio e as etiquetas do idioma activo. No tema escuro só se inverten
as iconas deses botóns: a cartografía do IGN mantense clara e nunca se
inverte.

Só un mapa listo comunica o seu centro e o seu zoom para unha volta na mesma
lapela. Con esa vista o bloque crea de novo o mapa nela, en vez de encadrar a
zona aplicada, e sen mover o foco: o espazo do mapa xa está no primeiro
renderizado, así que o enrutador recupera o desprazamento sobre a disposición
final. Se esa recreación falla, o reintento xa non usa a vista gardada.

## Mapa da consulta dunha localización

As entradas de localización ofrecen un mapa opcional do punto confirmado,
descrito na [consulta dunha localización](location-consultation.md#mapa-opcional).
Comparte con estes mapas a fronteira `web/app/cartography/map-library.ts`, o
estilo, o aviso de conexión co IGN, a carga ao abrir con altura reservada, o
botón de reintento tras un fallo, o límite de 15 segundos, a tolerancia ao relevo e o
recoñecemento en HTML. A súa sesión, `web/app/locationexperience/location-map.ts`,
é propia da localización: non usa o trazado nin os marcadores das rutas. O
retorno do foco ao botón de reintento ou ao título compárteo cos mapas das rutas en
`web/app/cartography/useMapFocus.ts`, que agarda ao final da tarefa actual
antes de esquecer un foco que o navegador dá por saído sen destino mentres o
mapa retira o control enfocado. Distingue polo contorno o marcador do punto confirmado e o do punto
preparado nos campos; ambos son decorativos e non se poden arrastrar. Recentra
sen animación só cando cambia o punto confirmado; o preparado nunca move a
vista. Un clic ou toque no mapa listo prepara un punto nos campos sen
confirmalo, despois do intervalo de dobre toque de MapLibre, e os xestos de
vista non preparan nada. Nada disto cambia os mapas das rutas.

## Configuración

A URL do estilo é configuración de despregamento:
`NUXT_PUBLIC_ROUTE_MAP_STYLE_URL` substitúe o valor por defecto de
`runtimeConfig.public.routeMapStyleUrl`, que usan todos os mapas do sitio, tamén
o das entradas de localización, malia o nome. As páxinas son estáticas, así que
o valor queda incluído ao xeralas: cambialo require volver construír o cliente
e as páxinas. Nunca se le de datos dunha ruta ou dun punto, de parámetros da
URL nin doutra entrada da persoa usuaria. Consulta as
[variables de ambiente](../reference/environment.md).

## Recoñecemento

Os produtos e servizos do IGN úsanse baixo unha licenza compatible con
[CC BY 4.0](https://creativecommons.org/licenses/by/4.0/deed.es) segundo a
[política de datos do IGN](https://www.ign.es/web/ign/portal/politica-datos) e
as [condicións da licenza](http://www.ign.es/resources/licencia/Condiciones_licenciaUso_IGN.pdf).
Esa política pide a mención «© Instituto Geográfico Nacional» e as condicións
admiten a fórmula abreviada «CC BY 4.0 scne.es», co texto ligado ao sitio
correspondente. O estilo non trae atribución propia nas súas fontes, así que a
páxina mostra as dúas mencións en HTML, fóra do mapa, e enlaza a política de
datos. Se o estilo engade a súa propia atribución, consérvase.

## Privacidade e rede

O HTML xerado non descarga o código de MapLibre nin fai ningún pedido aos
servidores de cartografía; faino o navegador ao hidratar a páxina, que revela
a eses servidores os
metadatos normais dunha conexión, como o enderezo IP, e as coordenadas das
teselas revelan a zona que se mira. Non se envían nomes nin identificadores de
rutas, tokens de publicación nin identificadores de pronóstico. Non hai
xeolocalización, proxy, caché fóra de liña nin consentimento gardado.

O mapa do catálogo segue as mesmas regras: os marcadores constrúense coas
rutas xa recibidas da API pública e os servidores de cartografía só ven as
teselas da zona mirada. A vista e a ruta seleccionada non entran na URL nin en
ningún almacenamento; só a memoria da lapela as conserva para a volta descrita
na [navegación](route-navigation.md), e esa volta crea de novo o mapa nesa
vista.

Volver ás [explicacións](README.md).
