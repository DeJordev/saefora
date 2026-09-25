# Mapa de paquetes

| Ruta | Responsabilidade |
|---|---|
| [`cmd/api`](../../cmd/api) | Entrada do proceso HTTP. |
| [`cmd/worker`](../../cmd/worker), [`cmd/admin`](../../cmd/admin) | Entrada das ordes dunha soa execución. |
| [`internal/platform`](../../internal/platform) | Configuración, base de datos e servidor HTTP. |
| [`internal/health`](../../internal/health) | Vida e dispoñibilidade. |
| [`internal/forecast`](../../internal/forecast) | Tipos meteorolóxicos e portos independentes da fonte. |
| [`internal/forecast/targets`](../../internal/forecast/targets) | Rexistro e ciclo de referencias. |
| [`internal/forecast/ingestion`](../../internal/forecast/ingestion), [`internal/forecast/sync`](../../internal/forecast/sync) | Inxestión dun obxectivo e coordinación da pasada. |
| [`internal/forecast/reads`](../../internal/forecast/reads), [`internal/forecast/pointquery`](../../internal/forecast/pointquery) | Lectura do arquivo e consulta puntual. |
| [`internal/forecast/operations`](../../internal/forecast/operations), [`internal/forecast/prune`](../../internal/forecast/prune) | Estado operativo e retención. |
| [`internal/forecast/meteosix`](../../internal/forecast/meteosix), [`internal/forecast/postgres`](../../internal/forecast/postgres) | Adaptadores do provedor e da persistencia. |
| [`internal/forecast/adminapp`](../../internal/forecast/adminapp), [`internal/forecast/workerapp`](../../internal/forecast/workerapp) | Composición, argumentos e saída das ordes. |
| [`internal/hiking`](../../internal/hiking) | Petición, entrada de predición e resultado da valoración do sendeirismo. |
| [`internal/hiking/windows`](../../internal/hiking/windows) | Núcleo puro da política `hiking-v1`: xanelas, categorías, ausencias e avisos. |
| [`internal/hiking/targeteval`](../../internal/hiking/targeteval) | Valoración de revisións do obxectivo de predición cunha soa lectura da execución promovida. |
| [`internal/hiking/pointeval`](../../internal/hiking/pointeval) | Valoración dunha coordenada cunha soa consulta puntual, sen conservar a entrada. |

As consultas SQL fonte están en [`db/queries`](../../db/queries), as migracións
en [`db/migrations`](../../db/migrations) e os tipos xerados baixo
`internal/generated` e `web/generated`. Modifícanse as fontes e execútase
`make generate`; non se editan os resultados da xeración.
