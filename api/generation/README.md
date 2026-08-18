# Ferramentas de xeración

As ferramentas de Go decláranse con directivas `tool` en `go.mod` e execútanse mediante `go tool`. Isto mantén as súas versións no grafo reproducible do módulo sen depender de instalacións globais.

Versións iniciais aprobadas:

- `oapi-codegen` 2.8.x para o servidor estrito sobre `net/http`.
- `sqlc` 1.31.x para código Go tipado a partir de SQL.
- Goose 3.27.x para migracións SQL.
- `@hey-api/openapi-ts` 0.99.0 para o cliente TypeScript sobre Fetch.
- TypeScript 5.9.3 para validar a saída xerada antes de crear a aplicación Nuxt.

As dependencias npm viven neste directorio para que a xeración do contrato non dependa do futuro manifesto da aplicación web. O `override` de `js-yaml` mantén a versión corrixida 4.3.1 fronte aos avisos de denegación de servizo das versións anteriores.

Non se debe actualizar unha ferramenta con `@latest`. Cada cambio de versión revisará as notas de publicación, o diff xerado e o resultado de `make check`.
