-- name: NormalizeForecastPointGrid :one
-- Normalize one transient WGS 84 point to the globally aligned 500 m
-- EPSG:25829 cache grid. The caller validates coordinate ranges first.
WITH input AS (
	SELECT ST_Transform(
		ST_SetSRID(ST_MakePoint(sqlc.arg(longitude)::float8, sqlc.arg(latitude)::float8), 4326),
		25829
	) AS projected
), cell AS (
	SELECT
		floor(ST_X(projected) / 500)::bigint AS easting_index,
		floor(ST_Y(projected) / 500)::bigint AS northing_index
	FROM input
), center AS (
	SELECT
		easting_index,
		northing_index,
		ST_Transform(ST_SetSRID(ST_MakePoint((easting_index + 0.5) * 500, (northing_index + 0.5) * 500), 25829), 4326) AS point
	FROM cell
)
SELECT
	easting_index,
	northing_index,
	ST_Y(point)::float8 AS center_latitude,
	ST_X(point)::float8 AS center_longitude
FROM center;
