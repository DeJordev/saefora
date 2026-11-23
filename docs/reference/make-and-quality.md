# Ordes Make e gates de calidade

[`Makefile`](../../Makefile) é a fonte dos targets; `make help` mostra a lista
actual. Os máis usados son:

| Target | Efecto |
|---|---|
| `bootstrap` | Descarga ferramentas Go (incluído Caddy fixado), dependencias npm e o navegador de proba. |
| `dev-db`, `migrate` | Inicia PostgreSQL/PostGIS local e aplica as migracións. |
| `generate` | Valida OpenAPI e rexenera código Go, cliente TypeScript e consultas sqlc. |
| `test`, `test-integration` | Probas unitarias e de scripts; integración contra a base de desenvolvemento, un paquete de cada vez. |
| `lint`, `build` | Formato, análise, tipos e compilación/prerender. |
| `check` | Xeración sen cambios, límite público, documentación, lint, probas e build. |
| `check-generated`, `check-boundary`, `check-docs` | Comprobacións individuais incluídas en `check`. |
| `dev` | Reservado: informa de que o arranque conxunto aínda non está conectado. |

`INSTALL_TEST_BROWSER=0` evita a descarga de Chromium no bootstrap. `RUN` filtra
as probas de integración mediante `go test -run`; `GO_TEST_FLAGS` pasa opcións
ás probas Go de `make test`. `make migrate` rexeita destinos non locais salvo
que se indique expresamente `ALLOW_REMOTE_MIGRATE=1`.

O gate público executa `make check` nas solicitudes de integración e nos
envíos a `main`, con permiso de lectura do repositorio. As probas de
integración e a proba en vivo do provedor son ordes separadas.
