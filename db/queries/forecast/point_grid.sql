-- name: NormalizeForecastPointGrid :one
-- Normalize one transient WGS 84 point to the globally aligned 500 m
-- EPSG:25829 cache grid. The caller validates coordinate ranges first.
-- A projection without finite coordinates yields no row, so the caller can
-- reject the point as invalid instead of failing the bigint cast.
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
	WHERE ST_X(projected) NOT IN ('Infinity', '-Infinity', 'NaN')
		AND ST_Y(projected) NOT IN ('Infinity', '-Infinity', 'NaN')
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
