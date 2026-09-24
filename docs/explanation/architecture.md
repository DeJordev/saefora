# Arquitectura actual

Sae Fora ten un único módulo Go e un cliente Nuxt prerenderizado. Os procesos
`api`, `worker` e `admin` comparten tipos e adaptadores, pero teñen ciclos de
vida distintos: a API atende HTTP, mentres que os outros dous executan unha
orde e rematan. O cliente servido en produción son ficheiros estáticos.

```mermaid
flowchart LR
    browser[Cliente web estático] --> api[API HTTP]
    api --> health[Saúde e dispoñibilidade]
    worker[Worker] --> forecast[Casos de uso de predición]
    admin[Admin] --> forecast
    forecast --> postgres[(PostgreSQL e PostGIS)]
    forecast --> meteosix[MeteoSIX]
    health --> postgres
```

`internal/forecast` define os tipos independentes do provedor e os portos que
precisan os casos de uso. Os subpaquetes `targets`, `ingestion`, `sync`,
`reads`, `pointquery`, `operations` e `prune` posúen operacións concretas;
`meteosix` e `postgres` resolven os efectos externos. `adminapp` e
`workerapp` compoñen eses elementos para cada orde. Isto permite probar as
regras sen acoplalas a HTTP, SQL ou á resposta do provedor.

O contrato HTTP nace en [`api/openapi.yaml`](../../api/openapi.yaml). A
xeración produce o servidor estrito e os tipos do cliente; a API actual só
publica saúde. Os comandos de predición non implican unha API de predición.

Véxanse o [mapa de paquetes](../reference/packages.md) e a
[referencia da API](../reference/http-api.md).
