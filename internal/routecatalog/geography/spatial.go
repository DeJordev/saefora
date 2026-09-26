package geography

import (
	"context"
	"encoding/binary"
	"fmt"
	"math"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DeJordev/saefora/internal/routecatalog/gpx"
)

const classificationQuery = `
WITH boundary_source AS MATERIALIZED (
    SELECT ST_UnaryUnion(ST_GeomFromWKB($1::bytea, 4258)) AS geom
), boundary AS MATERIALIZED (
    SELECT ST_Transform(geom, 25829) AS geom FROM boundary_source
), route AS MATERIALIZED (
    SELECT ST_Transform(ST_GeomFromWKB($2::bytea, 4326), 25829) AS geom
), limits AS MATERIALIZED (
    SELECT boundary.geom AS area,
           ST_Boundary(boundary.geom) AS edge,
           -- Every band comparison uses reviewBandLimitMetres ($4), whose 1 mm
           -- margin keeps coordinate rounding and chord-approximated buffer
           -- segments from moving the exact 40 m threshold out of the band.
           ST_Buffer(boundary.geom, $4::float8, 'quad_segs=256') AS expanded
    FROM boundary
), outside AS (
    SELECT ST_Difference(route.geom, limits.area) AS geom
    FROM route CROSS JOIN limits
), selected AS MATERIALIZED (
    SELECT (item->>'index')::integer AS index,
           ST_Transform(ST_SetSRID(ST_MakePoint(
               (item->>'longitude')::double precision,
               (item->>'latitude')::double precision
           ), 4326), 25829) AS geom
    FROM jsonb_array_elements($3::jsonb) AS entries(item)
), point_state AS (
    SELECT COALESCE(bool_or(NOT ST_CoveredBy(selected.geom, limits.expanded)), false) AS clear_outside,
           COALESCE(bool_and(ST_Distance(selected.geom, limits.edge) > $4::float8), true) AS far_from_edge
    FROM limits LEFT JOIN selected ON true
), track_state AS (
    SELECT ST_IsValid(limits.area) AS boundary_valid,
           ST_IsEmpty(limits.area) AS boundary_empty,
           ST_CoveredBy(route.geom, limits.area) AS inside,
           NOT ST_IsEmpty(outside.geom) AND NOT ST_CoveredBy(outside.geom, limits.expanded) AS clear_outside,
           ST_Distance(route.geom, limits.edge) AS distance
    FROM route CROSS JOIN limits CROSS JOIN outside
), affected AS (
    SELECT COALESCE(string_agg(item, ',' ORDER BY order_key), '') AS portions
    FROM (
        SELECT (segments.path)[1] AS order_key,
               'segment:' || (segments.path)[1]::text AS item
        FROM route CROSS JOIN limits
        CROSS JOIN LATERAL ST_DumpSegments(route.geom) AS segments
        WHERE ST_DWithin(segments.geom, limits.edge, $4::float8)
        UNION ALL
        SELECT 1000000000 + selected.index AS order_key,
               'point:' || selected.index::text AS item
        FROM selected CROSS JOIN limits
        WHERE ST_DWithin(selected.geom, limits.edge, $4::float8)
    ) AS portions
)
SELECT track_state.boundary_valid, track_state.boundary_empty,
       track_state.inside, track_state.clear_outside, track_state.distance,
       point_state.clear_outside, point_state.far_from_edge, affected.portions
FROM track_state CROSS JOIN point_state CROSS JOIN affected
`

func classify(ctx context.Context, pool *pgxpool.Pool, boundary, line, selected []byte) (spatialResult, error) {
	var result spatialResult
	err := pool.QueryRow(ctx, classificationQuery, boundary, line, selected, reviewBandLimitMetres).Scan(
		&result.boundaryValid,
		&result.boundaryEmpty,
		&result.trackInside,
		&result.trackOutside,
		&result.trackDistance,
		&result.pointsOutside,
		&result.pointsFar,
		&result.affected,
	)
	if err != nil {
		return spatialResult{}, fmt.Errorf("classify track with PostGIS: %w", err)
	}
	return result, nil
}

func lineStringWKB(points []gpx.Point) []byte {
	data := make([]byte, 9+16*len(points))
	data[0] = 1
	binary.LittleEndian.PutUint32(data[1:5], 2)
	binary.LittleEndian.PutUint32(data[5:9], uint32(len(points)))
	for index, point := range points {
		start := 9 + index*16
		binary.LittleEndian.PutUint64(data[start:start+8], math.Float64bits(point.Longitude))
		binary.LittleEndian.PutUint64(data[start+8:start+16], math.Float64bits(point.Latitude))
	}
	return data
}
