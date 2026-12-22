# Cartografía das rutas

[English](../en/explanation/route-cartography.md)

O detalle dunha ruta pode amosar o trazado completo sobre a cartografía oficial do Instituto Geográfico Nacional (IGN), e o catálogo mostra marcadores aproximados e busca por zona. Os mapas son un complemento: todo o necesario para escoller ruta e xanela segue en HTML aínda que non carguen.

## Biblioteca e estilo

O cliente fixa [MapLibre GL JS](https://maplibre.org/maplibre-gl-js/docs/) `6.12.0` en `web/package.json` (BSD-3-Clause; dependencias MIT, ISC ou BSD). O estilo por defecto é o Mapa Ciudadano do IGN ([estilos vectoriais](https://www.ign.es/web/estilos-de-los-servicios-de-teselas-vectoriales)):

```text
https://vt-mapabase.idee.es/files/styles/mapaBase_scn_color1_CNIG.json
```

Descarga teselas vectoriais, iconas e fontes de `vt-mapabase.idee.es` e relevo de `xyz-mdt.idee.es`. A ruta debúxase nunha capa propia por riba sen modificar o estilo.

## Trazado

`web/app/routeexperience/route-map-track.ts` valida a xeometría `track` antes de debuxala: `LineString` con polo menos dúas posicións `[lonxitude, latitude]` finitas en `[-180, 180]` × `[-90, 90]`. Consérvanse todos os vértices sen simplificación (tolerancia GeoJSON a cero). Se o trazado non é válido, o mapa queda indispoñible sen pedir cartografía, pero os datos e xanelas seguen intactos.

## Carga ao abrir

`RouteDetailMap.vue` reserva a altura do mapa no HTML xerado (sen desprazamentos de deseño) xunto co aviso de conexión co IGN e o recoñecemento. Sen JavaScript, `<noscript>` explica que todo segue no texto. Ao hidratar, carga só unha vez; se falla, aparece «Reintentar mapa» con `aria-disabled` durante o intento (sen reintentos automáticos nin movementos de foco automáticos). En pantallas anchas os datos van á esquerda e o mapa á dereita.

O mapa pertence á publicación actual: mesmo token conserva mapa e vista; outro token ou outra ruta elimínao e abre un novo. Se un fallo ou substitución elimina un control enfocado, o foco pasa ao botón de reintento ou ao título do bloque.

## Carga, erro e liberación

`route-map.ts` carga MapLibre de forma diferida a través de `web/app/cartography/map-library.ts` (fronteira compartida), sen rotación nin inclinación e con xesto cooperativo táctil (a roda do rato despraza a páxina; fan falta dous dedos para mover o mapa).

O límite de carga é de 15 segundos (importación incluída). Falla ante erro de WebGL, recursos obrigatorios ou timeout, amosando só unha categoría segura. Os erros de `raster-dem` (relevo) tolérense porque o IGN emite desaxustes de dimensión que non impiden ver o mapa nin a ruta. Ao pechar a sesión límpanse mapa, subscricións e temporizador; o worker compartido queda inactivo para reutilización (`?worker&url`).

## Sesión do mapa do catálogo

`catalogue-map.ts` usa a mesma biblioteca, estilo, límite de 15 s e tolerancia de relevo. Cada ruta cargada ten un marcador aproximado no centro da súa caixa (`[(oeste + leste) / 2, (sur + norte) / 2]`, vía `catalogue-map-geometry.ts`); pode non caer sobre a pista nin dentro da zona buscada. Os marcadores son botóns HTML escapados (nunca HTML cru) que seleccionan e desprazan a táboa á fila correspondente (`aria-pressed`). Só se comunican movementos da persoa usuaria.

## Bloque do mapa do catálogo

`RouteCatalogueMap.vue` avisa de que os marcadores son aproximados e só cobren as rutas cargadas. Mover o mapa non recarga resultados: «Buscar nesta zona» aplica a área visible, e «Ver toda Galicia» quítaa (dispoñible mesmo sen mapa cando hai zona aplicada). Cada marcador e botón de zoom mide `44 × 44 px` (o seleccionado destaca con tamaño e anel escuro). No tema escuro só se inverten as iconas dos botóns; a cartografía mantense clara. Se o mapa estaba listo ao saír cara a unha ruta, lémbranse centro e zoom para volver na mesma lapela.

## Mapa da consulta dunha localización

As entradas de localización comparten `map-library.ts`, estilo, aviso IGN, límite de 15 s, tolerancia `raster-dem` e `useMapFocus.ts` ([mapa opcional](location-consultation.md#mapa-opcional)). A súa sesión `location-map.ts` distingue o marcador confirmado do borrador preparado (decorativos e non arrastrables). Recentra só ao cambiar o confirmado; un clic ou toque no mapa prepara un punto nos campos sen confirmalo.

## Configuración

`NUXT_PUBLIC_ROUTE_MAP_STYLE_URL` substitúe `runtimeConfig.public.routeMapStyleUrl` para todos os mapas do sitio en tempo de build (cambiala obriga a reconstruír as páxinas estáticas). Consulta as [variables de ambiente](../reference/environment.md).

## Recoñecemento

Os produtos do IGN úsanse baixo [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/deed.es) segundo a [política de datos](https://www.ign.es/web/ign/portal/politica-datos) e as [condicións da licenza](http://www.ign.es/resources/licencia/Condiciones_licenciaUso_IGN.pdf). Como o estilo non inclúe atribución propia, a páxina amosa en HTML «© Instituto Geográfico Nacional, CC BY 4.0 scne.es» coas ligazóns correspondentes.

## Privacidade e rede

O HTML xerado non descarga MapLibre nin chama ao IGN: só ocorre tras hidratar. O IGN recibe IP e teselas da zona mirada, nunca nomes de rutas, IDs internos, tokens de publicación nin identificadores de pronóstico. Non hai xeolocalización, proxy, caché offline nin consentimento gardado. A vista e a selección só se lembran na memoria da lapela para volver ao catálogo ([navegación](route-navigation.md)).

Volver ás [explicacións](README.md).
