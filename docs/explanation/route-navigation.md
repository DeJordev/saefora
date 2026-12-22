# Navegación compartible das rutas

[English](../en/explanation/route-navigation.md)

As ligazóns do catálogo e do detalle recollen o que estás a consultar para poder compartilo ou volver a el. O idioma e o ID da ruta van no camiño (`/rutas/`, `/es/rutas/`, `/en/routes/`, `/fr/itineraires/`, `/de/routen/` e os seus `{id}/`); os filtros van nos parámetros que valida `web/app/routeexperience/navigation-query.ts`.

## Parámetros

| Páxina | Parámetro | Forma | Por defecto |
|---|---|---|---|
| Catálogo | `bbox` | `oeste,sur,leste,norte` en graos WGS 84 | sen filtro de zona |
| Catálogo | `maxDurationMinutes` | `120`, `240`, `360` ou `480` | calquera duración |
| Detalle | `date` | `AAAA-MM-DD` | primeiro día dispoñible |

`bbox` segue as regras da API (catro decimais finitos, rangos válidos, oeste < leste, sur < norte, sen cruzar o antimeridiano). `maxDurationMinutes` admite ceros á esquerda pero só eses catro valores. `date` é unha data real de calendario en `Europe/Madrid`, nunca UTC. Os valores por defecto non se escriben na URL.

## Parámetros non válidos

Cada parámetro valídase por separado: un `bbox` malo non descarta unha duración válida nin ao revés. Un parámetro documentado baleiro, sen valor ou repetido ignórase cun aviso localizado e a URL corríxese con `replaceState`. As claves descoñecidas consérvanse pero non entran en estado nin van á API. As ligazóns xeradas nunca levan cursores, IDs internos nin destinos arbitrarios.

## Zona do catálogo desde o mapa

Mover ou achegar o mapa non escribe a URL nin pide rutas. «Buscar nesta zona» aplica a área visible como `bbox` (conservando duración e claves alleas), esquece a orixe de retorno e recarga desde a primeira páxina sen cursor. «Ver toda Galicia» só quita `bbox`. Cambiar a duración usa a zona aplicada, non unha vista pendente. As respostas obsoletas descártanse.

## Día do detalle

O detalle le `date` ao abrir e aplícao coa primeira valoración que responde polo horizonte (os fallos temporais non contan). Se a data é inválida ou xa non ten xanelas, amósase o primeiro día dispoñible cun aviso; se non hai xanelas, consérvase a data válida para unha actualización posterior e retírase a mal formada.

A partir de aí, a URL reflicte sempre o día visible. Cambiar de día usa `replaceState` (así Atrás sae da ruta en vez de percorrer días) e non fai peticións. Unha actualización non toca a URL ata aceptarse.

## Volver ao catálogo

Un clic normal nunha ruta abre o detalle na mesma lapela e lembra os filtros aplicados, as rutas cargadas, o cursor seguinte e o estado de continuación (se había un bloque pendente, cancélase e queda listo para repetir). Ao volver a esa entrada do historial, o catálogo píntase de inmediato sen pedir nada e recupera desprazamento e foco. Con todo, o detalle comproba sempre a dispoñibilidade en directo.

Se o mapa estaba listo ao saír, tamén se lembran centro, zoom, aviso de zona pendente e ruta seleccionada. «Volver ao catálogo de rutas» fai o mesmo ca Atrás cando a visita veu do catálogo; se se abriu directamente, leva ao catálogo do seu idioma.

Esta memoria vive só na lapela actual (sen `localStorage`, `sessionStorage`, cookies nin servidor) e bórrase ao recargar, abrir outra lapela ou aplicar filtros novos. Os clics con modificadores ou botón central seguen sendo ligazóns normais. As canónicas e `hreflang` nunca levan query string.

Volver ás [explicacións](README.md).
