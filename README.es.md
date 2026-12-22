# Sae Fora

[Versión en gallego](README.md)

Sae Fora ayuda a elegir momentos adecuados para actividades al aire libre en
Galicia mediante predicciones meteorológicas explicables y comparaciones con
observaciones históricas.

## Estado

Sae Fora está desplegado en [saefora.com](https://saefora.com) y también puede
ejecutarse en local para desarrollo. Ya permite:

- Descargar, normalizar y archivar la predicción WRF de 1 km de MeteoSIX
  desde la línea de comandos. Consulta las
  [operaciones de predicción](docs/contributing.md#operaciones-de-predicción).
- Importar, revisar y publicar rutas de senderismo, y consultar el catálogo
  de rutas publicadas.
- Valorar las condiciones de las ventanas candidatas de senderismo con la
  política `hiking-v1`. En las rutas publicadas, la duración prevista se
  redondea a la hora superior y se valoran las rutas de hasta 12 horas tras el
  redondeo. Para un punto elegido por nombre, coordenadas o mapa, se pueden
  elegir ventanas de 2, 4 o 6 horas.
- Archivar las observaciones diarias de las estaciones de MeteoGalicia con una
  [carga desde la línea de comandos](docs/reference/cli.md#arquivo-de-observacións)
  y consultar, por estación y fecha, el resumen, las horas y la comparación con
  otros años.
- Ofrecer estas consultas mediante la API REST pública y el cliente web
  estático, disponible en gallego, castellano, inglés, francés y alemán (`gl`,
  `es`, `en`, `fr`, `de`).

Las valoraciones son información para decidir, no una garantía del tiempo ni
de la seguridad de una actividad. Para empezar, sigue las guías (en gallego)
para [consultar las ventanas de una ruta](docs/how-to/consult-route-windows.md),
[de un punto](docs/how-to/consult-location-windows.md) o
[las observaciones históricas](docs/how-to/consult-observations.md).

La sincronización periódica de la predicción y las observaciones, la
conciliación de rutas, las copias de seguridad y el despliegue endurecido en
VPS están en `deploy/` y documentados en la guía (en gallego) para
[operar los servidores](docs/how-to/operate-servers.md). No incluye cuentas,
seguimiento, envío de contenido por parte de las personas usuarias ni escalada.

## Principios

- Explicar las condiciones antes que reducirlas a una puntuación opaca.
- Diferenciar predicciones, observaciones e inferencias.
- Mostrar las fuentes, la calidad de los datos y la información incompleta.
- No garantizar el tiempo futuro ni la seguridad de una actividad.
- Recoger y conservar únicamente los datos necesarios.

## Requisitos e inicio local

Para desarrollar localmente necesitas Go 1.26.0, Node.js 24.19.0 con npm,
Make, Git y un runtime de contenedores compatible con Compose.

El recorrido verificado desde una copia limpia es:

```sh
make bootstrap
make dev-db
make migrate
make test-integration
make generate
make generate
make check
```

`make bootstrap` instala las herramientas, dependencias y el Chromium de
prueba fijados, sin iniciar servicios. Consulta [cómo contribuir](docs/contributing.md)
para el procedimiento de integración desde un volumen vacío y la descripción
de toda la superficie de comandos.

## Documentación

La [documentación técnica](docs/README.md) reúne tutoriales, guías prácticas,
referencia y explicaciones sobre el funcionamiento actual del sistema. Por
ahora solo está disponible en gallego.

## Base técnica

- Backend en Go sobre la biblioteca estándar `net/http`.
- API REST definida primero con OpenAPI.
- Cliente web en Nuxt, Vue y TypeScript, generado como sitio estático.
- PostgreSQL con PostGIS.

La producción sirve la salida estática prerenderizada de Nuxt y no necesita un
proceso de Node.js.

## Licencia

El código se publica bajo la [GNU Affero General Public License v3.0](LICENSE). Los datos incorporados al producto pueden tener licencias y requisitos de atribución propios, que se documentarán por fuente.
