# Preparar e reiniciar o contorno local

[English](../en/how-to/local-environment.md)

Executa estas ordes desde a raíz do repositorio. Precisas as versións de Go e Node indicadas en `go.mod` e `.node-version`, npm, Make e Docker Compose. En macOS podes arrincar Colima antes de usar Docker:

```sh
colima start
docker info
```

A imaxe de PostGIS é `linux/amd64`, así que en Apple Silicon Docker emúlaa. Non cambies a plataforma da imaxe para quitar o aviso de arquitectura. Prepara as dependencias e a base local:

```sh
make bootstrap
make dev-db
make migrate
export DATABASE_URL='postgres://saefora:development-only@127.0.0.1:55432/saefora?sslmode=disable'
go run ./cmd/admin forecast status
```

`make bootstrap` non levanta servizos. `make dev-db` usa a base definida en [`deploy/dev/compose.yaml`](../../deploy/dev/compose.yaml). Exporta `DATABASE_URL` no teu shell para as ordes `go run`, porque Make non o propaga. `status` debe responder mesmo sen ningunha sincronización previa.

## Arrancar a API

A API tamén require `ROUTE_PUBLICATION_TOKEN_KEY` e `METEOSIX_API_KEY`. Expórtaas no shell sen gardalas en ficheiros rastrexados: a aplicación non carga `.env`. Usa a túa propia clave de MeteoSIX (a de [`.env.example`](../../.env.example) é só un marcador). O arranque non chama a MeteoSIX, así que non valida se a clave funciona.

```sh
export ROUTE_PUBLICATION_TOKEN_KEY="$(openssl rand -base64 32)"
read -rs METEOSIX_API_KEY && export METEOSIX_API_KEY
go run ./cmd/api
```

Se falta unha variable ou está en branco, a API sae co estado `2` antes de abrir a base e só nomea a variable no rexistro (por exemplo, `METEOSIX_API_KEY is required`). Nunca imprime o valor; comproba só se está definida:

```sh
test -n "${METEOSIX_API_KEY//[[:space:]]/}" && echo definida || echo falta
```

## Actualizar PostGIS nun volume existente

Cando cambia a imaxe fixada, `make dev-db` recrea o contedor sobre o mesmo volume, pero a extensión da base segue na versión anterior ata actualizala. Execútao unha vez sen perder datos:

```sh
make dev-db
docker compose -f deploy/dev/compose.yaml exec postgres \
  psql -U saefora -d saefora -c 'ALTER EXTENSION postgis UPDATE'
```

## Volver a un volume baleiro

Isto **borra os datos da base local de desenvolvemento**. Comproba antes que non tes nada que conservar e que estás no proxecto Compose correcto:

```sh
docker compose -f deploy/dev/compose.yaml ps
docker compose -f deploy/dev/compose.yaml down -v
make dev-db
make migrate
```

Non uses `down -v` nun contorno compartido. Se a base xa existe e só lle faltan migracións, chega con `make migrate`. Consulta as [variables de ambiente](../reference/environment.md) para usar outro `DATABASE_URL`.
