# Ordes Make e gates de calidade

[English](../en/reference/make-and-quality.md)

O [`Makefile`](../../Makefile) define todos os targets; `make help` lista os actuais. Estes son os que usarás case sempre:

| Target | Efecto |
|---|---|
| `bootstrap` | Descarga ferramentas Go (incluído Caddy fixado), dependencias npm e o Chromium de proba. |
| `dev-db`, `migrate` | Levanta PostgreSQL/PostGIS local e aplica as migracións. |
| `generate` | Valida OpenAPI e rexenera o código Go, o cliente TypeScript e as consultas sqlc. |
| `test`, `test-integration` | Probas unitarias e de scripts; integración contra a base local, un paquete de cada vez. |
| `lint`, `build` | Formato, análise, tipos e compilación/prerender. |
| `check` | Comproba xeración sen cambios, límite público, documentación, lint, probas e build. |
| `check-generated`, `check-boundary`, `check-docs` | Cada comprobación de `check` por separado. |
| `dev` | Reservado: indica que o arranque conxunto aínda non está conectado. |

`INSTALL_TEST_BROWSER=0` salta a descarga de Chromium no bootstrap. `RUN` filtra as probas de integración con `go test -run`; `GO_TEST_FLAGS` pasa flags ás probas Go de `make test`. `make migrate` rexeita destinos non locais salvo que passes `ALLOW_REMOTE_MIGRATE=1`.

O gate público lanza `make check` en cada pull request e en cada push a `main`, só con permiso de lectura. As probas de integración e a proba en vivo do provedor execútanse á parte.
