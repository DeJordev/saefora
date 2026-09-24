# Sae Fora

[Versión en gallego](README.md)

Sae Fora está preparando una base técnica para elegir momentos adecuados para
actividades al aire libre en Galicia mediante predicciones meteorológicas
explicables y comparaciones con observaciones históricas.

## Estado

Esta base todavía no ofrece predicciones ni recomendaciones utilizables para
las personas usuarias. Ya descarga, normaliza y archiva la predicción WRF de
1 km de MeteoSIX, pero solo desde la línea de comandos y para
desarrollo: no hay API pública ni interfaz web de predicción, catálogo real de
objetivos de pronóstico, programador ni despliegue. Consulta las
[operaciones de predicción](docs/contributing.md#operaciones-de-predicción).

Tampoco incluye rutas o estaciones, valoración de condiciones, cuentas,
seguimiento ni envío de contenido por parte de las personas usuarias.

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
