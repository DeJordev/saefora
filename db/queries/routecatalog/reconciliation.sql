-- name: ListReconciliationCandidates :many
SELECT r.id AS revision_id, r.route_id, r.revision_number,
       (CASE
         WHEN ro.current_public_revision_id = r.id AND ro.withdrawn_at IS NULL
          AND r.permission_expires_at <= sqlc.arg(at)::timestamptz
          AND x.route_revision_id IS NULL THEN 'public_expiry'
         WHEN s.retirement_status = 'pending' AND s.closure_kind = 'cancelled' THEN 'cancelled'
         WHEN s.retirement_status = 'pending' AND s.closure_kind = 'permission_expired' THEN 'private_expiry'
         WHEN s.retirement_status = 'pending' THEN 'released'
         ELSE 'private_expiry'
       END)::text AS category
FROM route_revisions r
JOIN routes ro ON ro.id = r.route_id
LEFT JOIN route_target_stagings s ON s.route_revision_id = r.id
LEFT JOIN route_permission_expiries x ON x.route_revision_id = r.id
LEFT JOIN route_reconciliation_attempts a ON a.route_revision_id = r.id
WHERE (ro.current_public_revision_id = r.id AND ro.withdrawn_at IS NULL
       AND r.permission_expires_at <= sqlc.arg(at)::timestamptz AND x.route_revision_id IS NULL)
   OR (s.status IN ('closed', 'ready') AND s.retirement_status = 'pending')
   OR (s.status IN ('staging', 'ready') AND s.retirement_status IS NULL
       AND r.permission_expires_at <= sqlc.arg(at)::timestamptz
       AND ro.current_public_revision_id IS DISTINCT FROM r.id)
ORDER BY a.attempt_order NULLS FIRST, r.id
LIMIT sqlc.arg(row_limit)::int;

-- name: RecordReconciliationAttempt :exec
INSERT INTO route_reconciliation_attempts (route_revision_id, attempted_at)
VALUES ($1, $2)
ON CONFLICT (route_revision_id) DO UPDATE
SET attempted_at = EXCLUDED.attempted_at,
    attempt_order = nextval('route_reconciliation_attempt_order');
