# Preparar e reiniciar o contorno local

Executa estas ordes desde a raíz do repositorio. Precisas as versións de Go e
Node indicadas en `go.mod` e `.node-version`, npm, Make e Docker Compose. En
macOS podes iniciar Colima antes de usar Docker:

```sh
colima start
docker info
```

A imaxe PostGIS do proxecto é `linux/amd64`; en Apple Silicon Docker emúlaa.
Non cambies a plataforma da imaxe para facer desaparecer o aviso de
arquitectura. Prepara as dependencias e a base local:

```sh
make bootstrap
make dev-db
make migrate
export DATABASE_URL='postgres://saefora:development-only@127.0.0.1:55432/saefora?sslmode=disable'
go run ./cmd/admin forecast status
```

`make bootstrap` non inicia servizos. `make dev-db` usa a base de desenvolvemento
do ficheiro [`deploy/dev/compose.yaml`](../../deploy/dev/compose.yaml). O
`DATABASE_URL` exportado é necesario para as ordes `go run`; o valor por
defecto de Make non se exporta ao teu shell. O comando `status` debe poder ler
a base aínda que non exista ningunha sincronización.

## Arrancar a API

A API esixe ademais `ROUTE_PUBLICATION_TOKEN_KEY` e `METEOSIX_API_KEY`.
Exporta ambas no teu shell, sen gardalas en ficheiros rastrexados: a
aplicación non carga `.env`. Usa a túa propia clave de MeteoSIX; a de
[`.env.example`](../../.env.example) é un marcador. Arrancar non chama a
MeteoSIX, polo que o arranque non comproba que a clave sexa válida.

```sh
export ROUTE_PUBLICATION_TOKEN_KEY="$(openssl rand -base64 32)"
read -rs METEOSIX_API_KEY && export METEOSIX_API_KEY
go run ./cmd/api
```

Se falta unha variable ou está en branco, a API remata co estado 2 antes de
conectar coa base e o rexistro nomea só a variable, por exemplo
`METEOSIX_API_KEY is required`. Ningún erro nin rexistro mostra o valor;
comproba só se está definida, sen imprimila:

```sh
test -n "${METEOSIX_API_KEY//[[:space:]]/}" && echo definida || echo falta
```

## Actualizar PostGIS nun volume existente

Cando cambia a imaxe fixada, `make dev-db` recrea o contedor co mesmo volume,
pero a extensión da base segue na versión anterior ata actualizala. Faino unha
vez, sen perder datos:

```sh
make dev-db
docker compose -f deploy/dev/compose.yaml exec postgres \
  psql -U saefora -d saefora -c 'ALTER EXTENSION postgis UPDATE'
```

## Volver a un volume baleiro

Isto **elimina os datos da base local de desenvolvemento**. Comproba antes que
non hai nada que queiras conservar e que estás a usar o proxecto Compose deste
repositorio:

```sh
docker compose -f deploy/dev/compose.yaml ps
docker compose -f deploy/dev/compose.yaml down -v
make dev-db
make migrate
```

Non uses `down -v` sobre un contorno compartido. Para unha base xa creada á
que só lle faltan migracións, executa unicamente `make migrate`. Consulta a
[configuración](../reference/environment.md) se precisas outro `DATABASE_URL`.
