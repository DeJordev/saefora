# Documentación de Sae Fora

Esta documentación explica o que fai hoxe Sae Fora e como traballar no seu
código. Describe só o que xa está implementado e está escrita en galego,
aínda que a interface web tamén se ofrece en castelán.

## Tipos de documento

A documentación segue o modelo [Diátaxis](https://diataxis.fr/): cada
documento responde a unha única necesidade.

| Tipo | Para que serve | Onde está |
|---|---|---|
| Titoriais | Aprender facendo un percorrido completo e guiado. | [`tutorials/`](tutorials/README.md) |
| Guías prácticas | Resolver unha tarefa concreta cando xa sabes o que queres facer. | [`how-to/`](how-to/README.md) |
| Referencia | Consultar datos exactos: comandos, configuración, esquema e contratos. | [`reference/`](reference/README.md) |
| Explicacións | Entender como funciona o sistema e por que se deseñou así. | [`explanation/`](explanation/README.md) |

## Áreas

Cada área agrupa os documentos de todos os tipos que tratan a mesma parte do
sistema.

- [Plataforma](areas/platform.md): repositorio, comandos, API de saúde, base de
  datos, cliente web e gates de calidade.
- [Predición](areas/forecast.md): descarga, normalización e arquivo da
  predición WRF de 1 km de MeteoSIX, e consultas puntuais.
- [Valoración do sendeirismo](areas/hiking.md): xanelas candidatas e criterios
  `hiking-v1`.
- [Catálogo de rutas](areas/routes.md): importación GPX, revisión editorial,
  publicación e lectura pública.

## Percorridos de lectura

**Queres contribuír.** Empeza por [como contribuír](contributing.md), prepara o
contorno local seguindo o [README](../README.md) e consulta o
[esquema da base de datos](reference/schema.md) antes de cambiar a
persistencia.

**Queres consultar unha ruta.** Segue a guía para
[consultar as xanelas dunha ruta](how-to/consult-route-windows.md), desde o
catálogo ata as condicións de cada xanela candidata.

**Queres consultar un punto.** Segue a guía para
[consultar as xanelas dun punto](how-to/consult-location-windows.md), por nome,
coordenadas ou mapa, e le [como funciona a consulta](explanation/location-consultation.md)
e os seus límites. A [referencia da API](reference/http-api.md#valoración-dunha-localización)
describe as operacións que usa.

**Queres operar a predición.** Os comandos de predición están descritos nas
[referencia da CLI](reference/cli.md).

**Queres operar o catálogo.** Comeza polo [titorial de publicación](tutorials/first-route-publication.md)
ou consulta a [guía editorial](how-to/manage-routes.md) para traballar cunha
ruta existente.

**Queres entender o sistema.** Le a [área de predición](areas/forecast.md) e o
[esquema da base de datos](reference/schema.md), que mostra como se relacionan
obxectivos, execucións, arquivo e caché.

## Manter a documentación

Un cambio que altera comandos, configuración, esquema, comportamento
observable ou o fluxo de desenvolvemento actualiza os documentos afectados na
mesma contribución. `make check-docs`, incluído en `make check`, rexeita
ligazóns relativas ou áncoras rotas e unha táboa das migracións que falte nos
diagramas do esquema.
