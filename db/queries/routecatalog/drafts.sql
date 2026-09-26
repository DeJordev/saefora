-- name: CreateRoute :one
INSERT INTO routes (id)
VALUES ($1)
RETURNING id, created_at, current_public_revision_id;

-- name: CreateRouteRevision :one
INSERT INTO route_revisions (
	route_id,
	revision_number,
	source,
	raw_gpx,
	track,
	distance_m,
	calculated_ascent_m
) VALUES (
	sqlc.arg(route_id),
	sqlc.arg(revision_number),
	sqlc.arg(source),
	sqlc.arg(raw_gpx),
	ST_SetSRID(ST_GeomFromWKB(sqlc.arg(track_wkb)::bytea), 4326),
	sqlc.arg(distance_m),
	sqlc.arg(calculated_ascent_m)
) RETURNING id, revision_number, created_at;

-- name: GetRouteRevision :one
SELECT
	id,
	route_id,
	revision_number,
	source,
	ST_AsBinary(track)::bytea AS track_wkb,
	distance_m,
	calculated_ascent_m,
	created_at
FROM route_revisions
WHERE route_id = $1 AND revision_number = $2;

-- name: GetRouteRevisionRawGPX :one
SELECT raw_gpx
FROM route_revisions
WHERE id = $1;
