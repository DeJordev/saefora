# Primeiro arquivo de predicións

Neste titorial prepararás unha copia limpa de Sae Fora, rexistrarás un
obxectivo de predición e comprobarás o seu primeiro arquivo. A parte inicial
funciona sen clave nin peticións externas. Para a sincronización e a consulta
puntual precisas unha clave propia de MeteoSIX.

Usa unha base local descartable: `docs-example` e `walkthrough` son procedencias
de aprendizaxe, non referencias de catálogo. As ordes executaranse desde a
raíz da copia. Se xa tes datos no servizo local do proxecto, usa outro contorno
antes de empezar; este titorial non os elimina.

## 1. Preparar a copia e a base

Instala as versións indicadas en `go.mod` e `.node-version`, npm, Make e Docker
Compose. En macOS con Colima, inicia primeiro `colima start`. Clona o
repositorio desde o seu URL e entra na copia:

```sh
git clone <URL_DO_REPOSITORIO> saefora-tutorial
cd saefora-tutorial
make bootstrap
make dev-db
make migrate
export DATABASE_URL='postgres://saefora:development-only@127.0.0.1:55432/saefora?sslmode=disable'
go run ./cmd/admin forecast status
```

`make migrate` debe aplicar as migracións; `status` debe mostrar
`last_completed: none` se esta base aínda non tivo unha sincronización. O
`DATABASE_URL` exportado é necesario para `go run`: o valor que usa Make non
se exporta automaticamente ao shell. Consulta o [contorno
local](../how-to/local-environment.md) se algún requisito falla.

## 2. Rexistrar un obxectivo sen clave

```sh
go run ./cmd/admin forecast target register --source-capability docs-example --source-reference walkthrough --latitude 43 --longitude -8
go run ./cmd/admin forecast target list
```

A lista debe incluír a referencia `docs-example/walkthrough` activa e a
coordenada solicitada. Xa tes unha referencia persistida, pero aínda non hai
unha serie meteorolóxica: o rexistro non chama a MeteoSIX. Este é o **punto de
parada sen conexión**. Podes volver aquí cando obteñas a clave.

## 3. Obter a clave e sincronizar

Solicita a túa clave seguindo a [páxina oficial de
MeteoSIX](https://www.meteogalicia.gal/web/modelos-numericos/meteosix),
enlazada tamén desde o [catálogo de datos da
Xunta](https://abertos.xunta.gal/catalogo/medio-abiente/-/dataset/0274/predicion-meteoroloxica-oceanografica).
É persoal: non a gardes no repositorio, nun ficheiro `.env` versionado nin na
saída compartida dun comando. Expórtaa no shell como `METEOSIX_API_KEY` sen
imprimir o seu valor e comproba só que está definida:

```sh
test -n "$(printenv METEOSIX_API_KEY)"
go run ./cmd/worker forecast sync
go run ./cmd/admin forecast status
```

`sync` escribe en stderr un resumo JSON co resultado e os contadores. Busca
`outcome`, `targets`, `succeeded`, `failed` e `promoted`. `status` debe mostrar
o traballo en `last_completed` e, se se promoveu unha execución, o seu punteiro
`promoted`. Un resultado `partial` conserva ausencias explícitas; non o
interpretes como unha predición completa. Se aparece `failed`, segue a
[guía de sincronización](../how-to/run-sync.md) antes de repetir a orde.

## 4. Consultar un punto

Escolle unha coordenada WGS 84 para a que teñas permiso de consulta. Non a
engadas á documentación nin a gardes no historial do repositorio. Define no
shell `POINT_LATITUDE` e `POINT_LONGITUDE` e executa:

```sh
test -n "${POINT_LATITUDE:-}" && test -n "${POINT_LONGITUDE:-}"
go run ./cmd/admin forecast point --latitude "$POINT_LATITUDE" --longitude "$POINT_LONGITUDE"
```

En stdout verás `outcome`, modelo, malla, execución, horizonte e centro da
cela; as liñas de valores, ausencias e información solar dependen dos datos
dispoñibles. `cache_filled` garda unha xeración e `cache_hit` reutilízaa;
`uncached_*` entrega datos sen unha xeración completa. A [guía da consulta
puntual](../how-to/point-query-and-prune.md) explica os resultados.

Ao rematar, `git status --short` debe estar baleiro: os datos de exemplo
quedan só na base local. Se queres retirala, consulta primeiro o [procedemento
de reinicio](../how-to/local-environment.md#volver-a-un-volume-baleiro), que
elimina todo o volume de desenvolvemento.
