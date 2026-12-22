# Engadir un caso de uso

[English](../en/how-to/add-use-case.md)

Coloca o caso de uso nun subpaquete directo da capacidade responsable. En predición, por exemplo: [`targets`](../../internal/forecast/targets), [`pointquery`](../../internal/forecast/pointquery) e [`prune`](../../internal/forecast/prune). Le un caso e a súa proba antes de definir nomes ou contratos; o [mapa de paquetes](../reference/packages.md) resume os límites actuais.

1. Define a operación no paquete do caso de uso e, se necesitas illar un efecto real, un porto estreito propiedade do consumidor. Deixa tipos na raíz da capacidade só cando os compartan varios casos.
2. Escribe primeiro probas do comportamento observable, incluíndo erros e límites. Implementa o mínimo e simplifica coas probas en verde.
3. Pon o acceso a SQL ou ao provedor nun adaptador da capacidade e compón a orde en `adminapp` ou `workerapp`. Se toca a base de datos, engade unha proba de integración local.
4. Actualiza a documentación pública se cambia o comportamento ou o fluxo.

Para predición, proba primeiro o paquete afectado e despois a suite completa:

```sh
go test ./internal/forecast/...
make test-integration
make check
```

Consulta o [límite arquitectónico](../explanation/architecture.md) para ver por que os tipos de transporte e as consultas SQL quedan fóra do caso de uso.
