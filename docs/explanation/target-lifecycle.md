# Ciclo de vida dunha referencia de obxectivo

`register` asocia unha procedencia a unha coordenada. Repetir a mesma
procedencia e coordenada mantén a asociación actual; outra coordenada pecha a
anterior e abre unha revisión. `deactivate` pecha a asociación sen borrar a
súa historia; `reactivate` reabre na última coordenada rexistrada. Para
reactivar noutra coordenada emprégase `register`.

```mermaid
stateDiagram-v2
    [*] --> Activa: register
    Activa --> Activa: register na mesma coordenada
    Activa --> Activa: register noutra coordenada; nova revisión
    Activa --> Inactiva: deactivate
    Inactiva --> Inactiva: deactivate
    Inactiva --> Activa: reactivate na última revisión
    Inactiva --> Activa: register; revisión solicitada
```

O estado pertence á **referencia de orixe**; unha revisión de coordenada pode
seguir en uso por outra referencia. Os datos dunha revisión anterior non se
reasignan á nova. Véxanse as [ordes CLI](../contributing.md#operacións-de-predición) e o
[esquema](../reference/schema.md).
