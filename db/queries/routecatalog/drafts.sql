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
	raw_gpx,
	ST_AsBinary(track)::bytea AS track_wkb,
	distance_m,
	calculated_ascent_m,
	name_gl,
	short_description_gl,
	name_es,
	short_description_es,
	spanish_review_status,
	author,
	rights_basis,
	rights_description,
	public_attribution,
	permission_evidence_reference,
	rights_reviewed_at,
	rights_review_status,
	access_reviewed_at,
	access_review_status,
	permission_expires_at,
	intended_duration_minutes,
	editorial_ascent_m,
	editorial_ascent_source,
	created_at
FROM route_revisions
WHERE route_id = $1 AND revision_number = $2;

-- name: GetRouteRevisionForUpdate :one
SELECT
	r.id,
	r.route_id,
	r.revision_number,
	r.source,
	r.raw_gpx,
	ST_AsBinary(r.track)::bytea AS track_wkb,
	r.distance_m,
	r.calculated_ascent_m,
	r.name_gl,
	r.short_description_gl,
	r.name_es,
	r.short_description_es,
	r.spanish_review_status,
	r.author,
	r.rights_basis,
	r.rights_description,
	r.public_attribution,
	r.permission_evidence_reference,
	r.rights_reviewed_at,
	r.rights_review_status,
	r.access_reviewed_at,
	r.access_review_status,
	r.permission_expires_at,
	r.intended_duration_minutes,
	r.editorial_ascent_m,
	r.editorial_ascent_source,
	r.created_at,
	r.editorial_state,
	ro.current_public_revision_id
FROM route_revisions r
JOIN routes ro ON r.route_id = ro.id
WHERE r.route_id = $1 AND r.revision_number = $2
FOR UPDATE OF ro, r;

-- name: UpdateRouteRevisionEditorial :one
UPDATE route_revisions
SET
	source = sqlc.arg(source),
	name_gl = sqlc.arg(name_gl),
	short_description_gl = sqlc.arg(short_description_gl),
	name_es = sqlc.arg(name_es),
	short_description_es = sqlc.arg(short_description_es),
	spanish_review_status = sqlc.arg(spanish_review_status),
	author = sqlc.arg(author),
	rights_basis = sqlc.arg(rights_basis),
	rights_description = sqlc.arg(rights_description),
	public_attribution = sqlc.arg(public_attribution),
	permission_evidence_reference = sqlc.arg(permission_evidence_reference),
	rights_reviewed_at = sqlc.arg(rights_reviewed_at),
	rights_review_status = sqlc.arg(rights_review_status),
	access_reviewed_at = sqlc.arg(access_reviewed_at),
	access_review_status = sqlc.arg(access_review_status),
	permission_expires_at = sqlc.arg(permission_expires_at),
	intended_duration_minutes = sqlc.arg(intended_duration_minutes),
	editorial_ascent_m = sqlc.arg(editorial_ascent_m),
	editorial_ascent_source = sqlc.arg(editorial_ascent_source)
WHERE id = sqlc.arg(id)
RETURNING id, revision_number;

-- name: DeleteRouteRevisionPoints :exec
DELETE FROM route_revision_points
WHERE route_revision_id = $1;

-- name: CreateRouteRevisionPoint :one
INSERT INTO route_revision_points (
	route_revision_id,
	ordinal,
	gpx_index,
	gpx_elevation_m,
	editorial_altitude_m,
	editorial_altitude_source
) VALUES (
	$1, $2, $3, $4, $5, $6
) RETURNING id, ordinal, gpx_index;

-- name: ListRouteRevisionPoints :many
SELECT
	id,
	route_revision_id,
	ordinal,
	gpx_index,
	gpx_elevation_m,
	editorial_altitude_m,
	editorial_altitude_source,
	created_at
FROM route_revision_points
WHERE route_revision_id = $1
ORDER BY ordinal ASC;

-- name: GetRouteRevisionRawGPX :one
SELECT raw_gpx
FROM route_revisions
WHERE id = $1;
