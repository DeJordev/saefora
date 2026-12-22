# Ciclo de vida dunha referencia de obxectivo

[English](../en/explanation/target-lifecycle.md)

`register` asocia unha orixe a unha coordenada. Repetir a mesma parella deixa a asociación como está; cambiar a coordenada pecha a anterior e abre unha revisión nova. `deactivate` pecha a asociación sen borrar o historial, e `reactivate` reábrea na última coordenada rexistrada (para reactivar noutra coordenada usa `register`).

```mermaid
stateDiagram-v2
    [*] --> Activa: register
    Activa --> Activa: register na mesma coordenada
    Activa --> Activa: register noutra coordenada, nova revisión
    Activa --> Inactiva: deactivate
    Inactiva --> Inactiva: deactivate
    Inactiva --> Activa: reactivate na última revisión
    Inactiva --> Activa: register na revisión solicitada
```

O estado pertence á **referencia de orixe**; outra referencia pode seguir usando a mesma revisión de coordenada. Os datos xa arquivados nunca se reasignan á revisión nova. Consulta as [ordes CLI](../reference/cli.md) e o [esquema](../reference/schema.md).
