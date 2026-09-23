-- name: UpsertForecastRun :one
-- Get-or-create idiom: returns the existing row's id when (model, grid,
-- model_run) already exists. Unlike UpsertForecastTargetRevision, the no-op
-- update targets a non-key column so the conflict lock is FOR NO KEY UPDATE:
-- a key column would take FOR UPDATE and block point-generation FK checks,
-- deadlocking a current-run re-observation against a concurrent point fill.
INSERT INTO forecast_runs (model, grid, model_run)
VALUES ($1, $2, $3)
ON CONFLICT (model, grid, model_run) DO UPDATE
	SET observed_at = forecast_runs.observed_at
RETURNING id;

-- name: GetForecastRun :one
SELECT id, model, grid, model_run, observed_at
FROM forecast_runs
WHERE id = sqlc.arg(id);

-- name: AdvanceObservedForecastRun :one
-- Inserts the pointer row on first observation, or advances it only when
-- the candidate run is strictly newer than the currently observed one.
-- Returns the pointer's current run id (which may be unchanged from before
-- the call) and whether this call advanced it. The WHERE guard makes an
-- unsuccessful advance update no row, so the outer SELECT falls back to
-- reading the pointer's unaffected value (same "always return exactly one row" shape as
-- PromoteForecastSyncPass, avoiding a "no rows in result set" error).
WITH upserted AS (
	INSERT INTO forecast_observed_runs (model, grid, current_run_id)
	VALUES ($1, $2, $3)
	ON CONFLICT (model, grid) DO UPDATE
		SET current_run_id = EXCLUDED.current_run_id, updated_at = now()
		WHERE (SELECT model_run FROM forecast_runs WHERE id = EXCLUDED.current_run_id)
			> (SELECT model_run FROM forecast_runs WHERE id = forecast_observed_runs.current_run_id)
	RETURNING current_run_id
)
SELECT COALESCE(
	(SELECT current_run_id FROM upserted),
	(SELECT o.current_run_id FROM forecast_observed_runs o WHERE o.model = $1 AND o.grid = $2)
)::bigint AS current_run_id,
EXISTS (SELECT 1 FROM upserted) AS advanced;

-- name: GetObservedForecastRun :one
SELECT current_run_id FROM forecast_observed_runs WHERE model = $1 AND grid = $2;

-- name: GetObservedForecastRunIdentity :one
SELECT r.id, r.model_run
FROM forecast_observed_runs o
JOIN forecast_runs r ON r.id = o.current_run_id
WHERE o.model = sqlc.arg(model) AND o.grid = sqlc.arg(grid);

-- name: GetPromotedForecastRun :one
SELECT current_run_id FROM forecast_promoted_runs WHERE model = $1 AND grid = $2;

-- name: LockCurrentObservedForecastRun :one
-- A point fill holds this shared row lock through commit. An advancing
-- observation therefore waits, then deletes any generation the fill wrote.
SELECT o.current_run_id, candidate.model, candidate.grid, candidate.model_run
FROM forecast_runs candidate
JOIN forecast_observed_runs o ON o.model = candidate.model AND o.grid = candidate.grid
WHERE candidate.id = sqlc.arg(candidate_run_id)
FOR SHARE OF o;

-- name: DeleteObsoleteForecastPointGenerations :execrows
-- Called after the observed pointer advances, in the same transaction.
DELETE FROM forecast_point_generations g
USING forecast_runs old_run, forecast_runs current_run
WHERE g.run_id = old_run.id
	AND old_run.model = current_run.model
	AND old_run.grid = current_run.grid
	AND current_run.id = sqlc.arg(current_run_id)
	AND old_run.model_run < current_run.model_run;

-- name: DeleteForecastPointGenerationsNotCurrent :execrows
-- A generation survives only while its model/grid's observed pointer names
-- its run. Cascades remove the generation's complete ephemeral cache entry.
DELETE FROM forecast_point_generations g
WHERE NOT EXISTS (
	SELECT 1
	FROM forecast_runs r
	JOIN forecast_observed_runs o ON o.model = r.model AND o.grid = r.grid
		AND o.current_run_id = r.id
	WHERE r.id = g.run_id
);

-- name: BeginForecastSyncPass :one
-- Creates the pass and its complete target snapshot as one statement, so a
-- failed target insert cannot leave a partially-created pass behind.
WITH pass AS (
	INSERT INTO forecast_sync_passes (run_id)
	VALUES (sqlc.arg(run_id))
	RETURNING id
), snapshot AS (
	INSERT INTO forecast_sync_pass_targets (pass_id, target_revision_id)
	SELECT pass.id, revision.id
	FROM pass
	CROSS JOIN unnest(sqlc.arg(target_revision_ids)::bigint[]) AS revision(id)
)
SELECT id FROM pass;

-- name: RecordForecastSyncPassAttempt :execrows
-- Rows affected is 0 when target_revision_id is not part of the pass's own
-- snapshot; the caller treats that as "unknown revision for this pass".
UPDATE forecast_sync_pass_targets
SET attempted_at = now(), succeeded = $3
WHERE pass_id = $1 AND target_revision_id = $2 AND attempted_at IS NULL;

-- name: PromoteForecastSyncPass :one
-- Atomically advances the promoted pointer for the pass's (model, grid) to
-- the pass's run_id, but only when: (a) no snapshot row for the pass is
-- still pending, and (b) the pass's run is strictly newer than the
-- currently promoted one, or nothing is promoted yet. Returns whether the
-- pointer moved.
WITH pass AS (
	SELECT sp.id AS pass_id, sp.run_id, r.model, r.grid, r.model_run
	FROM forecast_sync_passes sp
	JOIN forecast_runs r ON r.id = sp.run_id
	WHERE sp.id = sqlc.arg(pass_id)
),
eligible AS (
	SELECT pass.*
	FROM pass
	WHERE NOT EXISTS (
		SELECT 1 FROM forecast_sync_pass_targets
		WHERE pass_id = pass.pass_id AND attempted_at IS NULL
	)
),
promotion AS (
	INSERT INTO forecast_promoted_runs (model, grid, current_run_id)
	SELECT eligible.model, eligible.grid, eligible.run_id
	FROM eligible
	ON CONFLICT (model, grid) DO UPDATE
		SET current_run_id = EXCLUDED.current_run_id, updated_at = now()
		WHERE (SELECT model_run FROM forecast_runs WHERE id = EXCLUDED.current_run_id)
			> (SELECT model_run FROM forecast_runs WHERE id = forecast_promoted_runs.current_run_id)
	RETURNING 1
)
SELECT EXISTS (SELECT 1 FROM promotion) AS promoted;
