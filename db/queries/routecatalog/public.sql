-- name: GetEligiblePublicRevision :one
-- Applies the same eligibility rule as EligiblePublicRevision: the route is
-- not withdrawn and the public revision's permission has not expired at `at`.
-- The joined provenance is null for a manual revision.
SELECT
	r.id,
	r.source,
	ST_AsBinary(r.track)::bytea AS track_wkb,
	r.distance_m,
	r.calculated_ascent_m,
	r.editorial_ascent_m,
	r.name_gl,
	r.short_description_gl,
	r.name_es,
	r.short_description_es,
	r.spanish_review_status,
	r.author,
	r.rights_basis,
	r.public_attribution,
	(r.access_reviewed_at AT TIME ZONE 'Europe/Madrid')::date AS access_reviewed_on,
	r.intended_duration_minutes,
	i.provider,
	i.source_key,
	s.name_text,
	s.name_lang,
	s.source_url,
	s.license,
	s.license_url,
	s.attribution,
	s.attribution_url,
	s.author AS source_author,
	(s.extracted_at AT TIME ZONE 'Europe/Madrid')::date AS extracted_on,
	s.source_updated_on,
	s.updated_on_kind,
	s.route_character,
	s.duration_kind,
	s.elevation_model,
	s.elevation_license,
	s.elevation_license_url,
	s.elevation_attribution
FROM routes ro
JOIN route_revisions r ON r.id = ro.current_public_revision_id
LEFT JOIN route_revision_sources s ON s.route_revision_id = r.id
LEFT JOIN route_source_identities i ON i.route_id = s.route_id
WHERE ro.id = sqlc.arg(route_id)
  AND ro.withdrawn_at IS NULL
  AND (r.permission_expires_at IS NULL OR r.permission_expires_at > sqlc.arg(at)::timestamptz);

-- name: ListEligiblePublicSummaries :many
-- Applies the same eligibility rule as GetEligiblePublicRevision. One
-- statement reads one snapshot, so a concurrent replacement never mixes two
-- revisions in a page. The area test is exact line/box intersection, boundary
-- included; ST_Intersects uses the track index only as a prefilter. A present
-- maximum keeps intended durations at or below it, unrounded. Every predicate
-- applies before LIMIT, so a filtered page never loses a match. The joined
-- source name and identity are null for a manual revision.
SELECT
	ro.id AS route_id,
	r.distance_m,
	r.calculated_ascent_m,
	r.editorial_ascent_m,
	r.name_gl,
	r.short_description_gl,
	r.name_es,
	r.short_description_es,
	r.spanish_review_status,
	r.intended_duration_minutes,
	s.name_text,
	s.name_lang,
	i.provider,
	i.source_key,
	ST_XMin(r.track)::float8 AS extent_west,
	ST_YMin(r.track)::float8 AS extent_south,
	ST_XMax(r.track)::float8 AS extent_east,
	ST_YMax(r.track)::float8 AS extent_north
FROM routes ro
JOIN route_revisions r ON r.id = ro.current_public_revision_id
LEFT JOIN route_revision_sources s ON s.route_revision_id = r.id
LEFT JOIN route_source_identities i ON i.route_id = s.route_id
WHERE ro.withdrawn_at IS NULL
  AND (r.permission_expires_at IS NULL OR r.permission_expires_at > sqlc.arg(at)::timestamptz)
  AND (sqlc.narg(after)::uuid IS NULL OR ro.id > sqlc.narg(after)::uuid)
  AND (
	NOT sqlc.arg(filtered)::boolean
	OR ST_Intersects(r.track, ST_MakeEnvelope(
		sqlc.arg(west)::float8, sqlc.arg(south)::float8,
		sqlc.arg(east)::float8, sqlc.arg(north)::float8, 4326))
  )
  AND (
	sqlc.narg(max_duration_minutes)::integer IS NULL
	OR r.intended_duration_minutes <= sqlc.narg(max_duration_minutes)::integer
  )
ORDER BY ro.id
LIMIT sqlc.arg(row_limit);

-- name: ListEvaluationTargets :many
-- Returns the staged forecast target references of one revision in editorial
-- order. Callers read it in the snapshot that selected the eligible revision,
-- so the references and the revision always belong together.
SELECT
	ordinal,
	latitude,
	longitude,
	target_revision_id,
	(retired_at IS NOT NULL)::boolean AS retired
FROM route_target_references
WHERE route_revision_id = $1
ORDER BY ordinal;

-- name: GetEligiblePublicRevisionID :one
-- Applies the same eligibility rule as GetEligiblePublicRevision but projects
-- only the immutable revision id: a minimal, lock-free publication check.
SELECT r.id
FROM routes ro
JOIN route_revisions r ON r.id = ro.current_public_revision_id
WHERE ro.id = sqlc.arg(route_id)
  AND ro.withdrawn_at IS NULL
  AND (r.permission_expires_at IS NULL OR r.permission_expires_at > sqlc.arg(at)::timestamptz);

-- name: ListRevisionMunicipalityCodes :many
-- The concellos of one revision under one boundary edition, the main one first.
-- Callers read them in the snapshot that selected the revision.
SELECT municipality_code
FROM route_revision_municipalities
WHERE route_revision_id = sqlc.arg(route_revision_id)
  AND boundary_edition = sqlc.arg(boundary_edition)
ORDER BY length_m DESC, municipality_code;
