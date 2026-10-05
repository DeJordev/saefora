# Cartografía do detalle dunha ruta

O detalle dunha ruta pode mostrar o trazado completo sobre a cartografía
oficial do Instituto Geográfico Nacional (IGN). O mapa é unha axuda para
entender o percorrido: toda a información necesaria para escoller unha ruta e
unha ventana segue dispoñible en HTML aínda que o mapa non cargue.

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
