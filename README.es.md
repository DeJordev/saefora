# Sae Fora

[Versión en gallego](README.md)

Sae Fora ayuda a elegir momentos adecuados para realizar actividades al aire libre en Galicia mediante predicciones meteorológicas explicables y comparaciones con observaciones históricas.

## Estado

El proyecto se encuentra al inicio del desarrollo. Todavía no ofrece predicciones ni recomendaciones utilizables. La primera actividad será el senderismo; la escalada deportiva exterior está prevista como ampliación posterior al producto mínimo viable.

## Principios

- Explicar las condiciones antes que reducirlas a una puntuación opaca.
- Diferenciar predicciones, observaciones e inferencias.
- Mostrar las fuentes, la calidad de los datos y la información incompleta.
- No garantizar el tiempo futuro ni la seguridad de una actividad.
- Recoger y conservar únicamente los datos necesarios.

## Tecnología prevista

- Backend en Go sobre la biblioteca estándar `net/http`.
- API REST definida primero con OpenAPI.
- Cliente web en Nuxt, Vue y TypeScript, generado como sitio estático/PWA.
- PostgreSQL con PostGIS.

Los comandos de instalación y desarrollo se añadirán junto con la base ejecutable del proyecto. Consulta [cómo contribuir](docs/contributing.md) para conocer los límites actuales.

## Licencia

El código se publica bajo la [GNU Affero General Public License v3.0](LICENSE). Los datos incorporados al producto pueden tener licencias y requisitos de atribución propios, que se documentarán por fuente.
