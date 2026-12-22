# Pasada de sincronización e promoción

[English](../en/explanation/sync-and-promotion.md)

`worker forecast sync` le as referencias activas, agrupa as que comparten revisión e intenta inxerir cada revisión distinta. A primeira resposta que confirma modelo, malla e instante abre a pasada para todo o lote (as tentativas previas tamén quedan rexistradas nela). Un fallo nun obxectivo non frea os demais; un fallo global ou unha cancelación para a pasada sen promover unha execución incompleta.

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

Observar unha execución e promovela non son o mesmo. Observar actualiza o punteiro global á execución máis nova e pode rexistrar un oco de cadencia. Promover só avanza ese punteiro cando todas as revisións da pasada rematan e a execución é máis recente ca a promovida; repetir unha execución antiga non o move.

```mermaid
stateDiagram-v2
    [*] --> Rexistrada
    Rexistrada --> Observada: identidade confirmada
    Observada --> Promovida: pasada completa e máis recente
    Observada --> Observada: pasada parcial ou repetición
    Promovida --> Promovida: nova consulta da mesma execución
```

`partial` significa que houbo algunha tentativa fallida ou ausencia, aínda que a pasada se promovese; `failed` indica un fallo global. O [esquema](../reference/schema.md) separa execucións, pasadas, tentativas e traballos.
