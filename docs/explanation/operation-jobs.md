# Estados dos traballos operativos

[English](../en/explanation/operation-jobs.md)

Cada chamada a `sync` ou `prune` abre unha fila de traballo cun inicio e un resultado terminal. Mentres non ten `finished_at` nin `outcome`, segue aberta (`admin forecast status` pode mostrar un `sync` recente aínda sen resultado).

```mermaid
stateDiagram-v2
    [*] --> SyncAberto: iniciar sync
    SyncAberto --> Complete: todos correctos
    SyncAberto --> Partial: fallo localizado ou ausencia
    SyncAberto --> Failed: fallo global
    SyncAberto --> Canceled: cancelación
    SyncAberto --> NoTargets: sen obxectivos activos
```

```mermaid
stateDiagram-v2
    [*] --> PruneAberto: iniciar prune
    PruneAberto --> Complete: eliminación confirmada
    PruneAberto --> Failed: fallo operativo
    PruneAberto --> Canceled: cancelación
```

As categorías de fallo son códigos pechados, nunca mensaxes libres do provedor. Un `sync` parcial pode ter igualmente unha execución promovida: o resultado do traballo e o estado da execución son cousas distintas. Os códigos exactos están nos [valores controlados do esquema](../reference/schema.md#valores-controlados).
