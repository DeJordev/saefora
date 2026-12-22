#!/usr/bin/env python3
"""Extract the pinned Galicia polygons from the official CNIG Shapefiles."""

from __future__ import annotations

import argparse
import base64
import gzip
import hashlib
import json
import struct
import zipfile
from pathlib import Path


ARCHIVE_SHA256 = "d752b1b943e6c60f46a23119d6c3d4ad0b198461c502f0a5433197d7a5e34c83"
LAYER = (
    "SHP_ETRS89/recintos_autonomicas_inspire_peninbal_etrs89/"
    "recintos_autonomicas_inspire_peninbal_etrs89"
)
GALICIA_CODE = "34120000000"
GALICIA_NATLEV = (
    "https://inspire.ec.europa.eu/codelist/AdministrativeHierarchyLevel/2ndOrder"
)
MUNICIPAL_LAYER = (
    "SHP_ETRS89/recintos_municipales_inspire_peninbal_etrs89/"
    "recintos_municipales_inspire_peninbal_etrs89"
)
PROVINCIAL_LAYER = (
    "SHP_ETRS89/recintos_provinciales_inspire_peninbal_etrs89/"
    "recintos_provinciales_inspire_peninbal_etrs89"
)
GALICIA_PREFIX = "3412"
MUNICIPALITY_COUNT = 313


def sha256(data: bytes) -> str:
    return hashlib.sha256(data).hexdigest()


def dbf_records(data: bytes) -> list[dict[str, str]]:
    count, header_size, record_size = struct.unpack_from("<IHH", data, 4)
    fields = []
    offset = 32
    while data[offset] != 0x0D:
        descriptor = data[offset : offset + 32]
        name = descriptor[:11].split(b"\0", 1)[0].decode("ascii")
        fields.append((name, chr(descriptor[11]), descriptor[16]))
        offset += 32

    if header_size != offset + 1 or record_size != 1 + sum(field[2] for field in fields):
        raise ValueError("unexpected DBF layout")
    records = []
    for index in range(count):
        start = header_size + index * record_size
        record = data[start : start + record_size]
        if len(record) != record_size or record[0] == ord("*"):
            raise ValueError("deleted or truncated DBF record")
        values = {}
        cursor = 1
        for name, kind, width in fields:
            raw = record[cursor : cursor + width]
            values[name] = raw.decode("utf-8").strip() if kind == "C" else ""
            cursor += width
        records.append(values)
    return records


def polygon_rings(record: bytes) -> list[list[tuple[float, float]]]:
    if struct.unpack_from("<i", record)[0] != 5:
        raise ValueError("expected a Polygon record")
    part_count, point_count = struct.unpack_from("<ii", record, 36)
    parts_offset = 44
    parts = struct.unpack_from("<" + "i" * part_count, record, parts_offset)
    points_offset = parts_offset + part_count * 4
    if points_offset + point_count * 16 != len(record):
        raise ValueError("unexpected Polygon record layout")
    points = [
        struct.unpack_from("<2d", record, points_offset + index * 16)
        for index in range(point_count)
    ]
    rings = []
    for index, ring_start in enumerate(parts):
        ring_end = parts[index + 1] if index + 1 < len(parts) else point_count
        ring = points[ring_start:ring_end]
        if len(ring) < 4 or ring[0] != ring[-1]:
            raise ValueError("unclosed or degenerate polygon ring")
        area = sum(
            first[0] * second[1] - second[0] * first[1]
            for first, second in zip(ring, ring[1:] + ring[:1])
        )
        if area >= 0:
            raise ValueError(f"unexpected hole or ring winding at part {index}: {area}")
        rings.append(ring)
    return rings


def shapefile_records(data: bytes) -> list[bytes]:
    if len(data) < 100 or struct.unpack_from(">i", data)[0] != 9994:
        raise ValueError("invalid SHP header")
    if struct.unpack_from(">i", data, 24)[0] * 2 != len(data):
        raise ValueError("SHP declared length does not match file")
    if struct.unpack_from("<ii", data, 28) != (1000, 5):
        raise ValueError("expected a Polygon Shapefile")

    offset = 100
    records = []
    while offset < len(data):
        record_number, content_words = struct.unpack_from(">ii", data, offset)
        start = offset + 8
        end = start + content_words * 2
        if record_number != len(records) + 1 or end > len(data):
            raise ValueError("invalid SHP record sequence")
        records.append(data[start:end])
        offset = end
    return records


def read_layer(source: zipfile.ZipFile, layer: str) -> tuple[list[dict[str, str]], list[bytes]]:
    if source.read(layer + ".cpg").strip() != b"UTF-8":
        raise ValueError("unexpected DBF encoding")
    if b'AUTHORITY["EPSG","4258"]' not in source.read(layer + ".prj"):
        raise ValueError("unexpected source coordinate reference system")
    attributes = dbf_records(source.read(layer + ".dbf"))
    shapes = shapefile_records(source.read(layer + ".shp"))
    if len(attributes) != len(shapes):
        raise ValueError("DBF and SHP record counts differ")
    return attributes, shapes


def multipolygon_wkb(polygons: list[list[list[tuple[float, float]]]]) -> bytes:
    parts = [struct.pack("<BII", 1, 6, len(polygons))]
    for polygon in polygons:
        parts.append(struct.pack("<BII", 1, 3, len(polygon)))
        for ring in polygon:
            parts.append(struct.pack("<I", len(ring)))
            parts.extend(struct.pack("<2d", longitude, latitude) for longitude, latitude in ring)
    return b"".join(parts)


def read_archive(archive: Path) -> tuple[str, zipfile.ZipFile]:
    archive_hash = sha256(archive.read_bytes())
    if archive_hash != ARCHIVE_SHA256:
        raise ValueError("archive checksum does not match the pinned 28/07/2026 edition")
    return archive_hash, zipfile.ZipFile(archive)


def write_output(output: Path, data: bytes) -> str:
    output.parent.mkdir(parents=True, exist_ok=True)
    output.write_bytes(data)
    return sha256(data)


def extract(source: zipfile.ZipFile, output: Path) -> tuple[str, int, int]:
    records, shapes = read_layer(source, LAYER)
    matches = [
        index
        for index, record in enumerate(records)
        if record.get("COUNTRY") == "ES"
        and record.get("NATCODE") == GALICIA_CODE
        and record.get("NATLEV") == GALICIA_NATLEV
        and record.get("NAMEUNIT") == "Galicia"
    ]
    if len(matches) != 1:
        raise ValueError("expected exactly one Galicia autonomous-area feature")

    selected = polygon_rings(shapes[matches[0]])
    output_hash = write_output(output, multipolygon_wkb([[ring] for ring in selected]))
    return output_hash, len(selected), sum(map(len, selected))


def extract_municipalities(source: zipfile.ZipFile, output: Path) -> tuple[str, int, int]:
    """Write every Galician municipality, ordered by its five-digit INE code."""
    provinces = {
        record["NATCODE"][4:6]: record["NAMEUNIT"]
        for record in read_layer(source, PROVINCIAL_LAYER)[0]
        if record.get("NATCODE", "").startswith(GALICIA_PREFIX)
    }
    municipalities = []
    points = 0
    for record, shape in zip(*read_layer(source, MUNICIPAL_LAYER)):
        natcode = record.get("NATCODE", "")
        if not natcode.startswith(GALICIA_PREFIX):
            continue
        rings = polygon_rings(shape)
        points += sum(map(len, rings))
        code = natcode[-5:]
        municipalities.append(
            {
                "code": code,
                "name": record["NAMEUNIT"],
                "province": provinces[code[:2]],
                "wkb": base64.b64encode(multipolygon_wkb([[ring] for ring in rings])).decode("ascii"),
            }
        )
    if len({m["code"] for m in municipalities}) != MUNICIPALITY_COUNT:
        raise ValueError("unexpected number of Galician municipalities")
    municipalities.sort(key=lambda m: m["code"])
    text = json.dumps(municipalities, ensure_ascii=False, separators=(",", ":"))
    output_hash = write_output(output, gzip.compress(text.encode("utf-8"), mtime=0))
    return output_hash, len(municipalities), points


def main() -> None:
    parser = argparse.ArgumentParser()
    parser.add_argument("archive", type=Path)
    parser.add_argument("output", type=Path)
    parser.add_argument("municipalities_output", type=Path)
    args = parser.parse_args()
    archive_hash, source = read_archive(args.archive)
    with source:
        output_hash, parts, points = extract(source, args.output)
        municipal_hash, count, municipal_points = extract_municipalities(
            source, args.municipalities_output
        )
    print(f"source_sha256={archive_hash}")
    print(f"output_sha256={output_hash}")
    print(f"polygon_parts={parts}")
    print(f"points={points}")
    print(f"municipalities_sha256={municipal_hash}")
    print(f"municipalities={count}")
    print(f"municipal_points={municipal_points}")


if __name__ == "__main__":
    main()
