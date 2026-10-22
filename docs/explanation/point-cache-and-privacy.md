# Caché de consultas puntuais e privacidade

`admin forecast point` valida a coordenada WGS 84, transfórmaa á grella global
de 500 m e consulta MeteoSIX polo centro da cela. A coordenada introducida
non se garda na caché nin se inclúe no resultado persistido. Os fillos dunha
xeración gardan o centro da cela como punto solicitado, e os valores
conservan o punto efectivo da fonte. Toda petición a MeteoSIX, desde a API,
o `worker` ou os comandos de administración, identifícase con
`User-Agent: saefora` e non reenvía ningunha cabeceira de quen consulta.

```mermaid
sequenceDiagram
    participant A as Admin
    participant C as Caché
    participant M as MeteoSIX
    A->>A: Validar e normalizar á cela
    A->>C: Ler execución observada e xeración da cela
    alt Acerto vixente
        C-->>A: Xeración inmutable
    else Falta ou execución nova
        A->>M: Consultar centro da cela
        M-->>A: Predición normalizada
        A->>C: Observar execución
        A->>M: Consultar días solares, se proceden
        A->>C: Gardar xeración completa se segue vixente
    end
```

A chave da xeración inclúe a execución observada e a cela. Cando se observa
unha execución máis recente, a xeración anterior deixa de ser un acerto;
`prune` pode eliminala. Non hai unha caducidade por idade para invalidar a
caché. Se o provedor devolve unha execución antiga ou non confirma ningunha,
o resultado pode servirse sen gardar unha xeración. Un fallo solar ordinario
tamén pode deixar os datos numéricos sen caché.
