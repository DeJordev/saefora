# API HTTP

O contrato canónico é [`api/openapi.yaml`](../../api/openapi.yaml). A API
actual expón estes extremos públicos, sen autenticación:

| Método e ruta | Resultado |
|---|---|
| `GET /api/v1/health/live` | `200 {"status":"live"}`; `500 {"status":"error"}` ante fallo interno. |
| `GET /api/v1/health/ready` | `200 {"status":"ready"}`; `503 {"status":"unavailable"}` se a dependencia non está lista; `500 {"status":"error"}` ante fallo interno. |
| `GET /api/v1/forecast-status` | `200` co resumo da execución promovida de WRF 1 km. `500 {"status":"error"}` se falla a lectura. Véxase [estado do arquivo](#estado-do-arquivo-de-prognósticos). |
| `GET /api/v1/routes` | `200` cunha páxina de resumos de rutas; `400 {"code":"invalid_request"}` se `limit`, `bbox`, `maxDurationMinutes` ou `cursor` non son válidos; `500 {"status":"error"}` ante fallo interno. |
| `GET /api/v1/routes/{routeId}` | `200` co detalle público da ruta; `400 {"code":"invalid_request"}` se `routeId` non é un UUID; `404 {"code":"not_found"}` se a ruta non está publicada; `500 {"status":"error"}` ante fallo interno. |
| `GET /api/v1/routes/{routeId}/evaluation` | `200` co detalle público da ruta e a valoración dos seus puntos; `400 {"code":"invalid_request"}` se `routeId` non é un UUID ou hai calquera query string; `404 {"code":"not_found"}` se a ruta non está publicada; `503 {"status":"unavailable"}` se a publicación cambia de novo mentres se valora; `500 {"status":"error"}` ante fallo interno ou prazo esgotado. |
| `POST /api/v1/location-evaluations` | Operación completa: o servidor da aplicación compóna coa consulta real, cun único manexador por proceso. `400 {"code":"invalid_request"}` se o corpo non cumpre o contrato ou hai calquera query string. Véxase [valoración dunha localización](#valoración-dunha-localización). |
| `POST /api/v1/geographic-name-searches` | Operación activa por defecto na aplicación; unha composición sen a súa opción responde a unha busca válida o `500 {"status":"error"}` xenérico. `400 {"code":"invalid_request"}` se o corpo non cumpre o contrato ou hai calquera query string. Véxase [busca de nomes xeográficos](#busca-de-nomes-xeográficos). |
| `POST /api/v1/geographic-name-resolutions` | Operación activa por defecto na aplicación; unha composición sen a súa opción responde a unha selección válida o `500 {"status":"error"}` xenérico. `400 {"code":"invalid_request"}` se o corpo non cumpre o contrato ou hai calquera query string. Véxase [resolución dun nome xeográfico](#resolución-dun-nome-xeográfico). |

A validación do contrato le como máximo 1024 bytes do corpo dunha petición
documentada, aínda que `Content-Length` falte ou indique outro tamaño. Un corpo
maior responde o `400` documentado da operación, ou o `500` xenérico se non
documenta ningún, sen ler o resto nin repetir o contido. As peticións a rutas
ou métodos que o contrato non describe non se len.

Todas as respostas documentadas definen `Cache-Control: no-store` e JSON. As
valoracións de rutas publicadas e de coordenadas confirmadas achegan datos
da predición. Para o significado da dispoñibilidade, véxase
[vida e esquema](../explanation/readiness.md).

As páxinas web teñen os seus propios parámetros de URL, descritos na
[navegación compartible](../explanation/route-navigation.md#parámetros), que
non amplían a API. O catálogo web só ofrece 120, 240, 360 ou 480 minutos,
aínda que `maxDurationMinutes` admite calquera enteiro do seu rango, e o día
`date` do detalle nunca se envía á API: a valoración rexeita calquera query
string.

## Estado do arquivo de prognósticos

`GET /api/v1/forecast-status` le só o arquivo local monitorizado. Se aínda
non hai unha execución promovida, responde `{"promotedRun":null}`. Cando
a hai, responde cun obxecto `promotedRun` con `referenceTime` (data e hora
de referencia do modelo en UTC) e `stale` (verdadeiro cando a referencia
ten máis de 36 horas). A lectura inclúe execucións promovidas parciais.
Unha execución só observada non substitúe a promovida.

Un erro da lectura responde un `500` xenérico. O extremo non contacta con
MeteoSIX, non inicia traballos e non mide a cobertura do arquivo. O resultado
da [comprobación de dispoñibilidade](../explanation/readiness.md) é independente.

## Valoración dunha ruta

`GET /api/v1/routes/{routeId}/evaluation` valora todos os puntos da revisión
pública vixente dunha ruta coa última execución promovida de WRF 1 km e só
responde despois de comprobar de novo que esa revisión segue vixente. A
resposta `RouteEvaluationResponse` contén o mesmo `route` ca o detalle, un
`publicationToken` estable desa publicación, o instante `consultedAt`, as
horas `evaluationDurationHours` e o resultado `evaluation`. Os resultados
meteorolóxicos, incluído un fallo temporal da valoración, son respostas `200`;
o esquema completo está no contrato.

- Rexeita calquera query string non baleira, incluídos parámetros
  descoñecidos, baleiros, repetidos ou mal formados, co mesmo `400` e sen
  indicar o motivo. Un `?` sen parámetros non conta como query.
- O traballo ten un límite de cinco segundos, ou o prazo anterior da petición.
  Esgotalo responde o `500` xenérico, aínda que o erro inclúa tamén unha
  cancelación.
- Se o cliente cancela a petición, non se intenta ningunha resposta, nin
  sequera unha xa calculada, e a cancelación propia do cliente non se
  rexistra como erro do servidor.

A API non arrinca sen a clave `ROUTE_PUBLICATION_TOKEN_KEY`, que asina os
tokens; véxase [a clave de sinatura de publicacións](environment.md#clave-de-sinatura-de-publicacións).

| Campo | Contido |
|---|---|
| `publicationToken` | 43 caracteres base64url que identifican a publicación valorada. Repítese mentres non cambien a revisión publicada nin a clave; substituír a revisión ou rotar a clave cámbiao. Non revela a revisión nin é unha credencial. |
| `consultedAt` | Instante UTC da consulta da predición; a antigüidade da execución mídese nese instante. |
| `evaluationDurationHours` | Teito en horas de `route.intendedDurationMinutes`, tamén cando supera o máximo valorado. |
| `evaluation.status` | `ready`, `no_forecast`, `insufficient_horizon`, `unsupported_duration` ou `temporary_failure`; o seu significado está na [valoración dunha ruta publicada](../explanation/route-evaluation.md#estados-da-valoración). |
| `evaluation.forecast` | Execución promovida valorada: modelo, malla, `referenceTime` UTC, `runAgeSeconds` e avisos `stale_run` coa súa idade en segundos. |
| `evaluation.points` | Os mesmos puntos ca `route.evaluationPoints`, na mesma orde editorial, coa altitude usada se se coñece, a coordenada rexistrada `forecastCoordinate` e, por variable, a coordenada que a fonte usou realmente en `effectivePoints`. |
| `evaluation.candidates` | Xanelas candidatas que comezan en horas UTC enteiras, cos indicadores de precipitación, vento, temperatura e luz diúrna nesa orde, a condición limitante só nas xanelas `mixed` e `unfavorable`, as lecturas e ausencias da cota de neve e os avisos informativos. A evidencia de luz diúrna leva `sunrise` e `sunset` do día solar UTC do inicio; só os omite, e é `unfavorable` no fin da xanela, cando ese día solar non se coñece e a xanela chega á data UTC seguinte. |

Cada evidencia sinala o seu punto con `pointOrder`, a orde editorial desde 1.
Todos os instantes son UTC. A precipitación é horaria en milímetros, o vento
en km/h redondeados e a súa dirección en graos, a temperatura en graos Celsius
e as altitudes e cotas de neve en metros. Un valor ausente aparece como
ausencia coa súa causa, nunca como cero nin como valor desfavorable.

Un `temporary_failure` confirma que a ruta segue publicada e pódese repetir
máis tarde. Un `503` indica que a publicación cambiou dúas veces durante a
valoración; unha petición nova valora a revisión vixente. O `404` e o `500`
non achegan datos da ruta.

A resposta omite todo o que tampouco aparece no detalle, a identidade da
revisión, os identificadores dos obxectivos de predición e a causa interna
dun fallo temporal.

## Valoración dunha localización

`POST /api/v1/location-evaluations` (`evaluateLocation`) describe a
valoración dunha coordenada WGS 84 confirmada para unha xanela de dúas, catro
ou seis horas. A coordenada viaxa só no corpo JSON, nunca no URL:

```json
{ "latitude": 42.8806, "longitude": -8.5457, "durationHours": 2 }
```

Os tres campos son obrigatorios, sen valores por defecto; `latitude` está en
[-90, 90], `longitude` en [-180, 180] e `durationHours` é 2, 4 ou 6. Un corpo
ausente, mal formado, que non sexa JSON, cun campo descoñecido ou cun valor
fóra do contrato responde `400 {"code":"invalid_request"}` antes de chegar á
operación, como tamén calquera query string non baleira; un `?` sen parámetros
non conta como query. Os fallos ao descodificar o corpo tamén responden o
`400 invalid_request`
xenérico, en JSON e con `Cache-Control: no-store`; non devolven detalles do
descodificador. O rexistro da negativa non inclúe o corpo nin a coordenada.
Outros métodos sobre a mesma ruta seguen respondendo o `405` do
enrutador xerado.

**Composición.** `app.NewHandler` e `app.NewHandlerWithEvaluation` aceptan
`app.WithLocationEvaluation`, que entrega a operación ao adaptador de
`internal/locationexperience/publicapi`; constrúese unha soa vez para que as
súas copias compartan o límite de admisión. Sen esa opción, unha petición
válida chega á operación e responde o `500 {"status":"error"}` xenérico, sen
datos nin coordenadas no rexistro. O servidor da aplicación compóna coa
consulta real: o límite oficial de Galicia, a consulta puntual de MeteoSIX coa
clave configurada e a súa caché técnica no grupo PostgreSQL compartido. As
probas do contrato compoñen a operación cunha consulta determinista e
percorren o enrutador xerado real. As probas de integración executan o ciclo
de vida real da API sobre HTTP, con PostgreSQL/PostGIS e un dobre local de
MeteoSIX, sen rede externa. As peticións a MeteoSIX non reenvían ningunha
cabeceira de quen consulta, como `Referer`, `Cookie` ou `X-Forwarded-For`.
As páxinas `/localizacions/` e `/es/localizaciones/` usan esta operación ao
confirmar un punto; véxase
[consultar as xanelas dun punto](../how-to/consult-location-windows.md).

O adaptador volve validar o corpo antes de calquera efecto e admite como
máximo dezaseis consultas simultáneas por instancia. Non hai cola nin espera: a decimoséptima responde
`503 busy` sen consultar. A praza mantense durante a consulta e a proxección e
libérase en calquera saída. Aparte, o provedor numérico da consulta
(`internal/locationexperience/providerlimit`) admite como máximo catro
descargas numéricas simultáneas por proceso; un fallo de caché que as atopa
ocupadas responde tamén `503 busy`, sen chamar a MeteoSIX nin á información
solar, e non `200` con `temporary_failure`, que segue reservado aos fallos
reais da predición. Unha consulta servida desde a caché non ocupa esas
prazas. A API de produción compón un único límite por proceso. Un único orzamento de oito segundos abrangue a
consulta e a proxección; o caso de uso reutiliza o prazo do adaptador sen
reinicialo. Se vence durante a proxección, descártase o resultado tardío e
respóndese `200` con `temporary_failure`, aínda que o provedor numérico
estivese saturado.
Se o orzamento se esgota antes de coñecer a elixibilidade, a resposta é `503
eligibility_unavailable`; despois, `200` con `temporary_failure`. A
cancelación ou o prazo de quen chama prevalecen sobre calquera resultado
tardío e non producen resposta de localización: se quen chama cancelou, o
transporte non escribe nada, aínda que a operación xa rematase, e só rexistra
un fallo que non sexa a propia cancelación; un prazo de quen chama esgotado,
tamén no momento da entrega, responde o
`500` xenérico cun único rexistro do transporte. Un defecto da consulta ou
unha avaliación que non se pode proxectar responden o `500` xenérico. O
adaptador rexistra a elixibilidade non dispoñible e o fallo temporal da
predición, cada un cunha mensaxe fixa sen causa nin coordenada.

A `200`
`LocationEvaluationResponse` leva a coordenada seleccionada `selected`,
`durationHours`, o instante UTC `consultedAt` e `evaluation`, cun destes
estados:

| `status` / `reason` | Contido |
|---|---|
| `ready` | `policyVersion`, `forecast`, `point` e polo menos unha xanela en `candidates`. |
| `no_forecast` / `no_usable_run` | Ningún outro campo. |
| `no_forecast` / `no_horizon` | `policyVersion`, `forecast`, `point` e `candidates` baleiro. |
| `insufficient_horizon` / `horizon_shorter_than_duration` | `policyVersion`, `forecast`, `point` e `candidates` baleiro. |
| `temporary_failure` | Ningún outro campo. |

`point` contén a coordenada normalizada `forecastCoordinate` e as coordenadas
efectivas por variable en `effectivePoints`; as xanelas candidatas teñen a
mesma forma ca nunha ruta e toda evidencia leva `pointOrder: 1`. As negativas
usan `LocationApiError`: `400 invalid_request`, `422 outside_galicia` se a
coordenada queda fóra do límite oficial de Galicia, e `503
eligibility_unavailable` ou `503 busy` cando non se pode comprobar a
elixibilidade ou a capacidade de consultas ou de descargas numéricas está
saturada. Ningunha destas respostas repite a coordenada.

## Busca de nomes xeográficos

`POST /api/v1/geographic-name-searches` (`searchGeographicNames`) describe a
busca dun texto enviado entre as poboacións de CartoCiudad e os elementos
admitidos do NGBE. O texto viaxa só no corpo JSON, nunca no URL:

```json
{ "text": "San Martiño" }
```

`text` é obrigatorio e ningún outro campo se admite. Recortado, debe ser
UTF-8 válido de 2 a 100 puntos de código sen caracteres de control; non se
normaliza.

**Estado.** A operación está rexistrada no contrato e no enrutador xerado.
A aplicación compón a busca por defecto cos provedores oficiais, a través da
opción `app.WithGeographicNameSearch`, ao redor do adaptador de busca de
location-experience e dun límite de catro operacións simultáneas compartido coa
resolución, sen cola nin espera. A busca ten un prazo propio de cinco segundos.
Unha composición sen esa opción responde a unha petición válida o
`500 {"status":"error"}` xenérico, sen o texto no rexistro. A busca só delega
a busca: non toca rutas, base de datos, predición nin elixibilidade, e a
avaliación de localizacións segue a súa propia opción.

**Transporte.** O servidor HTTP xa aplica á operación estas garantías, sexa
cal sexa a composición que a sirva:

- Rexeita calquera query string non baleira, incluídos parámetros
  descoñecidos, baleiros, repetidos ou mal formados, co `400 invalid_request`
  e sen indicar o motivo. Un `?` sen parámetros non conta como query.
- Antes de decodificar, o corpo, limitado aos 1024 bytes comúns, debe ser
  UTF-8 válido e conter un único valor JSON: bytes inválidos ou contido
  despois do obxecto responden o mesmo `400`, en lugar de chegar á busca
  substituídos ou ignorados. Algunhas codificacións JSON moi longas dun texto
  válido superan o límite e rexéitanse como corpo excesivo.
- Se o cliente cancela a petición, non se intenta ningunha resposta, nin
  sequera unha xa calculada. Un prazo da petición esgotado, mesmo no momento
  de entregar a resposta, responde o `500` xenérico.
- Ningunha negativa nin fallo rexistra ou repite o texto enviado.

A `200` `GeographicNameSearchResponse` leva `results`, unha lista de cero a dez
resultados na orde das fontes, e `mayBeIncomplete`, ambos obrigatorios; nunca
repite o texto. A orde non implica ningunha elección, e escoller un resultado
aínda require resolvelo e comprobar a elixibilidade do punto. Cada resultado
leva `source`, `id`, `name` e `kind`, e `municipality` e `province` só cando a
fonte os achega:

| `source` | `kind` | Coordenada |
|---|---|---|
| `cartociudad_population` | `{"code":"population"}` | Ningunha: a poboación queda sen resolver e nunca publica o punto 0,0 da fonte. |
| `ngbe` | `{"code":"ngbe","ngbeCode":"2.1.8"}` co código oficial verificado | `coordinate` WGS 84 verificada, obrigatoria. |

`mayBeIncomplete` é `true` cando se sabe que a lista pode non ser exhaustiva:
máis de dez resultados admisibles, un máximo da fonte, unha entrada inutilizable,
unha petición fallida a unha fonte, unha consulta NGBE fallida ou discordante, ou
o esgotamento do prazo propio da busca. `results` baleiro con
`mayBeIncomplete: false` significa que todas as fontes responderon e nada
coincidiu. As negativas usan `GeographicNameSearchApiError`: `400
invalid_request`, `503 source_unavailable` se unha fonte fallou e non quedou
ningún resultado, que nunca se presenta como ausencia de coincidencias, e
`503 busy` se a capacidade de busca está saturada; ningunha repite o texto.

## Resolución dun nome xeográfico

`POST /api/v1/geographic-name-resolutions` (`resolveGeographicName`) describe a
resolución dun resultado escollido explicitamente nos seus metadatos actuais e
nun punto representativo utilizable:

```json
{ "source": "ngbe", "id": "1849158" }
```

`source` e `id` son obrigatorios e ningún outro campo se admite: nin URL, nin
coordenada, nin nome, nin orde, nin texto. Con `cartociudad_population`, `id`
cumpre `^[A-Za-z0-9_.:-]{1,64}$`; con `ngbe`, `^[0-9]{1,20}$`. O identificador
consérvase tal como chega, incluídos os ceros á esquerda.

A operación rexeita con `400 invalid_request`, antes de chegar a ela, calquera
query string non baleira (un `?` sen parámetros non conta), un corpo de máis de
1.024 bytes, UTF-8 inválido, contido despois do valor JSON e calquera corpo que
incumpra o esquema. Un corpo válido chega sen cambios á descodificación xerada.
Ningunha negativa do transporte nin o seu rexistro repite o identificador. Quen
se desconecta non recibe resposta, aínda que o resultado chegue tarde, e un
prazo de quen chama vencido ao entregar a resposta dá o `500 {"status":"error"}`
xenérico.

**Estado.** A aplicación compón a resolución por defecto cos provedores
oficiais, a través da opción `app.WithGeographicNameResolution`, ao redor do
adaptador de resolución de location-experience e do mesmo límite de catro
operacións simultáneas ca a busca. A resolución ten un prazo propio de tres
segundos. Unha composición sen esa opción responde a unha selección
válida o `500 {"status":"error"}` xenérico, sen o identificador no rexistro. A
resolución só delega a resolución. Nin ela nin a busca consultan a base de datos
nin o provedor meteorolóxico, polo que, unha vez iniciada a API, seguen
respondendo aínda que a consulta meteorolóxica non poida facerse; o inicio segue
exixindo a mesma configuración e a preparación segue sen comprobar as fontes de
nomes.

A `200` `ResolvedGeographicName` leva `source`, `id`, `name`, `kind` e unha
`coordinate` WGS 84 obrigatoria distinta de 0,0, e `municipality` e `province`
só cando a fonte os achega. `kind` ten a mesma forma que na busca. Resolver non
consulta a predición nin a elixibilidade: un punto utilizable fóra de Galicia
responde `200`, e só a confirmación do punto comproba se é elixible.

As negativas usan `GeographicNameResolutionApiError` e nunca repiten o
identificador, un nome nin unha coordenada: `400 invalid_request`; `404
result_unavailable` se o resultado falta, xa non coincide coa selección, non ten
punto utilizable ou pertence a unha clase excluída; `503 source_unavailable` se
a fonte falla ou se esgota o prazo propio da resolución; e `503 busy` se está
saturada a capacidade compartida coa busca.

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

O campo obrigatorio `origin` distingue como chegou a ruta ao catálogo e, con
el, a forma da resposta: `manual` para unha ruta do fluxo editorial e `synced`
para unha importada dunha fonte aberta. Os campos dunha ruta manual son:

| Campo | Contido |
|---|---|
| `id` | Identificador estable da ruta. |
| `origin` | `manual`. |
| `name`, `shortDescription` | Texto galego en `gl`; `es` só aparece se os dous textos españois existen e foron revisados. Nunca hai tradución automática. |
| `distanceMeters` | Distancia calculada da pista. |
| `ascentMeters` | Desnivel positivo calculado do GPX ou, se non existe, o desnivel editorial documentado. |
| `intendedDurationMinutes` | Duración prevista sen redondear; o consumidor toma o teito en horas. |
| `rights` | `author`, `source`, `rightsBasis` (`license` ou `express_permission`) e `publicAttribution`. |
| `accessReviewedOn` | Día natural, en `Europe/Madrid`, da última revisión do acceso. |
| `evaluationPoints` | De tres a cinco puntos en orde editorial (`order` desde 1), con `latitude`, `longitude` e `altitudeMeters` opcional: a altitude editorial ou, se falta, a elevación GPX. Cada punto é un vértice da pista. |
| `track` | Xeometría GeoJSON `LineString` con todos os vértices da pista en WGS 84 e orde `[lonxitude, latitude]`, sen simplificar. |

Unha ruta `synced` conserva `id`, `distanceMeters`, `evaluationPoints` e
`track`, e cambia os demais:

| Campo | Contido |
|---|---|
| `origin` | `synced`. |
| `name` | `text`, o nome tal como o dá a fonte, e `lang`: `gl`, `es` ou `und` se non se puido determinar. |
| `shortDescription` | Só aparece se a fonte ofrece unha descrición galega; nunca se enche nin se traduce. |
| `accessReviewedOn` | Non existe: ninguén revisou o acceso. |
| `ascentMeters` | Desnivel positivo derivado do trazado e do modelo de elevación identificado en `source`; as altitudes dos puntos proceden del. |
| `intendedDurationMinutes` | De 1 a 720 minutos, indicada pola fonte ou estimada segundo `source.durationKind`. |
| `rights` | `author`, `source` (o enderezo do rexistro), `rightsBasis` (sempre `open_license`) e `publicAttribution`. |
| `source.provider`, `source.url` | `osm` ou `xunta`, e o enderezo do rexistro na fonte. |
| `source.license`, `source.licenseUrl`, `source.attribution`, `source.attributionUrl` | Licenza e atribución que hai que conservar ao reutilizar os datos da ruta. |
| `source.extractedOn` | Día natural, en `Europe/Madrid`, en que se leu a fonte. |
| `source.updatedOn`, `source.updatedOnKind` | Día da última actualización e que o data: o rexistro (`source_record`), o ficheiro distribuído (`source_file`) ou só a extracción (`extraction`), caso en que coincide con `extractedOn`. |
| `source.durationKind` | `declared` ou `estimated`. |
| `source.character` | `tourist_route` se a fonte describe o trazado como turístico e non como oficial; noutro caso non aparece. |
| `source.elevationSource` | `model`, `license`, `licenseUrl` e `attribution` do modelo de elevación. |

Estes datos son os da fonte: Sae Fora non comprobou o estado nin o acceso
dunha ruta sincronizada, e a referencia homologada dunha ruta de OpenStreetMap
procede da súa comunidade. As rutas que publica a
[sincronización administrativa](cli.md#sincronización-de-rutas)
aparecen no mesmo catálogo ca as rutas manuais mentres sigan elixibles.

A resposta nunca inclúe o GPX orixinal, a descrición dos dereitos, a proba ou
a caducidade do permiso, os estados de revisión, as decisións, os actores, os
motivos, os números de revisión, o estado de preparación ou retirada, as
referencias dos obxectivos de predición nin categorías meteorolóxicas. Tampouco
inclúe a clave interna da fonte, a data do portal, a versión nin os resumos
criptográficos dunha ruta sincronizada. Non hai
descarga pública do GPX.

`Cache-Control: no-store` impide que unha caché sirva a ruta despois do
instante en que caduca o seu permiso.

## Listaxe de rutas

`GET /api/v1/routes` devolve resumos lixeiros das rutas cuxa revisión pública
vixente é elixible no instante da petición, coa mesma regra ca o detalle, en
orde ascendente de identificador. Serve o catálogo e o mapa; non inclúe
busca de texto, ordenación por relevancia nin categorías meteorolóxicas.

| Parámetro | Contido |
|---|---|
| `limit` | Tamaño da páxina, de 1 a 100; 20 se se omite. |
| `bbox` | Área opcional `oeste,sur,leste,norte` en graos WGS 84. Só se listan as rutas cuxa pista real corta a área, bordo incluído; o punto de inicio pode quedar fóra. O oeste ha de ser menor ca o leste e o sur menor ca o norte; non se admiten caixas degradadas nin que crucen o antimeridiano. Unha área válida sen rutas devolve unha páxina baleira. |
| `maxDurationMinutes` | Duración máxima opcional en minutos, de 1 a 2147483647. Só se listan as rutas cuxa duración prevista `intendedDurationMinutes`, sen redondear, é menor ou igual ca ela; con 240 entran 220 e 240 e quedan fóra 241 e 250. O filtro aplícase antes de paxinar, xunto coa `bbox` e a elixibilidade. Se se omite, non hai filtro de duración e entran tamén as rutas de máis de 12 horas. Admítese calquera enteiro do rango, non só valores de horas enteiras. Escríbese cunha ou máis cifras decimais ASCII, sen signo nin espazos; admítense ceros á esquerda, polo que `0240` e `240` son o mesmo máximo. |
| `cursor` | Continuación opaca, como máximo de 1024 caracteres, tomada de `nextCursor`. A petición ha de repetir o mesmo `limit` efectivo, a mesma `bbox` e o mesmo `maxDurationMinutes`, ou omitilo se a páxina anterior non o tiña; omitir `limit` equivale a 20, e dúas `bbox` ou dous máximos numericamente iguais son o mesmo. Para cambiar o filtro hai que comezar de novo sen `cursor`. O formato pode cambiar; os cursores emitidos por versións anteriores da API seguen sendo válidos coas mesmas condicións. |

Un parámetro repetido, un número non finito, unha coordenada fóra de rango,
un `maxDurationMinutes` baleiro, cero, fóra de rango, con signo, espazos,
decimais, expoñente ou cifras non ASCII, ou un cursor mal formado, dunha
versión descoñecida ou doutra petición responden o mesmo `400`, sen indicar o
parámetro nin o motivo e sen consultar o catálogo. Os escapes URL mal formados
ou un punto e coma sen codificar no valor de `maxDurationMinutes` tamén se
rexeitan; nunca se interpretan como ausencia do filtro.

Exemplo de resposta a `GET /api/v1/routes?limit=1` cando hai máis rutas:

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
| `items` | Resumos da páxina; `[]` se non hai ningún. |
| `nextCursor` | Continuación da seguinte páxina; non aparece na última. Non hai total, número de páxina nin cursor cara atrás. |
| `origin`, `id`, `name`, `shortDescription`, `distanceMeters`, `ascentMeters`, `intendedDurationMinutes` | Igual ca no detalle, coas mesmas formas para cada `origin`. |
| `bbox` | Extensión da pista completa como `[oeste, sur, leste, norte]`; pode exceder a área pedida e é degradada nun eixe se a pista é recta. |

Para continuar unha listaxe filtrada repítense todos os parámetros da
páxina anterior e engádese o seu `nextCursor`:

```text
GET /api/v1/routes?limit=20&bbox=-9.3,41.8,-6.7,43.8&maxDurationMinutes=240
GET /api/v1/routes?limit=20&bbox=-9.3,41.8,-6.7,43.8&maxDurationMinutes=240&cursor=<nextCursor>
```

O resumo omite a pista, os puntos de avaliación, os dereitos e a atribución,
a data de revisión do acceso, a procedencia dunha ruta sincronizada e todo o
que tampouco aparece no detalle.

Cada páxina avalía a elixibilidade de novo e continúa despois do último
identificador da anterior; non é unha instantánea do catálogo. Entre páxinas
pode aparecer unha ruta nova cun identificador posterior ao cursor, mentres que
unha anterior só aparece nun percorrido novo. Unha retirada ou unha caducidade
poden eliminar resultados pendentes e unha substitución pode cambiar o seu
resumo. Unha ruta elixible que non cambia aparece unha soa vez. O cursor segue
sendo válido aínda que a súa última ruta xa non sexa elixible; non concede
ningún acceso.

A lectura ten o mesmo límite de cinco segundos ca o detalle e as respostas
definen `Cache-Control: no-store`.

## Observacións históricas

`GET /api/v1/observation-stations` lista as estacións do arquivo con
identificador, nome, latitude e lonxitude WGS 84, e `altitudeMeters` cando
a fonte ofrece a altitude da estación. `firstDate` e `lastDate` (`AAAA-MM-DD`,
UTC) delimitan os días con algún valor orixinal ou interpolado arquivado, os
mesmos que conta a cobertura; pode haber ocos entre esas datas. Unha estación
sen valores arquivados aparece sen ningún dos dous campos.
`GET /api/v1/observation-stations/{stationId}/days/{date}` consulta o día UTC
`AAAA-MM-DD` da estación. Unha estación coñecida sen rexistros nun día xa
arquivado devolve `200` cunha lista baleira. Unha estación descoñecida, unha
data inválida ou unha data posterior ao último día arquivado da estación
devolve `400`, porque a ausencia de rexistros aínda non se comprobou. Un fallo de lectura devolve `500`. A API le PostgreSQL,
polo que unha interrupción de MeteoGalicia non impide ler o arquivo.
O resultado conserva as unidades e códigos de calidade da fonte e inclúe
ligazóns á fonte e á licenza. A medida pode faltar para algún parámetro.
A cobertura indica o primeiro e o último día con valor e cantos días
contribúen por parámetro. Pode haber ocos entre esas datas.

`GET /api/v1/observation-stations/{stationId}/days/{date}/hours` consulta o
detalle horario, con lecturas etiquetadas desde as 01:00 UTC da data ata as
00:00 UTC do día seguinte, ambas incluídas. Cada medida conserva a marca UTC,
o parámetro, a unidade e o código de calidade da fonte. As calidades 1 e 5
inclúen o valor cando está dispoñible. As magnitudes e os instantes dispoñibles
dependen da serie horaria da estación.

A primeira consulta válida recupera dous bloques de ata 12 horas de MeteoGalicia.
O arquivo reutiliza a primeira xanela recuperada con éxito, tamén se está baleira.
Un `200` pode conter unha lista parcial ou baleira. Unha estación descoñecida,
unha data posterior á última arquivada ou un día sen ningunha medida diaria
arquivada devolve `400` sen consultar a fonte. Un proceso recupera ata catro
xanelas novas á vez; as arquivadas sérvense sempre. Un `503` con código
`source_unavailable` indica un fallo da fonte, e `busy`, que a capacidade está
ocupada. En ambos casos pódese reintentar. O resumo diario sérvese de forma
independente.

`GET /api/v1/observation-stations/{stationId}/days/{date}/comparisons` le o
arquivo diario sen contactar con MeteoGalicia. Unha estación descoñecida,
unha data inválida ou posterior ao último día arquivado devolve `400`. Un
fallo de lectura devolve `500`. Unha data xa arquivada pode ter comparacións
aínda que ese día non teña medidas. Se ningunha serie pode contribuír, a
resposta é `200` con `series: []`.

Cada serie agrupa un parámetro e a súa unidade de orixe. Só contan valores
orixinais válidos (código 1), incluído o cero. Para cada ano do arquivo da
estación no que esa data xa está arquivada, a resposta indica a medida na
mesma data cando existe e cantos
días válidos achega a xanela inclusiva de ±15 días. Para o 29 de febreiro, as
datas exactas só existen en anos bisestos. Nos demais, a xanela céntrase no
28 de febreiro. A xanela pode cruzar de ano e a referencia exclúe o ano
consultado. Cada ano con datos achega a mediana da súa xanela. Cando
contribúen polo menos tres anos, a resposta inclúe a mediana desas medianas.

O selector web está dispoñible en `/observacions/` e `/es/observaciones/`.
Ao abrir un día, o detalle mostra a hora en Galicia co desfase UTC para
identificar cada lectura tamén no cambio de hora. Se falla a carga das horas
ou das comparacións, o resto do día mantense dispoñible.
Os parámetros `station` e `date` do enderezo permiten volver abrir a mesma
consulta.
