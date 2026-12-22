# Documentación de Sae Fora

[English](en/README.md)

Esta documentación describe como funciona Sae Fora hoxe e como traballar no repositorio. O galego é o idioma canónico e existe un espello en inglés en [`en/`](en/README.md). A web pública ofrécese en cinco idiomas (`gl`, `es`, `en`, `fr`, `de`).

## Tipos de documento

Seguimos o modelo [Diátaxis](https://diataxis.fr/), de modo que cada documento resuelve un solo tipo de duda:

| Tipo | Para que serve | Onde está |
|---|---|---|
| Titoriais | Aprender seguindo un percorrido completo. | [`tutorials/`](tutorials/README.md) |
| Guías prácticas | Resolver unha tarefa concreta cando xa sabes que queres facer. | [`how-to/`](how-to/README.md) |
| Referencia | Consultar datos exactos: comandos, configuración, esquema e contratos. | [`reference/`](reference/README.md) |
| Explicacións | Entender como está montado o sistema e por que funciona así. | [`explanation/`](explanation/README.md) |

## Áreas

Cada índice de área reúne os documentos que tratan a mesma parte do sistema:

- [Plataforma](areas/platform.md): repositorio, comandos, API de saúde, base de datos, cliente web e gates de calidade.
- [Predición](areas/forecast.md): descarga, normalización e arquivo da predición WRF de 1 km de MeteoSIX, e consultas puntuais.
- [Valoración do sendeirismo](areas/hiking.md): xanelas candidatas e criterios `hiking-v1`.
- [Catálogo de rutas](areas/routes.md): importación GPX, revisión editorial, publicación e lectura pública.

## Por onde empezar

- **Contribuír:** le [como contribuír](contributing.md), prepara o contorno co [README](../README.md) e revisa o [esquema da base de datos](reference/schema.md) antes de tocar a persistencia.
- **Consultar unha ruta:** segue a guía para [consultar as xanelas dunha ruta](how-to/consult-route-windows.md), desde o catálogo ata as condicións de cada xanela.
- **Consultar un punto:** segue a guía para [consultar as xanelas dun punto](how-to/consult-location-windows.md), por nome, coordenadas ou mapa, e revisa [como funciona a consulta](explanation/location-consultation.md) e os seus límites. A [referencia da API](reference/http-api.md#valoración-dunha-localización) lista os endpoints que usa.
- **Operar a predición:** tes os comandos na [referencia da CLI](reference/cli.md).
- **Operar o catálogo:** empeza polo [titorial de publicación](tutorials/first-route-publication.md) ou vai á [guía editorial](how-to/manage-routes.md).
- **Entender o sistema:** le a [área de predición](areas/forecast.md) e o [esquema da base de datos](reference/schema.md) para ver como se relacionan obxectivos, execucións, arquivo e caché.

## Manter a documentación

Se un cambio modifica comandos, configuración, esquema, comportamento observable ou o fluxo de desenvolvemento, actualiza os documentos afectados no mesmo cambio. `make check-docs` (incluído en `make check`) rexeita ligazóns relativas ou áncoras rotas e calquera táboa das migracións que falte nos diagramas do esquema.
