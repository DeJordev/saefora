# Xerar as páxinas estáticas das rutas

[English](../en/how-to/generate-route-pages.md)

A xeración de rutas crea nun directorio local o HTML e a carga útil de cada ruta publicada nos cinco idiomas (`gl`, `es`, `en`, `fr` e `de`; en `en`, `fr` e `de` o nome e descrición aparecen en galego). Vai separada do build xeral do sitio, non recibe a clave de sinatura nin desprega nada.

## Xerar

Coa API local en marcha e rutas publicadas, desde a raíz do repositorio:

```sh
npm --prefix web run build:routes -- --api-base http://127.0.0.1:8080 --output "$ROUTE_PAGES_DIR"
```

`ROUTE_PAGES_DIR` debe ser unha ruta absoluta fóra de `web`. A variable opcional `SAEFORA_SITE_ORIGIN` fixa a orixe de `robots.txt` e `sitemap.xml` (por defecto `https://saefora.com`, só `http`/`https` sen ruta, credenciais, consulta nin fragmento; as canónicas seguen apuntando a `https://saefora.com`). A orde le a entrada, executa `nuxt generate`, ordena a saída e activa a versión (`activated <versión> with <n> routes`). Ctrl+C cancela conservando a versión anterior. Non a lances á vez que `make build` (comparten a caché de Nuxt).

Sen API (p. ex. no primeiro despregamento), usa `--empty-catalog`:

```sh
npm --prefix web run build:routes -- --empty-catalog --output "$ROUTE_PAGES_DIR"
```

Xera unha versión completa sen rutas: sitio, carcasas, documentos de erro e `sitemap.xml` coas corenta páxinas de sección. `--api-base` e `--empty-catalog` son excluíntes.

## Entrada pública

[`web/scripts/route-detail-input.mjs`](../../web/scripts/route-detail-input.mjs) le só dunha API local de loopback (`http://127.0.0.1:8080`). Percorre `listRoutes` de 20 en 20 e despois pide `getRouteEvaluation` de forma secuencial (10 s por petición, sen reintentos). Só garda ruta e `publicationToken` en `{id}.json` con claves ordenadas; se unha ruta xa responde `404` omítea. Calquera cursor repetido, resposta inesperada ou erro aborta a xeración.

## Directorio de saída

[`web/scripts/build-routes.mjs`](../../web/scripts/build-routes.mjs) esixe un directorio baleiro ou coa marca `.saefora-route-pages` (nunca raíz do sistema, home nin `web`):

```text
.saefora-route-pages        marca de propiedade
releases/<nome>/            versións completas e validadas
current -> releases/<nome>  versión activa
staging-*/                  traballo en curso
```

Cada execución constrúe en `staging-*`, móvea a `releases/` e cambia `current` de xeito atómico. Se falla ou se cancela, `current` non cambia e borra `staging-*`.

## Contido dunha versión

```text
public/                                  sitio xeral (sen datos de rutas salvo listados do catálogo, páxinas territoriais e sitemap.xml)
artifacts/routes/[<lingua>/]<id>/<token>/  index.html e _payload.json da ruta
artifacts/shell/[<lingua>/]index.html      carcasa de carga por idioma
```

As páxinas de ruta móvense a `artifacts` e a xeración falla se falta ou sobra calquera ficheiro ou se aparece algún ID, token, nome, descrición ou atribución de ruta no sitio público ou nas carcasas (por iso `experimental.appManifest` está desactivado). A única excepción son `index.html` e `_payload.json` dos cinco catálogos e das [páxinas territoriais](../areas/routes.md#páxinas-territoriais), que levan o ID, nome, duración, distancia e desnivel de cada ruta: aí segue prohibido calquera token, descrición, atribución ou enderezo da fonte, e a xeración falla se falta a ligazón dunha ruta, se falta unha páxina territorial ou se aparece unha non prevista. Tamén falla se dúas fichas ou páxinas territoriais comparten título ou descrición, porque os buscadores non as distinguirían: o erro nomea as dúas páxinas. As fichas gardadas en `artifacts` poden nomear rutas próximas, pero a xeración falla se levan o token doutra ruta. O nome dunha ruta retirada pode seguir no listado ata a seguinte xeración; a súa ficha responde `404` de inmediato. Só despois escríbense `public/robots.txt` e `public/sitemap.xml` (40 páxinas de sección + as 5 URLs de cada ruta e de cada páxina territorial con `hreflang` e `x-default`, sen tokens; `lastmod` leva a data de extracción de cada ruta sincronizada e, nos catálogos, a máis recente, e omítese onde non hai data; coincide byte a byte con [`web/scripts/sitemap.mjs`](../../web/scripts/sitemap.mjs)).

Inclúe tamén `errors/404.html`, `errors/error.html` e as súas versións en `es/`, `en/`, `fr/` e `de/` (sen JS nin datos de rutas). Para servila coa [garda de rutas](../areas/routes.md#garda-de-dispoñibilidade), apunta a raíz web a `current/public`, os artefactos a `current/artifacts` e importa [`deploy/caddy/route-errors.caddy`](../../deploy/caddy/route-errors.caddy) con `current/errors` e `current/public`.

Volver ás [guías](README.md).
