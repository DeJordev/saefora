#!/usr/bin/env python3
"""Extract the pinned Galicia polygon from the official CNIG Shapefile."""

from __future__ import annotations

import argparse
import hashlib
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


def shapefile_polygon(data: bytes, wanted_index: int) -> list[list[tuple[float, float]]]:
    if len(data) < 100 or struct.unpack_from(">i", data)[0] != 9994:
        raise ValueError("invalid SHP header")
    if struct.unpack_from(">i", data, 24)[0] * 2 != len(data):
        raise ValueError("SHP declared length does not match file")
    if struct.unpack_from("<ii", data, 28) != (1000, 5):
        raise ValueError("expected a Polygon Shapefile")

    offset = 100
    record_index = 0
    while offset < len(data):
        record_number, content_words = struct.unpack_from(">ii", data, offset)
        start = offset + 8
        end = start + content_words * 2
        if record_number != record_index + 1 or end > len(data):
            raise ValueError("invalid SHP record sequence")
        if record_index == wanted_index:
            return polygon_rings(data[start:end])
        offset = end
        record_index += 1
    raise ValueError("selected SHP record does not exist")


def multipolygon_wkb(polygons: list[list[list[tuple[float, float]]]]) -> bytes:
    parts = [struct.pack("<BII", 1, 6, len(polygons))]
    for polygon in polygons:
        parts.append(struct.pack("<BII", 1, 3, len(polygon)))
        for ring in polygon:
            parts.append(struct.pack("<I", len(ring)))
            parts.extend(struct.pack("<2d", longitude, latitude) for longitude, latitude in ring)
    return b"".join(parts)


def extract(archive: Path, output: Path) -> tuple[str, str, int, int]:
    archive_bytes = archive.read_bytes()
    archive_hash = sha256(archive_bytes)
    if archive_hash != ARCHIVE_SHA256:
        raise ValueError("archive checksum does not match the pinned 28/07/2026 edition")

    with zipfile.ZipFile(archive) as source:
        if source.read(LAYER + ".cpg").strip() != b"UTF-8":
            raise ValueError("unexpected DBF encoding")
        if b'AUTHORITY["EPSG","4258"]' not in source.read(LAYER + ".prj"):
            raise ValueError("unexpected source coordinate reference system")
        records = dbf_records(source.read(LAYER + ".dbf"))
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

        selected = shapefile_polygon(source.read(LAYER + ".shp"), matches[0])
        output_bytes = multipolygon_wkb([[ring] for ring in selected])
        output.parent.mkdir(parents=True, exist_ok=True)
        output.write_bytes(output_bytes)
        return archive_hash, sha256(output_bytes), len(selected), sum(map(len, selected))


def main() -> None:
    parser = argparse.ArgumentParser()
    parser.add_argument("archive", type=Path)
    parser.add_argument("output", type=Path)
    args = parser.parse_args()
    archive_hash, output_hash, parts, points = extract(args.archive, args.output)
    print(f"source_sha256={archive_hash}")
    print(f"output_sha256={output_hash}")
    print(f"polygon_parts={parts}")
    print(f"points={points}")


if __name__ == "__main__":
    main()
