-- name: UpsertForecastTargetRevision :one
-- Returns the existing revision id when the exact coordinate already has one
-- (ADR 0029: several references at the same coordinate share a revision),
-- or inserts a new revision otherwise. latitude/longitude never change
-- value on conflict; the DO UPDATE clause exists only so RETURNING gives
-- back the existing id. A DO NOTHING + fallback SELECT was tried and
-- rejected: under a genuine concurrent conflict, the losing statement's
-- fallback SELECT can miss the winner's not-yet-visible commit and return
-- no row at all (confirmed by forcing the race directly against Postgres).
-- ON CONFLICT DO UPDATE is the documented safe idiom precisely because
-- Postgres re-reads the committed row before evaluating it, at the cost of
-- writing a same-value tuple on every conflict.
INSERT INTO forecast_target_revisions (latitude, longitude)
VALUES ($1, $2)
ON CONFLICT (latitude, longitude) DO UPDATE
	SET latitude = forecast_target_revisions.latitude
RETURNING id;

-- name: OpenForecastTargetReference :one
-- Opens a new current association for a reference at the given revision.
-- Fails on the partial unique index if the reference already has an open
-- association; the caller is responsible for closing one first.
INSERT INTO forecast_target_references (source_capability, source_reference, target_revision_id)
VALUES ($1, $2, $3)
RETURNING id;

-- name: CloseForecastTargetReference :exec
-- Closes a reference's current open association.
UPDATE forecast_target_references
SET valid_until = now()
WHERE source_capability = $1 AND source_reference = $2 AND valid_until IS NULL;

-- name: GetOpenForecastTargetReference :one
-- Reads a reference's current (open) association, if any.
SELECT id, source_capability, source_reference, target_revision_id, valid_from, valid_until
FROM forecast_target_references
WHERE source_capability = $1 AND source_reference = $2 AND valid_until IS NULL;

-- name: GetLatestForecastTargetReference :one
-- Reads a reference's most recent association, open or closed, ordered by
-- valid_from descending, joined to its revision's coordinate. Resolves
-- Reactivate's target revision (the last closed row's) and reports state for
-- an idempotent Deactivate or a not-found check.
SELECT
	r.id, r.source_capability, r.source_reference, r.target_revision_id,
	r.valid_from, r.valid_until,
	v.latitude, v.longitude
FROM forecast_target_references r
JOIN forecast_target_revisions v ON v.id = r.target_revision_id
WHERE r.source_capability = $1 AND r.source_reference = $2
ORDER BY r.valid_from DESC
LIMIT 1;

-- name: ListForecastTargetReferences :many
-- Lists every reference row, joined to its revision's coordinate.
-- include_inactive = false restricts the result to currently-open
-- associations; true returns every association, past and current.
SELECT
	r.id, r.source_capability, r.source_reference, r.target_revision_id,
	r.valid_from, r.valid_until,
	v.latitude, v.longitude
FROM forecast_target_references r
JOIN forecast_target_revisions v ON v.id = r.target_revision_id
WHERE sqlc.arg(include_inactive)::boolean OR r.valid_until IS NULL
ORDER BY r.source_capability, r.source_reference, r.valid_from;

-- name: ListActiveForecastTargetRevisions :many
-- The FC-18 sync-pass snapshot source: every target revision with at least
-- one currently open provenance reference (SPEC.md "a shared revision
-- remains active while at least one provenance reference is active").
SELECT DISTINCT target_revision_id
FROM forecast_target_references
WHERE valid_until IS NULL
ORDER BY target_revision_id;
