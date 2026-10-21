# Mapa de paquetes

| Ruta | Responsabilidade |
|---|---|
| [`cmd/api`](../../cmd/api) | Entrada do proceso HTTP. |
| [`cmd/worker`](../../cmd/worker), [`cmd/admin`](../../cmd/admin) | Entrada das ordes dunha soa execución. |
| [`internal/platform`](../../internal/platform) | Configuración, base de datos e servidor HTTP. |
| [`internal/health`](../../internal/health) | Vida e dispoñibilidade. |
| [`internal/forecast`](../../internal/forecast) | Tipos meteorolóxicos e portos independentes da fonte. |
| [`internal/forecast/targets`](../../internal/forecast/targets) | Rexistro e ciclo de referencias. |
| [`internal/forecast/ingestion`](../../internal/forecast/ingestion), [`internal/forecast/sync`](../../internal/forecast/sync) | Inxestión dun obxectivo e coordinación da pasada. |
| [`internal/forecast/reads`](../../internal/forecast/reads), [`internal/forecast/pointquery`](../../internal/forecast/pointquery) | Lectura do arquivo e consulta puntual. |
| [`internal/forecast/operations`](../../internal/forecast/operations), [`internal/forecast/prune`](../../internal/forecast/prune) | Estado operativo e retención. |
| [`internal/forecast/meteosix`](../../internal/forecast/meteosix), [`internal/forecast/postgres`](../../internal/forecast/postgres) | Adaptadores do provedor e da persistencia. |
| [`internal/forecast/adminapp`](../../internal/forecast/adminapp), [`internal/forecast/workerapp`](../../internal/forecast/workerapp) | Composición, argumentos e saída das ordes. |
| [`internal/hiking`](../../internal/hiking) | Petición, entrada de predición e resultado da valoración do sendeirismo. |
| [`internal/hiking/windows`](../../internal/hiking/windows) | Núcleo puro da política `hiking-v1`: xanelas, categorías, ausencias e avisos. |
| [`internal/hiking/targeteval`](../../internal/hiking/targeteval) | Valoración de revisións do obxectivo de predición cunha soa lectura da execución promovida. |
| [`internal/hiking/pointeval`](../../internal/hiking/pointeval) | Valoración dunha coordenada cunha soa consulta puntual, sen conservar a entrada. |
| [`internal/hiking/hikingapi`](../../internal/hiking/hikingapi) | Presentación das xanelas candidatas no contrato público xerado para calquera consumidor: copia indicadores, observacións, ausencias, neve e avisos sen recalcular a política e identifica cada punto pola orde que achega o consumidor. A evidencia incoherente non produce lista parcial. É o único paquete de `internal/hiking` que importa os tipos xerados. |
| [`internal/galiciaboundary`](../../internal/galiciaboundary) | Límite oficial de Galicia fixado: artefacto WKB verificado, edición e atribución, sen regras de elixibilidade. |
| [`internal/routecatalog`](../../internal/routecatalog) | Tipos compartidos do catálogo de rutas e do seu estado editorial. |
| [`internal/routecatalog/gpx`](../../internal/routecatalog/gpx), [`internal/routecatalog/geography`](../../internal/routecatalog/geography) | Lectura limitada dun único track GPX continuo e elixibilidade da liña completa fronte ao límite oficial de Galicia fixado. |
| [`internal/routecatalog/drafts`](../../internal/routecatalog/drafts) | Importación, lectura e edición de borradores privados, con datos editoriais e puntos ordenados. |
| [`internal/routecatalog/readiness`](../../internal/routecatalog/readiness), [`internal/routecatalog/duplicates`](../../internal/routecatalog/duplicates) | Validación para a revisión humana e resolución explícita de tracks duplicados. |
| [`internal/routecatalog/review`](../../internal/routecatalog/review) | Decisións editoriais privadas: validar, aprobar e rexeitar revisións. |
| [`internal/routecatalog/staging`](../../internal/routecatalog/staging) | Preparación privada dos obxectivos de predición ordenados e retirada das súas referencias ao pechala. |
| [`internal/routecatalog/publication`](../../internal/routecatalog/publication) | Publicación, substitución e restauración dunha revisión aprobada; retirada e caducidade do permiso. |
| [`internal/routecatalog/reconcile`](../../internal/routecatalog/reconcile) | Pasada limitada de caducidades e retiradas de referencias pendentes. |
| [`internal/routecatalog/publicroute`](../../internal/routecatalog/publicroute), [`internal/routecatalog/publicapi`](../../internal/routecatalog/publicapi) | Lecturas públicas de detalle e listaxe paginada e o seu servizo HTTP; a listaxe admite unha duración máxima opcional en minutos editoriais, sen redondear e con límite incluído, que se aplica xunto coa área antes da paxinación, queda ligada ao cursor e chega por HTTP como `maxDurationMinutes`; entrada de valoración dunha ruta: revisión publicada e obxectivo confirmado de cada punto, lidos nunha soa instantánea e só para uso no servidor, e comprobación fresca de se a revisión segue sen cambios, foi substituída ou xa non está dispoñible. |
| [`internal/routeexperience`](../../internal/routeexperience), [`internal/routeexperience/evaluate`](../../internal/routeexperience/evaluate) | Valoración dunha ruta publicada: tipos de resultado e portos consumidos, e caso de uso que valora todos os puntos dunha mesma revisión e a comproba de novo antes de devolvela. |
| [`internal/routeexperience/publicapi`](../../internal/routeexperience/publicapi) | Presentación dunha valoración coherente de ruta no contrato público xerado: reutiliza o detalle de ruta do catálogo, delega as xanelas candidatas en `internal/hiking/hikingapi` coa orde editorial dos puntos e omite as identidades de revisión e de obxectivo e as causas internas. Unha valoración incoherente non produce resposta parcial. Serve `GET /api/v1/routes/{routeId}/evaluation` dentro do prazo propio da operación. |
| [`internal/routeexperience/publicationtoken`](../../internal/routeexperience/publicationtoken) | Token público estable dunha revisión publicada: HMAC-SHA256 da ruta e da súa revisión cunha clave común a todas as instancias, sen revelar a identidade interna da revisión. Cambia ao substituír a revisión ou rotar a clave; non é unha credencial de autorización. |
| [`internal/routeexperience/availability`](../../internal/routeexperience/availability) | Comprobación interna, só desde loopback, que a garda estática de Caddy consulta antes de servir un artefacto de detalle: lectura fresca da revisión pública elixible e token de publicación co mesmo asinante que a API pública. Responde 204 co token, 404 xenérico para calquera ruta non dispoñible ou petición mal formada e 503 xenérico se non pode verificar, sempre sen caché nin causa. A API sérvea en `GET /internal/route-availability`, fóra do contrato OpenAPI, co mesmo grupo de conexións e só se `HTTP_ADDR` é unha IP literal de loopback. |
| [`internal/locationexperience/eligibility`](../../internal/locationexperience/eligibility) | Elixibilidade dunha coordenada seleccionada fronte ao límite oficial fixado, en PostGIS e sen transformar a EPSG:4258: dentro se o límite a cobre, incluído o bordo exacto; fóra en calquera outro caso, sen banda de revisión, tolerancia nin recolocación. Un artefacto corrupto, unha xeometría non válida, un fallo de PostgreSQL ou o fin do contexto devolven un erro de non dispoñibilidade distinto, que nunca equivale a fóra nin inclúe a coordenada. O resultado indica a edición do límite. |
| [`internal/routecatalog/postgres`](../../internal/routecatalog/postgres), [`internal/routecatalog/adminapp`](../../internal/routecatalog/adminapp) | Adaptador PostgreSQL/PostGIS e composición, argumentos e saída das ordes administrativas. |
| [`web/app/routeexperience`](../../web/app/routeexperience), [`web/app/pages`](../../web/app/pages) | Experiencia web das rutas: catálogo, detalle, valoración, mapas e navegación compartible. As páxinas `/rutas/` e `/es/rutas/` montan os seus compoñentes, que consomen a API pública co cliente xerado. |
| [`web/app/i18n`](../../web/app/i18n) | Textos da interface en galego, a fonte canónica, e en castelán. |
| [`web/scripts`](../../web/scripts), [`deploy/caddy`](../../deploy/caddy) | Xeración local das páxinas de rutas, verificación estática e arnés das probas no navegador; garda estática que consulta a dispoñibilidade antes de servir un artefacto de detalle. |

As consultas SQL fonte están en [`db/queries`](../../db/queries), as migracións
en [`db/migrations`](../../db/migrations) e os tipos xerados baixo
`internal/generated`, `web/generated` e o `postgres/generated` de cada
capacidade. Modifícanse as fontes e execútase
`make generate`; non se editan os resultados da xeración.
