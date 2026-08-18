# Ferramentas de xeración

As ferramentas de Go decláranse con directivas `tool` en `go.mod` e execútanse mediante `go tool`. Isto mantén as súas versións no grafo reproducible do módulo sen depender de instalacións globais.

Versións iniciais aprobadas:

- `oapi-codegen` 2.8.x para o servidor estrito sobre `net/http`.
- `sqlc` 1.31.x para código Go tipado a partir de SQL.
- Goose 3.27.x para migracións SQL.

Non se debe actualizar unha ferramenta con `@latest`. Cada cambio de versión revisará as notas de publicación, o diff xerado e o resultado de `make check`.
