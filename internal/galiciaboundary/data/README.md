# Galicia boundary data

`galicia-2026-07-28.wkb` is a lossless coordinate extract from the CNIG/IGN
product **Límites municipales, provinciales y autonómicos**, edition
**Límites y Unidades Administrativas Actuales**, Shapefile dated 28/07/2026.
The source archive was `LINEAS_LIMITE.ZIP` (156.96 MB), SHA-256
`d752b1b943e6c60f46a23119d6c3d4ad0b198461c502f0a5433197d7a5e34c83`.

## Extraction

The input layer is
`SHP_ETRS89/recintos_autonomicas_inspire_peninbal_etrs89/recintos_autonomicas_inspire_peninbal_etrs89`.
The DBF uses UTF-8 and identifies the single selected feature by
`COUNTRY=ES`, `NATLEV=https://inspire.ec.europa.eu/codelist/AdministrativeHierarchyLevel/2ndOrder`,
`NATCODE=34120000000`, and `NAMEUNIT=Galicia` (zero-based record 10). The
source `.prj` declares ETRS89 / EPSG:4258.

Run from `saefora/`:

```sh
python3 tools/galiciaboundary/extract_galicia_boundary.py \
  .cache/rc02/LINEAS_LIMITE.zip \
  internal/galiciaboundary/data/galicia-2026-07-28.wkb \
  internal/galiciaboundary/data/concellos-2026-07-28.json.gz
```

The extractor verifies the pinned archive checksum, DBF/SHP record structure,
feature identity, Polygon record type, closed rings, and ring winding. It
preserves every source coordinate without simplification or reprojection. The
selected record contains 1,779 clockwise polygon parts and 144,445 positions;
no interior rings were present. It writes little-endian 2D MultiPolygon WKB,
whose SHA-256 is
`a9345ff06b3ebcbfc9cad1dbcb712042fac58d55766f21fe1499fa6f8ad86af3`.

Geographic operations assign the extracted coordinates EPSG:4258 and transform
them to ETRS89 / UTM zone 29N (EPSG:25829) before applying metre distances.
The polygon parts are dissolved for topology checks without changing their
outer boundary; the preserved WKB remains the unmodified source-coordinate
extract.

## Concellos

`concellos-2026-07-28.json.gz` comes from the same archive, layers
`recintos_municipales_inspire_peninbal_etrs89` and, for province names,
`recintos_provinciales_inspire_peninbal_etrs89`. It selects the 313 features
whose `NATCODE` starts with `3412` and stores, ordered by the five-digit INE
code, the official name, province and a little-endian 2D MultiPolygon WKB with
every source coordinate (266,554 positions, no interior rings). The file is
gzip-compressed JSON with SHA-256
`67b2727d5c39775e88d2ee3fa69bd267001d47958aef7f5068044a4aba6458d1`.

## Attribution

The CNIG/IGN licence requires source attribution and marks derived products
with the following notice:

> Obra derivada de BDLJE CC-BY 4.0 ign.es

Source: [CNIG download record for the 28/07/2026 Shapefile](https://centrodedescargas.cnig.es/CentroDescargas/detalleArchivo?sec=9000029)
and [CNIG product catalogue](https://centrodedescargas.cnig.es/CentroDescargas/catalogo.do?Serie=LILIM).
