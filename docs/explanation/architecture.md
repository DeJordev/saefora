# Arquitectura actual

[English](../en/explanation/architecture.md)

Sae Fora é un único módulo Go e un cliente Nuxt prerenderizado. Os tres procesos (`api`, `worker` e `admin`) comparten tipos e adaptadores, pero teñen ciclos de vida distintos: `api` serve HTTP; os outros dous executan unha orde e saen. En produción, o cliente web son ficheiros estáticos.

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

`internal/forecast` define os tipos independentes do provedor e os portos dos casos de uso. Os subpaquetes `targets`, `ingestion`, `sync`, `reads`, `pointquery`, `operations` e `prune` implementan operacións concretas; `meteosix` e `postgres` illan os efectos externos; `adminapp` e `workerapp` compóñeno todo para cada orde. Así as regras pódense probar sen HTTP, SQL nin respostas reais de MeteoSIX.

O contrato HTTP nace en [`api/openapi.yaml`](../../api/openapi.yaml), que xera o servidor estrito e os tipos do cliente. Cada capacidade achega o seu manexador e a API compóñeos sobre un único pool de PostgreSQL.

`internal/routecatalog` leva o ciclo editorial, a preparación dos obxectivos e as lecturas públicas. Asocia puntos a través do rexistro de predición, sen escribir nas súas táboas. A revisión pública só cambia cando a nova está preparada, e a retirada de referencias ten recuperación durable (consulta o [ciclo editorial](route-lifecycle.md)).

`internal/routeexperience` le o catálogo público e usa o avaliador de sendeirismo para valorar unha ruta publicada; ningún dos dous depende del (consulta a [valoración dunha ruta](route-evaluation.md)).

Para máis detalle, vai ao [mapa de paquetes](../reference/packages.md) e á [referencia da API](../reference/http-api.md).
