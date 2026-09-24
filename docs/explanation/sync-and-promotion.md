# Pasada de sincronización e promoción

`worker forecast sync` toma as referencias activas, deduplica as que apuntan
á mesma revisión e intenta inxerir cada revisión. A primeira resposta que
confirma modelo, malla e instante abre a pasada para todo ese conxunto; as
tentativas previas quedan rexistradas nela. Un fallo localizado dun obxectivo
non impide intentar os demais. Un fallo global ou cancelación interrompe a
pasada sen promover unha execución incompleta.

```mermaid
sequenceDiagram
    participant W as Worker
    participant T as Rexistro de obxectivos
    participant M as MeteoSIX
    participant D as PostgreSQL
    W->>D: Iniciar traballo de sync
    W->>T: Listar revisións activas
    loop Cada revisión distinta
        W->>M: Obter predición e información solar
        M-->>W: Valores ou fallo localizado
        W->>D: Arquivar datos e tentativa
    end
    W->>D: Promover se todas as tentativas remataron
    W->>D: Gardar resultado e contadores
```

Observar unha execución e promovela son feitos distintos. A observación
actualiza a referencia global á execución máis nova e pode rexistrar un oco
de cadencia. A promoción só avanza cando todas as revisións da pasada teñen
resultado terminal e a súa execución é máis recente ca a promovida. Unha
repetición dunha execución antiga pode completar sen mover ese punteiro.

```mermaid
stateDiagram-v2
    [*] --> Rexistrada
    Rexistrada --> Observada: identidade confirmada
    Observada --> Promovida: pasada completa e máis recente
    Observada --> Observada: pasada parcial ou repetición
    Promovida --> Promovida: nova consulta da mesma execución
```

O resultado operativo `partial` significa que houbo algunha tentativa
fallida ou ausencia, mesmo se a pasada se promoveu. `failed` indica un fallo
global. A [referencia do esquema](../reference/schema.md) separa os
rexistros de execucións, pasadas, tentativas e traballos.
