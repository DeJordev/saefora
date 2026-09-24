# Retención e limpeza

`worker forecast prune` elimina respostas orixinais monitorizadas con máis
de 90 días e xeracións puntuais que xa non corresponden á execución
observada. Os valores normalizados, días solares, rexistros das execucións e
resumos operativos permanecen. Non é unha limpeza do arquivo meteorolóxico.

```mermaid
flowchart TD
    start[Iniciar traballo prune] --> tx[Transacción]
    tx --> raw[Eliminar respostas monitorizadas vencidas]
    raw --> point[Eliminar xeracións puntuais obsoletas]
    point --> done{Commit correcto?}
    done -->|Si| complete[Resultado complete e contadores]
    done -->|Non| rollback[Rollback e resultado failed]
```

Ambas as eliminacións comparten transacción: se unha falla, non se confirma
ningunha. Cada invocación crea un resumo permanente con resultado e
contadores; un fallo ou cancelación informa cero eliminacións. A referencia
de [resultados permitidos](../reference/schema.md#valores-controlados) procede
das restricións da base de datos.
