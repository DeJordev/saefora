# API HTTP

O contrato canónico é [`api/openapi.yaml`](../../api/openapi.yaml). A API
actual expón estes extremos públicos, sen autenticación:

| Método e ruta | Resultado |
|---|---|
| `GET /api/v1/health/live` | `200 {"status":"live"}`; `500 {"status":"error"}` ante fallo interno. |
| `GET /api/v1/health/ready` | `200 {"status":"ready"}`; `503 {"status":"unavailable"}` se a dependencia non está lista; `500 {"status":"error"}` ante fallo interno. |
| `GET /api/v1/routes/{routeId}` | `200` co detalle público da ruta; `400 {"code":"invalid_request"}` se `routeId` non é un UUID; `404 {"code":"not_found"}` se a ruta non está publicada; `500 {"status":"error"}` ante fallo interno. |

Todas as respostas definen `Cache-Control: no-store` e JSON. Non existe aínda
un extremo HTTP de predición. Para o significado da dispoñibilidade, véxase
[vida e esquema](../explanation/readiness.md).

## Detalle dunha ruta

`GET /api/v1/routes/{routeId}` devolve a revisión pública vixente dunha ruta
só se é elixible no instante da petición: a ruta non está retirada e o permiso
de publicación non caducou. A caducidade aplícase desde o seu instante exacto,
aínda que a reconciliación non se executase. Unha ruta inexistente, nunca
publicada, retirada ou con permiso caducado responde o mesmo `404`, sen
indicar a causa.

A lectura ten un límite de cinco segundos, incluída a espera por unha conexión
de PostgreSQL. Se se esgota, responde o `500` xenérico con `no-store`; unha
cancelación da petición tamén cancela a lectura.

| Campo | Contido |
|---|---|
| `id` | Identificador estable da ruta. |
| `name`, `shortDescription` | Texto galego en `gl`; `es` só aparece se os dous textos españois existen e foron revisados. Nunca hai tradución automática. |
| `distanceMeters` | Distancia calculada da pista. |
| `ascentMeters` | Desnivel positivo calculado do GPX ou, se non existe, o desnivel editorial documentado. |
| `intendedDurationMinutes` | Duración prevista sen redondear; o consumidor toma o teito en horas. |
| `rights` | `author`, `source`, `rightsBasis` (`license` ou `express_permission`) e `publicAttribution`. |
| `accessReviewedOn` | Día natural, en `Europe/Madrid`, da última revisión do acceso. |
| `evaluationPoints` | De tres a cinco puntos en orde editorial (`order` desde 1), con `latitude`, `longitude` e `altitudeMeters` opcional: a altitude editorial ou, se falta, a elevación GPX. Cada punto é un vértice da pista. |
| `track` | Xeometría GeoJSON `LineString` con todos os vértices da pista en WGS 84 e orde `[lonxitude, latitude]`, sen simplificar. |

A resposta nunca inclúe o GPX orixinal, a descrición dos dereitos, a proba ou
a caducidade do permiso, os estados de revisión, as decisións, os actores, os
motivos, os números de revisión, o estado de preparación ou retirada, as
referencias dos obxectivos de predición nin categorías meteorolóxicas. Non hai
descarga pública do GPX.

`Cache-Control: no-store` impide que unha caché sirva a ruta despois do
instante en que caduca o seu permiso.
