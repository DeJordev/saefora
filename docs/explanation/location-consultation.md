# Consulta dunha localización

[English](../en/explanation/location-consultation.md)

Esta experiencia valora as condicións de sendeirismo nun único punto de Galicia sen asocialo a ningunha ruta. Publícase nos cinco idiomas (`/localizacions/`, `/es/localizaciones/`, `/en/locations/`, `/fr/lieux/` e `/de/orte/`): explica o servizo e a metodoloxía e, con JavaScript, consulta xanelas de 2, 4 ou 6 horas por coordenadas, busca por nome ou clic nun mapa opcional. Consulta a [guía práctica](../how-to/consult-location-windows.md).

## Que se valora e límites

O punto confirmado é o único punto de avaliación, coa mesma política `hiking-v1` ca as rutas ([Valoración do sendeirismo](hiking-evaluation.md)). Non se crea obxectivo monitorizado nin se garda a coordenada; só se usa a [caché puntual](point-cache-and-privacy.md).

- A predición é unha estimación con incerteza: nunca garante o tempo nin a seguridade nin o acceso.
- Non se pide altitude, así que non hai aviso de cota de neve próxima (que falte o aviso non significa ausencia de neve).
- Consúltase o centro da cela de 500 m que contén o punto (ata ~354 m de distancia) e cada variable pode ter a súa propia coordenada efectiva ([procedencia xeográfica](#procedencia-xeográfica)). A cabeceira mostra 4 decimais (redondeo só visual).

## Busca por nome e punto escollido

`LocationSearch.vue` é un formulario irmán (nunca aniñado) que envía `POST /api/v1/geographic-name-searches` ao mesmo orixe co texto só no corpo JSON. `useLocationNameSearch` retira a autoridade da busca en curso antes de cancelar ao editar, enviar outra busca, cambiar de idioma ou desmontar. Ningún estado da busca retira o resultado meteorolóxico visible.

Escoller un candidato envía só fonte e ID a `POST /api/v1/geographic-name-resolutions`. `useLocationNameResolution` e `useLocationNamedPoint` escriben as dúas coordenadas nos campos só ao ter éxito (sen consultar o tempo, validar Galicia nin tocar a URL). O nome é só metadato de revisión: retírase ao editar calquera campo, cambiar busca, navegar polo historial, cambiar de idioma ou desmontar, e nunca entra na URL, no historial nin na copia. Os fallos temporais permiten reintentar; nunca se inventan coordenadas.

## Coordenadas, petición e actualización

Os campos aceptan graos decimais WGS 84 (coma ou punto, signo `-` opcional, 1–3 enteiros, 1–15 decimais; rango comprobado sobre as cifras exactas, sen intercambiar eixes nin corrixir signo). `useLocationCoordinateEntry` marca erros (`empty`, `malformed`, `out_of_range`) e enfoca o primeiro campo inválido.

Unha confirmación envía `POST /api/v1/location-evaluations` (2, 4 ou 6 h; prazo cliente de 10 s sobre o límite servidor de 8 s, sen reintentos automáticos nin almacenamento). A páxina ten unha única consulta vixente: confirmar outro punto ou cambiar a duración retira o resultado anterior e a autoridade da petición en curso antes de cancelala.

O último resultado aceptado (mesmo sen xanelas) admite **«Actualizar»**: mantén o resultado anterior marcado mentres carga ou se falla temporalmente (`busy`, `eligibility_unavailable`, rede ou `temporary_failure`), substitúeo atomicamente ao aceptarse outro e bórrao ante `outside_galicia` ou `invalid_request`. A resposta valídase enteira (punto, duración, `pointOrder: 1`, indicadores, ausencias, neve e avisos); calquera discrepancia convértese nun fallo inesperado sen listas parciais.

## Ligazóns compartibles e copia

A selección vai no fragmento da URL (o navegador nunca o envía ao servidor nin no `Referer`), p. ex. `/localizacions/#lat=42.8806&lon=-8.5457&durationHours=4&date=2026-10-22`. `navigation-query.ts` e `useLocationLink.ts` validan cada campo por separado, reparan con `replaceState` conservando entradas alleas e consultan ao abrir:

- Confirmar punto fai `pushState` sen `date`.
- Cambiar duración ou escoller día fai `replaceState`.
- Atrás/Adiante reabren cada entrada consultando o pronóstico dispoñible nese momento.

«Copiar ligazón» copia só as coordenadas, duración, idioma e día visible (nunca borradores nin resultados). Ante falta de portapapeis ou prazo de 3 s, mostra un campo de só lectura para copiala a man.

## Días, condicións e política

`LocationCandidateDays.vue` e `CandidateConditions.vue` reutilizan os compoñentes compartidos de `hikingevaluation/` (días de inicio en `Europe/Madrid`, `aria-pressed`, horas locais co desfase UTC, `<details>` nativos pechados por defecto e conservados por fila). O día perténcelle ao punto confirmado: mesmo punto conserva o día se segue tendo xanelas; outro punto empeza no primeiro.

## Procedencia xeográfica

`LocationProvenance.vue` distingue o punto escollido, o centro da cela de 500 m e as coordenadas efectivas de cada variable (avisando se algunha cae fóra de Galicia). `LocationMethodology.vue` nomea a versión aplicada e desprega os límites compartidos de `methodology-policy.ts` (sen atribuír regras de `hiking-v1` a versións descoñecidas).

## Mapa opcional

`LocationMap.vue` carga despois de hidratar co estilo `routeMapStyleUrl` ([Cartografía das rutas](route-cartography.md)), sen `Referer` nin cookies do sitio cara ao IGN. Distingue o marcador confirmado do cadrado descontinuo do borrador válido (decorativos e non arrastrables). Recentra só ao cambiar o confirmado; un clic ou toque prepara coordenadas nos campos sen confirmar, sen mover o foco nin borrar o resultado actual. Os erros mostran «Reintentar mapa» mantendo usable a consulta por texto e coordenadas.

## Páxinas estáticas

As cinco entradas prerenderízanse sen formulario activo ata hidratar (`<noscript>` explica que fai falta JavaScript). Todas usan `site-head.ts` (canónica, `hreflang` para `gl`/`es`/`en`/`fr`/`de` e `x-default`, `same-origin` referrer) e `print.css` limpa controis e mapa ao imprimir mantendo resultado e xanelas. O selector de idioma preserva consulta e fragmento ao cambiar de lingua tras hidratar.

| Entrada | `lang` | Canónica | Alternativas (`hreflang`) |
|---|---|---|---|
| `/localizacions/` | `gl` | `https://saefora.com/localizacions/` | `gl`, `es`, `en`, `fr`, `de` e `x-default` (`gl`) |
| `/es/localizaciones/` | `es` | `https://saefora.com/es/localizaciones/` | `gl`, `es`, `en`, `fr`, `de` e `x-default` (`gl`) |
| `/en/locations/` | `en` | `https://saefora.com/en/locations/` | `gl`, `es`, `en`, `fr`, `de` e `x-default` (`gl`) |
| `/fr/lieux/` | `fr` | `https://saefora.com/fr/lieux/` | `gl`, `es`, `en`, `fr`, `de` e `x-default` (`gl`) |
| `/de/orte/` | `de` | `https://saefora.com/de/orte/` | `gl`, `es`, `en`, `fr`, `de` e `x-default` (`gl`) |

`npm --prefix web run verify-static` verifica metadatos, textos, armazón e ausencia de controis previos á hidratación nas cinco entradas.

Volver ás [explicacións](README.md).
