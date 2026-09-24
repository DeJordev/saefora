# API HTTP

O contrato canónico é [`api/openapi.yaml`](../../api/openapi.yaml). A API
actual expón só estes extremos operativos, sen autenticación:

| Método e ruta | Resultado |
|---|---|
| `GET /api/v1/health/live` | `200 {"status":"live"}`; `500 {"status":"error"}` ante fallo interno. |
| `GET /api/v1/health/ready` | `200 {"status":"ready"}`; `503 {"status":"unavailable"}` se a dependencia non está lista; `500 {"status":"error"}` ante fallo interno. |

Todas as respostas definen `Cache-Control: no-store` e JSON. Non existe aínda
un extremo HTTP de predición. Para o significado da dispoñibilidade, véxase
[vida e esquema](../explanation/readiness.md).
