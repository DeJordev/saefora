# Arquitectura actual

Sae Fora ten un único módulo Go e un cliente Nuxt prerenderizado. Os procesos
`api`, `worker` e `admin` comparten tipos e adaptadores, pero teñen ciclos de
vida distintos: a API atende HTTP, mentres que os outros dous executan unha
orde e rematan. O cliente servido en produción son ficheiros estáticos.

```mermaid
flowchart LR
    browser[Cliente web estático] --> api[API HTTP]
    api --> health[Saúde e dispoñibilidade]
    api --> routes[Lectura pública de rutas]
    worker[Worker] --> forecast[Casos de uso de predición]
    admin[Admin] --> forecast
    admin --> editorial[Control editorial de rutas]
    editorial --> postgres
    editorial --> registry[Rexistro de obxectivos]
    registry --> postgres
    forecast --> postgres[(PostgreSQL e PostGIS)]
    forecast --> meteosix[MeteoSIX]
    health --> postgres
    routes --> postgres
```

`internal/forecast` define os tipos independentes do provedor e os portos que
precisan os casos de uso. Os subpaquetes `targets`, `ingestion`, `sync`,
`reads`, `pointquery`, `operations` e `prune` posúen operacións concretas;
`meteosix` e `postgres` resolven os efectos externos. `adminapp` e
`workerapp` compoñen eses elementos para cada orde. Isto permite probar as
regras sen acoplalas a HTTP, SQL ou á resposta do provedor.

O contrato HTTP nace en [`api/openapi.yaml`](../../api/openapi.yaml). A
xeración produce o servidor estrito e os tipos do cliente; a API publica a
saúde, o detalle e a listaxe paginada das rutas publicadas. Cada capacidade
achega o seu manexador e a API compóñeos sobre un único pool de PostgreSQL. Os comandos de predición
non implican unha API de predición.

`internal/routecatalog` posúe o ciclo editorial, a preparación dos obxectivos
e as lecturas públicas. Consume o rexistro de predición para asociar os puntos
sen escribir directamente as súas táboas. A revisión pública só cambia cando
a nova está preparada; a retirada de referencias ten recuperación durable.
Véxase o [ciclo editorial](route-lifecycle.md).

`internal/routeexperience` consume as lecturas públicas do catálogo e o
avaliador do sendeirismo para valorar unha ruta publicada; ningún dos dous
provedores depende del. Véxase a [valoración dunha ruta](route-evaluation.md).

Véxanse o [mapa de paquetes](../reference/packages.md) e a
[referencia da API](../reference/http-api.md).
