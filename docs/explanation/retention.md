# Retención e limpeza

[English](../en/explanation/retention.md)

`worker forecast prune` borra as respostas orixinais monitorizadas con máis de 90 días e as xeracións puntuais que xa non coinciden coa execución observada. Os valores normalizados, os días solares, o rexistro de execucións e os resumos operativos quedan intactos: `prune` non limpa o arquivo meteorolóxico.

```mermaid
flowchart TD
    start[Iniciar traballo prune] --> tx[Transacción]
    tx --> raw[Eliminar respostas monitorizadas vencidas]
    raw --> point[Eliminar xeracións puntuais obsoletas]
    point --> done{Commit correcto?}
    done -->|Si| complete[Resultado complete e contadores]
    done -->|Non| rollback[Rollback e resultado failed]
```

As dúas eliminacións van na mesma transacción: se falla unha, desfanse as dúas. Cada execución deixa un resumo permanente co resultado e os contadores (un fallo ou cancelación marca cero eliminacións). Os valores permitidos figuran nos [valores controlados do esquema](../reference/schema.md#valores-controlados).
