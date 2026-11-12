# Variables de ambiente

A aplicación le o ambiente do proceso; non carga ficheiros `.env`.
[`.env.example`](../../.env.example) mostra nomes e un valor local de exemplo.

| Variable | Uso |
|---|---|
| `DATABASE_URL` | Obrigatoria para a API e as ordes de predición, valoración e catálogo que acceden á base de datos. `make migrate` usa por defecto a base local de desenvolvemento. |
| `ROUTE_PUBLICATION_TOKEN_KEY` | Obrigatoria en cada arranque da API: codificación base64 estándar, con recheo, de exactamente 32 bytes. Asina os tokens públicos das revisións publicadas. Consulta [a clave de sinatura de publicacións](#clave-de-sinatura-de-publicacións). |
| `HTTP_ADDR` | Enderezo da API; por defecto `127.0.0.1:8080`. Para servir a comprobación interna de dispoñibilidade de rutas debe ser unha IP literal de loopback cun porto numérico; un comodín como `0.0.0.0` ou `:8080`, unha IP non loopback ou un nome como `localhost` rexéitanse ao montar o servidor. |
| `METEOSIX_API_KEY` | Obrigatoria en cada arranque da API e para `worker forecast sync` e `admin forecast point`; a proba en vivo úsaa só cando se invoca expresamente. Consulta [a clave de MeteoSIX na API](#clave-de-meteosix-na-api). |
| `NUXT_PUBLIC_ROUTE_MAP_STYLE_URL` | Opcional ao construír o cliente web e as páxinas estáticas. Pese ao nome, substitúe o estilo de cartografía de todos os mapas do sitio: o detalle e o catálogo das rutas e o mapa opcional das entradas de localización. Por defecto é o Mapa Ciudadano do IGN. Queda incluído nas páxinas estáticas: cambialo require reconstruílas. Consulta [a cartografía das rutas](../explanation/route-cartography.md) e [o mapa opcional da consulta](../explanation/location-consultation.md#mapa-opcional). |

## Clave de sinatura de publicacións

A API valida `ROUTE_PUBLICATION_TOKEN_KEY` antes de abrir a conexión coa base
de datos e de escoitar. Se falta, está baleira, non é base64 estándar
canónico con recheo ou non decodifica a 32 bytes, remata co estado de
configuración e o erro nomea só a variable, nunca o valor. Non hai xeración
automática nin opción para desactivala; non reutilices a clave de MeteoSIX.

Xera unha clave local e gárdaa fóra dos ficheiros rastrexados:

```sh
openssl rand -base64 32
```

Todas as instancias da API deben compartir a mesma clave. Rotala cambia
todos os tokens de publicación aínda que ningunha ruta cambie. O token só
identifica unha revisión publicada; non é unha credencial de autorización.
As probas que arrincan a API xeran a súa propia clave desbotable.

## Clave de MeteoSIX na API

A API valida `METEOSIX_API_KEY` xunto coa clave de sinatura, antes de ler as
migracións, abrir a conexión coa base de datos e escoitar. Elimina os espazos
dos extremos; se falta ou queda baleira, remata co estado de configuración 2 e
o erro nomea só a variable. Non se valida o seu formato nin se consulta
MeteoSIX ao arrincar, polo que a dispoñibilidade do provedor non afecta á
preparación da API. A configuración garda a clave nun tipo que a substitúe por
`[REDACTED]` ao formatala, rexistrala ou serializala en JSON.

Non gardes unha clave real en ficheiros rastrexados. As variables de Make que
modifican as comprobacións ou o bootstrap figuran na
[referencia de Make](make-and-quality.md).

## Provedores de nomes xeográficos

A busca e a resolución de nomes xeográficos non teñen variables de ambiente nin
cambian a configuración de arranque. Os extremos oficiais de CartoCiudad e do
NGBE están fixados no código, sen interruptor de activación nin opción para
substituílos, e construír os seus clientes non fai ningunha petición. O estado
de cada operación na API figura na [referencia da API](http-api.md).
