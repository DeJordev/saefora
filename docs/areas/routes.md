# Área: catálogo de rutas

O catálogo conserva rutas de sendeirismo curadas en Galicia. A importación é
privada; só unha revisión validada, aprobada e publicada expresamente pode
aparecer na API. O catálogo non valora o tempo nin certifica acceso ou seguridade.

## Documentos

| Tipo | Documento |
|---|---|
| Titorial | [Primeira ruta publicada nun contorno local](../tutorials/first-route-publication.md) |
| Guía | [Xestionar o ciclo editorial dunha ruta](../how-to/manage-routes.md) |
| Explicación | [Revisións, publicación e recuperación](../explanation/route-lifecycle.md) |
| Referencia | [CLI](../reference/cli.md#revisión-editorial-de-rutas), [API HTTP](../reference/http-api.md), [esquema](../reference/schema.md#catálogo-de-rutas) |
| Referencia | [Glosario](../reference/glossary.md), [mapa de paquetes](../reference/packages.md) |

## Código

- [`internal/routecatalog`](../../internal/routecatalog): tipos do catálogo;
  `gpx` e `geography` validan a entrada e a liña completa.
- `drafts`, `readiness`, `duplicates` e `review`: borradores e control editorial.
- `staging`, `publication` e `reconcile`: preparación dos obxectivos,
  publicación e recuperación das retiradas.
- `publicroute` e `publicapi`: lectura pública e HTTP; `postgres` resolve a
  persistencia e `adminapp` compón as ordes.

O rexistro de obxectivos de predición conserva as coordenadas e as referencias;
o catálogo conserva o significado dos puntos e a súa elixibilidade en Galicia.
A experiencia web e a valoración meteorolóxica non forman parte destas lecturas.

Volver á [documentación](../README.md).
