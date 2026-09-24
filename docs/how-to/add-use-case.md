# Engadir un caso de uso

Sitúa o caso de uso no paquete directo da capacidade que posúe o
comportamento. Na predición, os exemplos actuais son
[`targets`](../../internal/forecast/targets),
[`pointquery`](../../internal/forecast/pointquery) e
[`prune`](../../internal/forecast/prune). Le un caso e a súa proba antes de
escoller nomes e contratos; o [mapa de paquetes](../reference/packages.md)
mostra os límites actuais.

1. Define no paquete do caso de uso a operación e, se illa un efecto real, un
   porto estreito que o propio consumidor precise. Conserva os tipos
   compartidos no raíz da capacidade só cando os usan varios casos.
2. Proba primeiro o comportamento observable, incluíndo erro e límite.
   Implementa o mínimo necesario e simplifica coas probas verdes.
3. Sitúa o acceso SQL ou ao provedor nun adaptador da capacidade e compón a
   orde en `adminapp` ou `workerapp` segundo quen a execute. Se hai
   persistencia, engade unha proba de integración coa base local.
4. Actualiza os documentos públicos que cambien de comportamento ou de fluxo.

Para a capacidade de predición, verifica primeiro o paquete afectado e logo a
suite completa:

```sh
go test ./internal/forecast/...
make test-integration
make check
```

O [límite arquitectónico](../explanation/architecture.md) explica por que
os tipos de transporte e as consultas SQL non entran no caso de uso.
