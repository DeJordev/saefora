-- name: LockPromotionRoute :one
SELECT id FROM routes WHERE id = $1 FOR UPDATE;

-- name: LoadPromotion :one
SELECT r.revision_number, r.editorial_state, r.resolved_into_revision_id,
       ro.current_public_revision_id,
       r.permission_expires_at, ST_AsBinary(r.track)::bytea AS track_wkb,
       d.id AS decision_id, d.actor, d.decided_at
FROM route_revisions r
JOIN routes ro ON ro.id = r.route_id
LEFT JOIN route_publication_decisions d ON d.route_revision_id = r.id
WHERE r.id = $1;

-- name: SetFirstPublicRevision :execrows
UPDATE routes SET current_public_revision_id = $1
WHERE id = $2 AND current_public_revision_id IS NULL;

-- name: InsertPublicationDecision :one
INSERT INTO route_publication_decisions (route_id, route_revision_id, outcome, actor, decided_at)
VALUES ($1, $2, 'published', $3, $4)
RETURNING id, actor, decided_at;
