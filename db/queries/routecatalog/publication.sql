-- name: LockPromotionRoute :one
SELECT id FROM routes WHERE id = $1 FOR UPDATE;

-- name: LoadPromotion :one
SELECT r.revision_number, r.editorial_state, r.resolved_into_revision_id,
       ro.current_public_revision_id, ro.withdrawn_at,
       cur.revision_number AS current_revision_number, cs.retirement_status AS current_retirement,
       r.permission_expires_at, ST_AsBinary(r.track)::bytea AS track_wkb,
       d.id AS decision_id, d.actor, d.decided_at, d.replaced_revision_id,
       rep.revision_number AS replaced_revision_number, rs.retirement_status AS replaced_retirement,
       w.id AS withdrawal_id, w.actor AS withdrawal_actor, w.decided_at AS withdrawal_decided_at,
       x.id AS expiry_id, x.effective_at AS expiry_effective_at, x.recorded_at AS expiry_recorded_at,
       EXISTS (
         SELECT 1 FROM route_sync_blocks b
         WHERE b.route_id = r.route_id AND (b.lifted_at IS NULL OR r.revision_number <= b.lifted_through_revision)
       ) AS sync_blocked,
       EXISTS (
         SELECT 1 FROM route_revisions earlier
         JOIN route_withdrawal_decisions sw ON sw.route_revision_id = earlier.id
         WHERE earlier.route_id = r.route_id
           AND r.revision_number <= sw.source_withdrawn_through_revision
       ) AS source_stale
FROM route_revisions r
JOIN routes ro ON ro.id = r.route_id
LEFT JOIN route_revisions cur ON cur.id = ro.current_public_revision_id
LEFT JOIN route_target_stagings cs ON cs.route_revision_id = ro.current_public_revision_id
LEFT JOIN route_publication_decisions d ON d.route_revision_id = r.id
LEFT JOIN route_revisions rep ON rep.id = d.replaced_revision_id
LEFT JOIN route_target_stagings rs ON rs.route_revision_id = d.replaced_revision_id
LEFT JOIN route_withdrawal_decisions w ON w.route_revision_id = r.id
LEFT JOIN route_permission_expiries x ON x.route_revision_id = r.id
WHERE r.id = $1;

-- name: ObserveRoute :one
SELECT cur.revision_number AS public_revision_number, ro.withdrawn_at,
       EXISTS (SELECT 1 FROM route_sync_blocks b WHERE b.route_id = ro.id AND b.lifted_at IS NULL) AS sync_blocked
FROM routes ro
LEFT JOIN route_revisions cur ON cur.id = ro.current_public_revision_id
WHERE ro.id = $1;

-- name: SwitchPublicRevision :execrows
UPDATE routes SET current_public_revision_id = sqlc.arg(revision_id), withdrawn_at = NULL
WHERE id = sqlc.arg(route_id)
  AND current_public_revision_id IS NOT DISTINCT FROM sqlc.narg(replacing_revision_id)::bigint;

-- name: InsertPublicationDecision :one
INSERT INTO route_publication_decisions (route_id, route_revision_id, outcome, actor, decided_at, replaced_revision_id)
VALUES ($1, $2, 'published', $3, $4, $5)
RETURNING id, actor, decided_at;

-- name: ReleasePublicStaging :execrows
UPDATE route_target_stagings SET retirement_status = COALESCE(retirement_status, 'pending')
WHERE route_revision_id = $1 AND status = 'ready';

-- name: WithdrawPublicRevision :execrows
UPDATE routes SET withdrawn_at = sqlc.arg(withdrawn_at)
WHERE id = sqlc.arg(route_id)
  AND current_public_revision_id = sqlc.arg(revision_id)
  AND withdrawn_at IS NULL;

-- name: InsertWithdrawalDecision :one
INSERT INTO route_withdrawal_decisions (route_id, route_revision_id, actor, reason, decided_at, source_withdrawn_through_revision)
VALUES (sqlc.arg(route_id), sqlc.arg(route_revision_id), sqlc.arg(actor), sqlc.arg(reason), sqlc.arg(decided_at),
        CASE WHEN sqlc.arg(from_source)::boolean THEN (
            SELECT max(revision_number) FROM route_revisions WHERE route_id = sqlc.arg(route_id)
        ) END)
RETURNING id, actor, decided_at;

-- name: InsertSyncBlock :exec
INSERT INTO route_sync_blocks (route_revision_id, route_id)
SELECT sqlc.arg(route_revision_id)::bigint, i.route_id
FROM route_source_identities i
WHERE i.route_id = sqlc.arg(route_id);

-- name: IsVisiblePublicRevision :one
SELECT EXISTS (
  SELECT 1 FROM routes
  WHERE id = sqlc.arg(route_id) AND current_public_revision_id = sqlc.arg(revision_id) AND withdrawn_at IS NULL
);

-- name: InsertPermissionExpiry :one
INSERT INTO route_permission_expiries (route_id, route_revision_id, effective_at, recorded_at)
VALUES ($1, $2, $3, $4)
RETURNING id, effective_at, recorded_at;

-- name: ListDueExpiries :many
SELECT r.route_id, r.revision_number
FROM routes ro
JOIN route_revisions r ON r.id = ro.current_public_revision_id
WHERE ro.withdrawn_at IS NULL
  AND r.permission_expires_at <= sqlc.arg(at)::timestamptz
  AND NOT EXISTS (SELECT 1 FROM route_permission_expiries x WHERE x.route_revision_id = r.id)
ORDER BY r.permission_expires_at, r.id
LIMIT sqlc.arg(row_limit)::int;

-- name: EligiblePublicRevision :one
SELECT r.revision_number
FROM routes ro
JOIN route_revisions r ON r.id = ro.current_public_revision_id
WHERE ro.id = $1
  AND ro.withdrawn_at IS NULL
  AND (r.permission_expires_at IS NULL OR r.permission_expires_at > sqlc.arg(at)::timestamptz);

-- name: LiftSyncBlock :one
WITH lifted AS (
    UPDATE route_sync_blocks b
    SET lifted_at = sqlc.arg(lifted_at),
        lifted_by = sqlc.arg(lifted_by),
        lift_reason = sqlc.arg(lift_reason),
        lifted_through_revision = (
            SELECT max(r.revision_number) FROM route_revisions r WHERE r.route_id = sqlc.arg(route_id)
        )
    FROM route_revisions r
    WHERE b.route_revision_id = r.id AND b.route_id = sqlc.arg(route_id)
      AND r.revision_number = sqlc.arg(revision_number) AND b.lifted_at IS NULL
    RETURNING b.lifted_at, b.lifted_by, b.lifted_through_revision
)
SELECT lifted_at, lifted_by, lifted_through_revision FROM lifted
UNION ALL
SELECT b.lifted_at, b.lifted_by, b.lifted_through_revision
FROM route_sync_blocks b JOIN route_revisions r ON r.id = b.route_revision_id
WHERE b.route_id = sqlc.arg(route_id) AND r.revision_number = sqlc.arg(revision_number)
  AND b.lifted_at IS NOT NULL;
