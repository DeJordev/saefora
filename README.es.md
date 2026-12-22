# Sae Fora

[Galego](README.md) · [English](README.en.md)

Sae Fora ayuda a elegir buenas horas para salir al aire libre en Galicia. Explica por qué cada tramo sale favorable, mixto o desfavorable con predicciones que puedes revisar y permite compararlas con las observaciones guardadas de las estaciones.

## Estado

Sae Fora funciona en [saefora.com](https://saefora.com) y también en local para desarrollo. Hoy puedes:

- Descargar, normalizar y archivar la predicción WRF de 1 km de MeteoSIX desde la línea de comandos. Consulta las [operaciones de predicción](docs/contributing.md#operaciones-de-predicción).
- Importar, revisar y publicar rutas de senderismo, y navegar por el catálogo público.
- Valorar ventanas candidatas de senderismo con la política `hiking-v1`. En las rutas publicadas, la duración prevista se redondea a la hora superior y se valoran rutas de hasta 12 horas tras el redondeo. Para un punto elegido por nombre, coordenadas o mapa, puedes elegir ventanas de 2, 4 o 6 horas.
- Archivar observaciones diarias de las estaciones de MeteoGalicia con una [carga desde la línea de comandos](docs/reference/cli.md#arquivo-de-observacións) y consultar, por estación y fecha, el resumen, las horas y la comparación con otros años.
- Usar estas consultas desde la API REST pública y la web estática, disponible en gallego, castellano, inglés, francés y alemán (`gl`, `es`, `en`, `fr`, `de`).

Las valoraciones sirven para decidir; no garantizan el tiempo ni hacen segura una ruta. Para empezar, sigue las guías (en gallego) para [consultar las ventanas de una ruta](docs/how-to/consult-route-windows.md), [de un punto](docs/how-to/consult-location-windows.md) o [las observaciones históricas](docs/how-to/consult-observations.md).

La sincronización periódica de la predicción y las observaciones, la conciliación de rutas, las copias de seguridad y el despliegue endurecido en VPS están en `deploy/` y se explican en la guía (en gallego) para [operar los servidores](docs/how-to/operate-servers.md). No hay cuentas, seguimiento, envío de contenido por parte de las personas usuarias ni escalada.

## Principios

- Explicar las condiciones en lugar de reducirlas a una puntuación opaca.
- Diferenciar predicciones, observaciones e inferencias.
- Mostrar las fuentes, la calidad de los datos y los huecos que faltan.
- No garantizar el tiempo futuro ni la seguridad de una actividad.
- Recoger y guardar solo los datos necesarios.

## Requisitos e inicio local

Necesitas Go 1.26.0, Node.js 24.19.0 con npm, Make, Git y un runtime de contenedores compatible con Compose.

Este recorrido está verificado desde una copia limpia:

```sh
make bootstrap
make dev-db
make migrate
make test-integration
make generate
make generate
make check
```

`make bootstrap` instala las herramientas, dependencias y el Chromium de prueba fijados, sin iniciar servicios. Consulta [cómo contribuir](docs/contributing.md) para lanzar la suite de integración desde un volumen vacío y ver los comandos disponibles.

## Documentación

La [documentación técnica](docs/README.md) (en gallego) reúne tutoriales, guías prácticas, referencia y explicaciones. También hay una versión en inglés en [`docs/en/README.md`](docs/en/README.md).

## Base técnica

- Backend en Go sobre la biblioteca estándar `net/http`.
- API REST definida primero con OpenAPI.
- Cliente web en Nuxt, Vue y TypeScript, generado como sitio estático.
- PostgreSQL con PostGIS.

Producción sirve la salida estática prerenderizada de Nuxt y no necesita un proceso de Node.js.

## Licencia

El código se publica bajo la [GNU Affero General Public License v3.0](LICENSE). Los datos incorporados o consultados tienen licencias y condiciones de atribución propias, documentadas por fuente.
