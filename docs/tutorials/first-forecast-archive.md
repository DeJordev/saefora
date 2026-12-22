# Primeiro arquivo de predicións

[English](../en/tutorials/first-forecast-archive.md)

Neste titorial prepararás unha copia limpa de Sae Fora, rexistrarás un obxectivo de predición e comprobarás o teu primeiro arquivo. Os primeiros pasos funcionan sen clave nin rede; para sincronizar e consultar un punto precisas a túa propia clave de MeteoSIX.

Usa unha base local descartable (`docs-example` e `walkthrough` son etiquetas de aprendizaxe, non referencias reais). Executa todo desde a raíz da copia. Se xa tes datos locais que queiras conservar, usa outro contorno antes de comezar.

## 1. Preparar a copia e a base

Instala as versións de Go e Node indicadas en `go.mod` e `.node-version`, npm, Make e Docker Compose. En macOS con Colima, arrinca antes `colima start`.

```sh
git clone <URL_DO_REPOSITORIO> saefora-tutorial
cd saefora-tutorial
make bootstrap
make dev-db
make migrate
export DATABASE_URL='postgres://saefora:development-only@127.0.0.1:55432/saefora?sslmode=disable'
go run ./cmd/admin forecast status
```

`make migrate` aplica as migracións e `status` debe amosar `last_completed: none` nunha base nova. Exporta `DATABASE_URL` no teu shell porque Make non llo pasa a `go run`. Se falla algún requisito, revisa o [contorno local](../how-to/local-environment.md).

## 2. Rexistrar un obxectivo sen clave

```sh
go run ./cmd/admin forecast target register --source-capability docs-example --source-reference walkthrough --latitude 43 --longitude -8
go run ./cmd/admin forecast target list
```

A lista debe mostrar `docs-example/walkthrough` activo coa coordenada indicada. Xa tes unha referencia gardada, pero sen datos meteorolóxicos (o rexistro non chama a MeteoSIX). Este é o **punto de parada sen conexión** ata que teñas a clave.

## 3. Obter a clave e sincronizar

Solicita a túa clave na [páxina oficial de MeteoSIX](https://www.meteogalicia.gal/web/modelos-numericos/meteosix), tamén enlazada desde o [catálogo de datos da Xunta](https://abertos.xunta.gal/catalogo/medio-abiente/-/dataset/0274/predicion-meteoroloxica-oceanografica). É persoal: non a gardes no repositorio, nun `.env` versionado nin en rexistros compartidos. Expórtaa como `METEOSIX_API_KEY` sen imprimila e comproba só que existe:

```sh
test -n "$(printenv METEOSIX_API_KEY)"
go run ./cmd/worker forecast sync
go run ./cmd/admin forecast status
```

`sync` imprime en `stderr` un resumo JSON con `outcome`, `targets`, `succeeded`, `failed` e `promoted`. `status` mostra o traballo en `last_completed` e, se houbo promoción, o punteiro `promoted`. Un `partial` mantén ausencias explícitas (non é unha predición completa). Se sae `failed`, consulta a [guía de sincronización](../how-to/run-sync.md) antes de repetir.

## 4. Consultar un punto

Escolle unha coordenada WGS 84 que teñas permiso para consultar (non a engadas á documentación nin ao historial). Define `POINT_LATITUDE` e `POINT_LONGITUDE` e lanza:

```sh
test -n "${POINT_LATITUDE:-}" && test -n "${POINT_LONGITUDE:-}"
go run ./cmd/admin forecast point --latitude "$POINT_LATITUDE" --longitude "$POINT_LONGITUDE"
```

En `stdout` verás `outcome`, modelo, malla, execución, horizonte e centro da cela, ademais dos valores, ausencias e luz diúrna dispoñibles. `cache_filled` garda unha xeración nova, `cache_hit` reutilízaa e `uncached_*` responde sen gardar unha xeración completa. Consulta a [guía de consulta puntual](../how-to/point-query-and-prune.md) para interpretar cada resultado.

Ao rematar, `git status --short` debe seguir baleiro: os datos quedan só na base local. Se queres borrala, usa o [reinicio do volume local](../how-to/local-environment.md#volver-a-un-volume-baleiro), que elimina todo o volume de desenvolvemento.
