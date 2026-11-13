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

## Consultas públicas de lugares

A [consulta dun lugar](location-consultation.md) usa a mesma caché a través
da API pública. Hai que distinguir o que envía o navegador do que se
conserva:

| Dato | Onde pode chegar | Que se conserva |
|---|---|---|
| Coordenada exacta introducida ou confirmada | API e resposta da consulta | Nada: a xeración garda só a cela e o seu centro |
| Texto dunha busca de nomes | API e busca de candidatos de CartoCiudad | Nada |
| Identificador dun resultado seleccionado | API e resolución de CartoCiudad ou do NGBE | Nada |
| Cabeceiras, enderezo ou credenciais de quen consulta | API | Nada; non se reenvían ás fontes |
| Centro da cela e puntos efectivos da fonte | MeteoSIX e caché | Xeración técnica da execución observada |
| Resposta orixinal de MeteoSIX | Caché | Comprimida coa súa xeración |

A busca e a resolución de nomes, os borradores sen confirmar, os puntos fóra
de Galicia, as peticións mal formadas e os fallos da fonte non escriben na
base de datos. Unha consulta aceptada só pode crear a xeración técnica da súa
cela; outra coordenada exacta da mesma cela reutilízaa. Ningunha táboa
garda a coordenada introducida, o texto buscado nin datos de quen consulta,
e os rexistros da aplicación non os inclúen.
