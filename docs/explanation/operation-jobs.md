# Estados dos traballos operativos

Cada invocación de `sync` ou `prune` deixa un traballo con inicio e resultado
terminal. Un traballo iniciado que aínda non ten `finished_at` nin `outcome`
continúa aberto; `admin forecast status` pode mostrar un `sync` máis novo
sen resultado rexistrado.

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

As categorías de fallo son códigos pechados, non mensaxes libres do provedor.
Un `sync` parcial pode ter execución promovida; o resultado do traballo e o
estado da execución responden preguntas distintas. A
[referencia do esquema](../reference/schema.md#valores-controlados) lista os
códigos admitidos.
