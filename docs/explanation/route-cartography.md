# Cartografía do detalle dunha ruta

O detalle dunha ruta pode mostrar o trazado completo sobre a cartografía
oficial do Instituto Geográfico Nacional (IGN). O mapa é unha axuda para
entender o percorrido: toda a información necesaria para escoller unha ruta e
unha xanela segue dispoñible en HTML aínda que o mapa non cargue.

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

## Activación

`web/app/routeexperience/RouteDetailMap.vue` mostra o bloque «Mapa da ruta».
Antes de activalo, tamén no HTML xerado, explica que o mapa contacta cos
servidores do IGN e ofrece o botón «Mostrar mapa»; non carga nada ata que a
persoa o preme. O botón segue no mesmo sitio e co foco mentres o mapa carga e
despois de cargar, marcado con `aria-disabled`, así que só hai un intento á
vez. Unha liña de estado educada anuncia a carga, o mapa listo ou o fallo. Se
falla, o mesmo botón pasa a «Reintentar mapa» e abre unha sesión nova; non hai
reintentos automáticos. O foco nunca entra no mapa ao activalo.

O mapa pertence á publicación que se mostra. Unha publicación co mesmo token
consérvao coa súa vista; outro token ou outra ruta elimínao e volve pedir a
activación, para que un trazado anterior nunca quede xunto a datos novos. Se o
fallo ou a substitución eliminan un control do mapa que tiña o foco, o foco
volve ao botón, pero nunca se lle quita a outro control. O recoñecemento do
IGN vai en HTML fóra do mapa: «© Instituto Geográfico Nacional, CC BY 4.0
scne.es», con ligazóns a scne.es e á política de datos.

## Carga, erro e liberación

`web/app/routeexperience/route-map.ts` abre unha sesión de mapa. Por medio de
`map-library.ts`, a fronteira de MapLibre que comparten os mapas de rutas,
importa MapLibre e a súa folla de estilos só nese momento, crea o mapa centrado en
Galicia e, cando o estilo carga, engade o trazado como unha fonte GeoJSON
propia cunha liña de cor intensa sobre un bordo claro. Despois encádrao todo
de vez, sen animación. A sesión só se dá por lista cando a ruta xa está
debuxada, os seus datos cargaron e o mapa renderizou. Non agarda a que carguen
todas as fontes do estilo: as teselas de relevo con tamaños distintos poden
impedir que MapLibre as dea por cargadas.

O mapa non xira nin se inclina e a roda do rato despraza a páxina, non o
mapa. Nos dispositivos táctiles o xesto é cooperativo: un dedo despraza a
páxina e fan falta dous para mover o mapa.

Hai un límite de 15 segundos desde a activación, importación incluída. Se a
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

## Configuración

A URL do estilo é configuración de despregamento:
`NUXT_PUBLIC_ROUTE_MAP_STYLE_URL` substitúe o valor por defecto de
`runtimeConfig.public.routeMapStyleUrl`. As páxinas son estáticas, así que o
valor queda incluído ao xeralas: cambialo require volver construír o cliente e
as páxinas das rutas. Nunca se le de datos dunha ruta, de parámetros da URL nin
doutra entrada da persoa usuaria. Consulta as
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

Antes de activar o mapa non se descarga o código de MapLibre nin se fai ningún
pedido aos servidores de cartografía. Activalo revela a eses servidores os
metadatos normais dunha conexión, como o enderezo IP, e as coordenadas das
teselas revelan a zona que se mira. Non se envían nomes nin identificadores de
rutas, tokens de publicación nin identificadores de pronóstico. Non hai
xeolocalización, proxy, caché fóra de liña nin consentimento gardado.

Volver ás [explicacións](README.md).
