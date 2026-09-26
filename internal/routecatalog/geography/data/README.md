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
python3 tools/routecatalog/extract_galicia_boundary.py \
  .cache/rc02/LINEAS_LIMITE.zip \
  internal/routecatalog/geography/data/galicia-2026-07-28.wkb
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

## Attribution

The CNIG/IGN licence requires source attribution and marks derived products
with the following notice:

> Obra derivada de BDLJE CC-BY 4.0 ign.es

Source: [CNIG download record for the 28/07/2026 Shapefile](https://centrodedescargas.cnig.es/CentroDescargas/detalleArchivo?sec=9000029)
and [CNIG product catalogue](https://centrodedescargas.cnig.es/CentroDescargas/catalogo.do?Serie=LILIM).
