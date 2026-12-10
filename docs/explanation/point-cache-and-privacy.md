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
| Coordenada dunha ligazón compartida | Só o fragmento da URL, que o navegador non envía no pedido da páxina nin no `Referer` | Nada |
| Zona mirada no mapa, que carga ao abrir a páxina | Servidores de cartografía do IGN, polas teselas, sen `Referer` nin cookies do sitio | Nada en Sae Fora |

A busca e a resolución de nomes, os borradores sen confirmar, os puntos fóra
de Galicia, as peticións mal formadas e os fallos da fonte non escriben na
base de datos. Unha consulta aceptada só pode crear a xeración técnica da súa
cela; outra coordenada exacta da mesma cela reutilízaa. Ningunha táboa
garda a coordenada introducida, o texto buscado nin datos de quen consulta,
e os rexistros da aplicación non os inclúen. As respostas da API non se
gardan en caché (`no-store`) e as respostas de erro non repiten a entrada nin
o detalle da fonte. A páxina non garda nada no navegador nin envía telemetría.

Estas afirmacións compróbanse con probas de integración locais, con fontes e
servidores de cartografía controlados, a base de datos PostgreSQL/PostGIS e o
proxy local de proba; non son unha auditoría dun despregamento nin da súa
configuración de rexistros. Compartir unha ligazón comparte as súas
coordenadas a propósito. As fontes e o IGN tratan tecnicamente os pedidos que
reciben, como calquera servidor, e Sae Fora non garante como os conservan.
