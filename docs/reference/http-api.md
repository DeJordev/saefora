# API HTTP

[English](../en/reference/http-api.md)

O contrato canónico está en [`api/openapi.yaml`](../../api/openapi.yaml). A API expón estes endpoints públicos sen autenticación:

| Método e ruta | Resultado |
|---|---|
| `GET /api/v1/health/live` | `200 {"status":"live"}`; `500 {"status":"error"}` se falla internamente. |
| `GET /api/v1/health/ready` | `200 {"status":"ready"}`; `503 {"status":"unavailable"}` se a dependencia non está lista; `500 {"status":"error"}` ante fallo interno. |
| `GET /api/v1/forecast-status` | `200` co resumo da execución promovida de WRF 1 km; `500 {"status":"error"}` se falla a lectura. Consulta [estado do arquivo](#estado-do-arquivo-de-prognósticos). |
| `GET /api/v1/routes` | `200` cunha páxina de resumos de rutas; `400 {"code":"invalid_request"}` se `limit`, `bbox`, `maxDurationMinutes` ou `cursor` son inválidos; `500 {"status":"error"}` ante fallo interno. |
| `GET /api/v1/routes/{routeId}` | `200` co detalle público; `400 {"code":"invalid_request"}` se `routeId` non é un UUID; `404 {"code":"not_found"}` se non está publicada; `500 {"status":"error"}` ante fallo interno. |
| `GET /api/v1/routes/{routeId}/evaluation` | `200` co detalle público e a valoración dos seus puntos; `400 {"code":"invalid_request"}` se `routeId` non é un UUID ou hai query string; `404 {"code":"not_found"}` se non está publicada; `503 {"status":"unavailable"}` se a publicación cambia dúas veces mentres se valora; `500 {"status":"error"}` ante fallo interno ou timeout. |
| `POST /api/v1/location-evaluations` | Consulta real cun único manexador por proceso. `400 {"code":"invalid_request"}` se o corpo incumpra o contrato ou hai query string. Consulta [valoración dunha localización](#valoración-dunha-localización). |
| `POST /api/v1/geographic-name-searches` | Activa por defecto (sen a súa opción responde `500 {"status":"error"}`). `400 {"code":"invalid_request"}` se o corpo incumpra o contrato ou hai query string. Consulta [busca de nomes xeográficos](#busca-de-nomes-xeográficos). |
| `POST /api/v1/geographic-name-resolutions` | Activa por defecto (sen a súa opción responde `500 {"status":"error"}`). `400 {"code":"invalid_request"}` se o corpo incumpra o contrato ou hai query string. Consulta [resolución dun nome xeográfico](#resolución-dun-nome-xeográfico). |

A validación do contrato le como máximo 1024 bytes do corpo dunha petición documentada, aínda que falte `Content-Length` ou indique outro tamaño. Un corpo maior recibe o `400` da operación (ou o `500` xenérico se non documenta ningún), sen ler o resto nin repetir o contido. As peticións a rutas ou métodos non documentados non se len.

Todas as respostas documentadas devolven JSON con `Cache-Control: no-store`. Para saber que mide a dispoñibilidade, consulta [vida e esquema](../explanation/readiness.md).

As páxinas web teñen os seus propios parámetros de URL ([navegación compartible](../explanation/route-navigation.md#parámetros)), que non amplían a API. O catálogo web só ofrece 120, 240, 360 ou 480 minutos aínda que `maxDurationMinutes` admite calquera enteiro do seu rango, e `date` nunca se envía á API (a valoración rexeita calquera query string).

## Estado do arquivo de prognósticos

`GET /api/v1/forecast-status` le só o arquivo local. Sen execución promovida devolve `{"promotedRun":null}`. Se hai unha (mesmo parcial), devolve `promotedRun` con `referenceTime` (instante UTC do modelo) e `stale` (`true` se supera as 36 horas). Unha execución só observada non substitúe a promovida.

Se falla a lectura devolve `500 {"status":"error"}`. Non chama a MeteoSIX, non inicia traballos e non mide a cobertura do arquivo. A [comprobación de dispoñibilidade](../explanation/readiness.md) é independente.

## Valoración dunha ruta

`GET /api/v1/routes/{routeId}/evaluation` valora todos os puntos da revisión pública vixente coa última execución promovida de WRF 1 km e só responde tras confirmar que esa revisión segue vixente. `RouteEvaluationResponse` inclúe o mesmo `route` ca o detalle, `publicationToken`, `consultedAt`, `evaluationDurationHours` e `evaluation`. Os resultados meteorolóxicos, incluso `temporary_failure`, saen cun `200`.

- Rexeita calquera query string non baleira (parámetros descoñecidos, baleiros, repetidos ou mal formados) co mesmo `400` e sen indicar o motivo. Un `?` sen parámetros non conta.
- Prazo máximo: 5 segundos (ou o prazo previo da petición). Esgotalo devolve `500 {"status":"error"}`.
- Se o cliente cancela a petición, non se escribe ningunha resposta nin se rexistra a cancelación como erro do servidor.

A API precisa `ROUTE_PUBLICATION_TOKEN_KEY` para asinar os tokens ([clave de sinatura de publicacións](environment.md#clave-de-sinatura-de-publicacións)).

| Campo | Contido |
|---|---|
| `publicationToken` | 43 caracteres base64url que identifican a publicación valorada. Cambia só se cambia a revisión publicada ou a clave; non revela a revisión nin é unha credencial. |
| `consultedAt` | Instante UTC da consulta; a antigüidade da execución mídese nese momento. |
| `evaluationDurationHours` | Teito en horas de `route.intendedDurationMinutes`, mesmo cando supera o máximo valorado. |
| `evaluation.status` | `ready`, `no_forecast`, `insufficient_horizon`, `unsupported_duration` ou `temporary_failure` ([estados da valoración](../explanation/route-evaluation.md#estados-da-valoración)). |
| `evaluation.forecast` | Execución promovida valorada: modelo, malla, `referenceTime` UTC, `runAgeSeconds` e avisos `stale_run` coa idade en segundos. |
| `evaluation.points` | Os mesmos puntos ca `route.evaluationPoints` na mesma orde editorial, con altitude se se coñece, `forecastCoordinate` e `effectivePoints` por variable. |
| `evaluation.candidates` | Xanelas candidatas en horas UTC enteiras, con indicadores (precipitación, vento, temperatura e luz diúrna nesa orde), condición limitante só en `mixed` e `unfavorable`, lecturas/ausencias de neve e avisos informativos. A luz diúrna leva `sunrise` e `sunset` do día solar UTC de inicio; só os omite, marcando `unfavorable` no fin da xanela, cando falta ese día solar e a xanela cruza á data UTC seguinte. |

Cada evidencia identifica o punto con `pointOrder` (orde editorial desde 1). Todos os instantes están en UTC. Unidades: precipitación horaria en mm, vento en km/h redondeados, dirección en graos, temperatura en °C e altitudes/cotas en metros. Os valores ausentes saen como ausencia coa súa causa, nunca como cero nin como mal tempo.

`temporary_failure` confirma que a ruta segue publicada e pódese reintentar. `503` indica que a publicación cambiou dúas veces durante a valoración; repetir avalía a revisión vixente. `404` e `500` non inclúen datos da ruta. Omítense a identidade interna da revisión, os IDs dos obxectivos e a causa interna dun fallo temporal.

## Valoración dunha localización

`POST /api/v1/location-evaluations` (`evaluateLocation`) valora unha coordenada WGS 84 confirmada para 2, 4 ou 6 horas. A coordenada vai só no corpo JSON, nunca no URL:

```json
{ "latitude": 42.8806, "longitude": -8.5457, "durationHours": 2 }
```

Os tres campos son obrigatorios (`latitude` en `[-90, 90]`, `longitude` en `[-180, 180]`, `durationHours` en `2`, `4` ou `6`). Corpo ausente, non JSON, mal formado, campo descoñecido, valor fóra de rango ou query string non baleira (un `?` baleiro non conta) devolven `400 {"code":"invalid_request"}` con `Cache-Control: no-store`, sen detalles do decodificador nin a coordenada no rexistro. Outros métodos devolven `405`.

**Composición.** `app.NewHandler` e `app.NewHandlerWithEvaluation` aceptan `app.WithLocationEvaluation` (sen ela, unha petición válida devolve `500 {"status":"error"}` sen datos no rexistro). Produción compóna co límite oficial de Galicia, MeteoSIX e a caché técnica no pool PostgreSQL compartido, sen reenviar cabeceiras do cliente (`Referer`, `Cookie`, `X-Forwarded-For`). As probas de contrato usan unha consulta determinista; as de integración, PostgreSQL/PostGIS e un dobre local de MeteoSIX. A web úsaa en `/localizacions/`, `/es/localizaciones/`, `/en/locations/`, `/fr/lieux/` e `/de/orte/` ([consultar as xanelas dun punto](../how-to/consult-location-windows.md)).

O adaptador admite ata 16 consultas simultáneas por instancia (sen cola: a 17.ª devolve `503 busy`). Á parte, `internal/locationexperience/providerlimit` limita as descargas numéricas de MeteoSIX a 4 simultáneas por proceso; un fallo de caché que as atopa cheas devolve `503 busy` sen chamar a MeteoSIX nin á información solar (un acerto de caché non ocupa praza). Un único orzamento de 8 segundos cobre consulta e proxección: se vence antes de saber a elixibilidade devolve `503 eligibility_unavailable`; despois, `200` con `temporary_failure` (mesmo se o provedor numérico estaba saturado). A cancelación do cliente non escribe resposta; o prazo vencido do cliente devolve `500 {"status":"error"}`. Os logs de elixibilidade non dispoñible e fallo temporal usan mensaxes fixas sen causa nin coordenada.

A resposta `200` `LocationEvaluationResponse` devolve `selected`, `durationHours`, `consultedAt` (UTC) e `evaluation`:

| `status` / `reason` | Contido |
|---|---|
| `ready` | `policyVersion`, `forecast`, `point` e polo menos unha xanela en `candidates`. |
| `no_forecast` / `no_usable_run` | Sen campos extra. |
| `no_forecast` / `no_horizon` | `policyVersion`, `forecast`, `point` e `candidates` baleiro. |
| `insufficient_horizon` / `horizon_shorter_than_duration` | `policyVersion`, `forecast`, `point` e `candidates` baleiro. |
| `temporary_failure` | Sen campos extra. |

`point` inclúe `forecastCoordinate` e `effectivePoints`; as xanelas teñen a mesma forma ca nas rutas con `pointOrder: 1`. As negativas usan `LocationApiError`: `400 invalid_request`, `422 outside_galicia`, `503 eligibility_unavailable` e `503 busy`. Ningunha repite a coordenada.

## Busca de nomes xeográficos

`POST /api/v1/geographic-name-searches` (`searchGeographicNames`) busca un texto entre poboacións de CartoCiudad e elementos admitidos do NGBE. O texto viaxa só no corpo JSON:

```json
{ "text": "San Martiño" }
```

`text` é obrigatorio e é o único campo admitido. Recortado, debe ser UTF-8 válido de 2 a 100 puntos de código sen caracteres de control; non se normaliza.

**Estado.** Activa por defecto mediante `app.WithGeographicNameSearch`, cun límite compartido de 4 operacións simultáneas (sen cola) xunto coa resolución e un prazo propio de 5 segundos. Sen esa opción responde `500 {"status":"error"}` sen rexistrar o texto. Non toca rutas, base de datos, predición nin elixibilidade.

**Transporte.** Rexeita calquera query string non baleira (un `?` só non conta), corpos de máis de 1024 bytes, UTF-8 inválido ou contido extra tras o JSON co mesmo `400 invalid_request`. Unha cancelación do cliente non escribe resposta; un prazo vencido do cliente devolve `500 {"status":"error"}`. Ningunha negativa nin erro repite ou rexistra o texto.

A resposta `200` `GeographicNameSearchResponse` devolve `results` (0–10 candidatos na orde das fontes) e `mayBeIncomplete`, sen repetir o texto. Cada elemento inclúe `source`, `id`, `name`, `kind` e, cando a fonte os achega, `municipality` e `province`:

| `source` | `kind` | Coordenada |
|---|---|---|
| `cartociudad_population` | `{"code":"population"}` | Ningunha: sen resolver; nunca publica o punto `0,0` da fonte. |
| `ngbe` | `{"code":"ngbe","ngbeCode":"2.1.8"}` co código oficial verificado | `coordinate` WGS 84 verificada, obrigatoria. |

`mayBeIncomplete` é `true` se hai máis de 10 candidatos, un límite da fonte, unha entrada inutilizable, un fallo nunha fonte, unha consulta NGBE discordante ou timeout propio. `results: []` con `mayBeIncomplete: false` indica que todas as fontes responderon sen coincidencias. Erros (`GeographicNameSearchApiError`): `400 invalid_request`, `503 source_unavailable` (se falla unha fonte e non queda ningún resultado) e `503 busy`.

## Resolución dun nome xeográfico

`POST /api/v1/geographic-name-resolutions` (`resolveGeographicName`) resolve un resultado escollido explicitamente nos seus metadatos actuais e nun punto representativo utilizable:

```json
{ "source": "ngbe", "id": "1849158" }
```

`source` e `id` son obrigatorios e os únicos campos admitidos. Con `cartociudad_population`, `id` cumpre `^[A-Za-z0-9_.:-]{1,64}$`; con `ngbe`, `^[0-9]{1,20}$`. Consérvase tal cal, con ceros á esquerda incluídos.

Rexeita con `400 invalid_request` calquera query string non baleira (un `?` só non conta), corpos de máis de 1024 bytes, UTF-8 inválido, contido extra tras o JSON ou esquema inválido, sen repetir o identificador en respostas nin logs. Un cliente desconectado non recibe resposta; un prazo vencido do cliente devolve `500 {"status":"error"}`.

**Estado.** Activa por defecto mediante `app.WithGeographicNameResolution`, compartindo o límite de 4 operacións coa busca e cun prazo propio de 3 segundos. Sen esa opción responde `500 {"status":"error"}` sen o identificador no rexistro. Nin busca nin resolución consultan a base de datos nin MeteoSIX; o arranque e a preparación non cambian.

A resposta `200` `ResolvedGeographicName` devolve `source`, `id`, `name`, `kind`, `coordinate` WGS 84 obrigatoria distinta de `0,0`, e `municipality`/`province` se existen. Non consulta predición nin elixibilidade: un punto utilizable fóra de Galicia tamén devolve `200` (a confirmación valida se é elixible).

Erros (`GeographicNameResolutionApiError`, sen repetir ID, nome nin coordenada): `400 invalid_request`, `404 result_unavailable` (ausente, discordante, sen punto utilizable ou clase excluída), `503 source_unavailable` (fallo da fonte ou prazo propio vencido) e `503 busy`.

## Detalle dunha ruta

`GET /api/v1/routes/{routeId}` devolve a revisión pública vixente só se non está retirada e o permiso non caducou (`permission_expires_at <= instante`, sen esperar á reconciliación). Ruta inexistente, nunca publicada, retirada ou caducada devolven o mesmo `404` sen motivo. Prazo de 5 segundos (incluída a espera polo pool); se vence devolve `500 {"status":"error"}` con `no-store`.

O campo obrigatorio `origin` distingue `manual` e `synced`. Campos dunha ruta `manual`:

| Campo | Contido |
|---|---|
| `id` | Identificador estable da ruta. |
| `origin` | `manual`. |
| `name`, `shortDescription` | Texto en `gl`; `es` só se existen e foron revisados ambos os textos. Sen tradución automática. |
| `distanceMeters` | Distancia calculada do trazado. |
| `ascentMeters` | Desnivel positivo do GPX ou editorial documentado. |
| `intendedDurationMinutes` | Duración prevista sen redondear. |
| `rights` | `author`, `source`, `rightsBasis` (`license` ou `express_permission`) e `publicAttribution`. |
| `accessReviewedOn` | Día civil en `Europe/Madrid` da última revisión de acceso. |
| `evaluationPoints` | 3–5 puntos en orde editorial (`order` desde 1), `latitude`, `longitude` e `altitudeMeters` opcional (editorial ou GPX). Cada punto é un vértice da pista. |
| `track` | GeoJSON `LineString` con todos os vértices en WGS 84 (`[lonxitude, latitude]`), sen simplificar. |

Cunha ou outra orixe, `municipalities` lista os concellos que percorre a ruta (`code` INE, `name` e `province` oficiais, sen traducir), o principal primeiro. Omítese mentres a ruta non está asignada.

Unha ruta `synced` mantén `id`, `distanceMeters`, `evaluationPoints` e `track`, e cambia os demais:

| Campo | Contido |
|---|---|
| `origin` | `synced`. |
| `name` | `text` da fonte, sen cambios, e `lang` (`gl`, `es` ou `und`). |
| `displayName` | Nome lexible, no idioma de `name`. Nas etapas da Xunta só axusta maiúsculas, separadores e espazos (`A_RÚA-QUIROGA` pasa a `A Rúa – Quiroga`); no resto é igual a `name.text`. |
| `camino` | Camiño de Santiago do conxunto de datos dunha etapa (`frances`, `ingles`, `primitivo`, `fisterra_muxia`, `portugues`, `sueste_via_da_prata`, `norte`, `inverno` ou `portugues_da_costa`); omitido noutro caso. |
| `shortDescription` | Só se a fonte ofrece descrición galega. |
| `accessReviewedOn` | Ausente: ninguén revisou o acceso. |
| `ascentMeters` | Desnivel derivado do trazado e do modelo de elevación de `source` (tamén as altitudes dos puntos). |
| `intendedDurationMinutes` | 1–720 minutos (indicada pola fonte ou estimada). |
| `rights` | `author`, `source` (URL do rexistro), `rightsBasis: "open_license"` e `publicAttribution`. |
| `source.provider`, `source.url` | `osm` ou `xunta`, e o URL do rexistro na fonte. |
| `source.license`, `source.licenseUrl`, `source.attribution`, `source.attributionUrl` | Licenza e atribución para reutilizar os datos. |
| `source.extractedOn` | Día civil (`Europe/Madrid`) da lectura. |
| `source.updatedOn`, `source.updatedOnKind` | Última actualización: `source_record`, `source_file` ou `extraction`. |
| `source.durationKind` | `declared` ou `estimated`. |
| `source.character` | `tourist_route` se a fonte a describe como turística; omitido noutro caso. |
| `source.elevationSource` | `model`, `license`, `licenseUrl` e `attribution` do modelo de elevación. |

Os datos sincronizados proceden da fonte: Sae Fora non verificou o estado nin o acceso, e as referencias OSM proceden da súa comunidade. As rutas publicadas pola [sincronización administrativa](cli.md#sincronización-de-rutas) saen no mesmo catálogo ca as manuais.

Nunca se devolven GPX orixinal, descrición de dereitos, proba ou caducidade do permiso, estados de revisión, decisións, actores, motivos, números de revisión, estado de preparación/retirada, IDs de obxectivos, categorías meteorolóxicas, clave interna da fonte, data do portal, versión nin hashes. Non hai descarga pública do GPX. `Cache-Control: no-store` evita servir rutas caducadas desde caché.

## Listaxe de rutas

`GET /api/v1/routes` devolve resumos lixeiros das rutas elixibles en orde ascendente de identificador. Non ofrece busca de texto, ordenación por relevancia nin categorías meteorolóxicas.

| Parámetro | Contido |
|---|---|
| `limit` | Tamaño de páxina, `1`–`100` (`20` por defecto). |
| `bbox` | `oeste,sur,leste,norte` en WGS 84. Filtra as rutas cuxa pista corta a área (bordo incluído; o inicio pode quedar fóra). Non admite caixas degradadas nin cruzar o antimeridiano. |
| `maxDurationMinutes` | Máximo opcional (`1`–`2147483647`) aplicado á `intendedDurationMinutes` sen redondear (incluído). Aplícase antes de paxinar xunto con `bbox`. Só díxitos ASCII decimais sen signo nin espazos (admite ceros á esquerda: `0240` == `240`). |
| `cursor` | Continuación opaca (máx. 1024 caracteres) tomada de `nextCursor`. Debe repetir `limit` efectivo, `bbox` e `maxDurationMinutes`. Para cambiar filtros, empeza sen `cursor`. |

Parámetros repetidos, números non finitos, coordenadas fóra de rango, `maxDurationMinutes` inválido (incluídos escapes URL mal formados ou `;` sen codificar) ou cursores inválidos devolven o mesmo `400` sen indicar o motivo nin consultar a base.

Exemplo de `GET /api/v1/routes?limit=1`:

```json
{
  "items": [
    {
      "origin": "manual",
      "id": "6f1d2c1e-8a8c-4c47-9f61-5d1c8c2a6b10",
      "name": {"gl": "Ruta do Tambre", "es": "Ruta del Tambre"},
      "shortDescription": {"gl": "Ruta pola beira do río.", "es": "Ruta por la orilla del río."},
      "distanceMeters": 1234.5,
      "ascentMeters": 40,
      "intendedDurationMinutes": 185,
      "bbox": [-8.22, 42.6, -8.2, 42.62]
    }
  ],
  "nextCursor": "Am8dLB6KjExHn2FdHIwqaxABAAA"
}
```

| Campo | Contido |
|---|---|
| `items` | Resumos da páxina (`[]` se está baleira). |
| `nextCursor` | Presente se hai outra páxina; sen total, número de páxina nin cursor atrás. |
| `origin`, `id`, `name`, `displayName`, `camino`, `shortDescription`, `distanceMeters`, `ascentMeters`, `intendedDurationMinutes` | Igual ca no detalle. |
| `bbox` | Extensión `[oeste, sur, leste, norte]` da pista completa. |

Para paxinar repite todos os filtros e engade `cursor=<nextCursor>`:

```text
GET /api/v1/routes?limit=20&bbox=-9.3,41.8,-6.7,43.8&maxDurationMinutes=240
GET /api/v1/routes?limit=20&bbox=-9.3,41.8,-6.7,43.8&maxDurationMinutes=240&cursor=<nextCursor>
```

O resumo omite pista, puntos, dereitos, atribución, revisión de acceso e procedencia sincronizada. Cada páxina avalía de novo a elixibilidade (non é unha instantánea). Prazo de 5 segundos e `Cache-Control: no-store`.

## Observacións históricas

`GET /api/v1/observation-stations` lista estacións con ID, nome, latitude/lonxitude WGS 84, `altitudeMeters` (se a fonte o ofrece) e `firstDate`/`lastDate` (`AAAA-MM-DD`, UTC; omitidos se non hai valores arquivados; pode haber ocos no medio).

`GET /api/v1/observation-stations/{stationId}/days/{date}` consulta un día UTC (`AAAA-MM-DD`) en PostgreSQL (un corte de MeteoGalicia non impide lelo). Estación coñecida sen datos nun día arquivado devolve `200` con lista baleira. Estación descoñecida, data inválida ou posterior ao último día arquivado devolve `400`; fallo de lectura, `500`. Conserva unidades, códigos de calidade, ligazóns á fonte/licenza e cobertura por parámetro.

`GET /api/v1/observation-stations/{stationId}/days/{date}/hours` devolve lecturas desde as `01:00` UTC da data ata as `00:00` UTC do día seguinte (incluídas), con calidade `1` e `5` cando existen. A primeira petición válida descarga dous bloques de ata 12 h de MeteoGalicia e arquívaos (mesmo baleiros). Estación descoñecida, data posterior á última arquivada ou día sen datos diarios devolve `400` sen chamar á fonte. Límite: 4 recuperacións simultáneas por proceso (`503 source_unavailable` ou `503 busy`, ambos reintentables).

`GET /api/v1/observation-stations/{stationId}/days/{date}/comparisons` le só PostgreSQL. Estación descoñecida ou data inválida/futura devolve `400`; fallo de lectura, `500`; sen series útiles, `200` con `series: []`. Só contan valores orixinais válidos (calidade `1`, cero incluído). Para cada ano arquivado indica o valor exacto se existe e cantos días válidos achega a xanela inclusiva de `±15` días (o 29 de febreiro céntrase no 28 nos anos non bisestos; a referencia exclúe o ano consultado). Cada ano achega a mediana da súa xanela e, con polo menos 3 anos, inclúese a mediana das medianas.

O selector web está en `/observacions/`, `/es/observaciones/`, `/en/observations/`, `/fr/observations/` e `/de/beobachtungen/`, con hora de Galicia e desfase UTC. Se fallan horas ou comparacións, o resto do día segue visible. Os parámetros `station` e `date` permiten compartir a consulta.
