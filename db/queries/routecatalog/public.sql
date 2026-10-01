-- name: GetEligiblePublicRevision :one
-- Applies the same eligibility rule as EligiblePublicRevision: the route is
-- not withdrawn and the public revision's permission has not expired at `at`.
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
	r.intended_duration_minutes
FROM routes ro
JOIN route_revisions r ON r.id = ro.current_public_revision_id
WHERE ro.id = sqlc.arg(route_id)
  AND ro.withdrawn_at IS NULL
  AND (r.permission_expires_at IS NULL OR r.permission_expires_at > sqlc.arg(at)::timestamptz);
