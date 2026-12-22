# Caché de consultas puntuais e privacidade

[English](../en/explanation/point-cache-and-privacy.md)

`admin forecast point` valida a coordenada WGS 84, redondeaa á grella global de 500 m e pide a MeteoSIX o centro desa cela. A coordenada exacta nunca entra na caché: as filas da xeración gardan o centro da cela como punto solicitado e o punto efectivo devolto pola fonte. Toda petición a MeteoSIX (API, `worker` ou `admin`) usa `User-Agent: saefora` e non reenvía cabeceiras do visitante.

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

A clave da xeración combina a execución observada e a cela. Cando se observa unha execución máis nova, a anterior deixa de acertar e `prune` pode borrala (non hai caducidade por tempo). Se o provedor devolve unha execución antiga ou non confirma ningunha, ou se falla a información solar ordinaria, os datos poden servirse sen gardar xeración.

## Consultas públicas de lugares

A [consulta dun lugar](location-consultation.md) reutiliza esta caché desde a API pública. Isto é o que entra e o que se garda:

| Dato | Onde pode chegar | Que se conserva |
|---|---|---|
| Coordenada exacta introducida ou confirmada | API e resposta da consulta | Nada: a xeración garda só a cela e o seu centro |
| Texto dunha busca de nomes | API e busca de candidatos de CartoCiudad | Nada |
| Identificador dun resultado seleccionado | API e resolución de CartoCiudad ou do NGBE | Nada |
| Cabeceiras, enderezo ou credenciais do visitante | API | Nada; non se reenvían ás fontes |
| Centro da cela e puntos efectivos da fonte | MeteoSIX e caché | Xeración técnica da execución observada |
| Resposta orixinal de MeteoSIX | Caché | Comprimida coa súa xeración |
| Coordenada dunha ligazón compartida | Só o fragmento da URL (non se envía ao servidor nin no `Referer`) | Nada |
| Zona mirada no mapa | Servidores do IGN (teselas sen `Referer` nin cookies do sitio) | Nada en Sae Fora |

Busca e resolución de nomes, borradores sen confirmar, puntos fóra de Galicia, peticións mal formadas e fallos da fonte non escriben na base de datos. Unha consulta aceptada só crea a xeración técnica da súa cela (outra coordenada na mesma cela reutilízaa). Ningunha táboa nin log garda a coordenada introducida, o texto buscado nin datos do visitante. As respostas van con `no-store`, os erros non repiten a entrada e a páxina non garda estado no navegador nin envía telemetría.

Estas garantías verifícanse con probas de integración locais contra fontes e cartografía controladas, PostgreSQL/PostGIS e o proxy local; non equivalen a unha auditoría do despregamento nin dos seus rexistros externos. Se compartes unha ligazón, compartes as súas coordenadas de xeito intencionado. As fontes e o IGN tratan tecnicamente as peticións que reciben como calquera servidor, e Sae Fora non controla como as conservan.
