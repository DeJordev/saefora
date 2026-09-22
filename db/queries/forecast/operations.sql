-- name: StartForecastSyncJob :one
INSERT INTO forecast_sync_jobs (started_at)
VALUES (sqlc.arg(started_at))
RETURNING id;

-- name: AttachForecastSyncJobRun :execrows
UPDATE forecast_sync_jobs
SET run_id = sqlc.arg(run_id)
WHERE id = sqlc.arg(id) AND run_id IS NULL AND finished_at IS NULL;

-- name: FinishForecastSyncJob :execrows
UPDATE forecast_sync_jobs
SET finished_at = sqlc.arg(finished_at),
	outcome = sqlc.arg(outcome),
	failure_category = sqlc.narg(failure_category),
	target_count = sqlc.arg(target_count),
	succeeded_target_count = sqlc.arg(succeeded_target_count),
	failed_target_count = sqlc.arg(failed_target_count),
	value_count = sqlc.arg(value_count),
	absence_count = sqlc.arg(absence_count),
	rejected_count = sqlc.arg(rejected_count),
	correction_count = sqlc.arg(correction_count),
	gap_count = sqlc.arg(gap_count)
WHERE id = sqlc.arg(id) AND finished_at IS NULL;

-- name: InsertForecastArchiveGap :exec
INSERT INTO forecast_archive_gaps (
	model, grid, previous_run_id, next_run_id, starts_at, ends_at, cause
) VALUES (
	sqlc.arg(model), sqlc.arg(grid), sqlc.arg(previous_run_id),
	sqlc.arg(next_run_id), sqlc.arg(starts_at), sqlc.arg(ends_at), 'unknown'
)
ON CONFLICT (model, grid, previous_run_id, next_run_id) DO NOTHING;

-- name: AdvanceObservedForecastRunAndRecordGap :one
-- Advances the observed pointer and writes its possible unknown-cause cadence
-- gap in the same statement. The candidate run must already exist.
WITH previous AS (
	SELECT current_run_id
	FROM forecast_observed_runs
	WHERE model = sqlc.arg(model) AND grid = sqlc.arg(grid)
), advanced AS (
	INSERT INTO forecast_observed_runs (model, grid, current_run_id)
	VALUES (sqlc.arg(model), sqlc.arg(grid), sqlc.arg(candidate_run_id))
	ON CONFLICT (model, grid) DO UPDATE
		SET current_run_id = EXCLUDED.current_run_id, updated_at = now()
		WHERE (SELECT model_run FROM forecast_runs WHERE id = EXCLUDED.current_run_id)
			> (SELECT model_run FROM forecast_runs WHERE id = forecast_observed_runs.current_run_id)
	RETURNING current_run_id
), gap AS (
	INSERT INTO forecast_archive_gaps (
		model, grid, previous_run_id, next_run_id, starts_at, ends_at, cause
	)
	SELECT sqlc.arg(model), sqlc.arg(grid), previous.current_run_id,
		sqlc.arg(candidate_run_id), previous_run.model_run + INTERVAL '24 hours',
		candidate_run.model_run, 'unknown'
	FROM previous
	JOIN forecast_runs previous_run ON previous_run.id = previous.current_run_id
	JOIN forecast_runs candidate_run ON candidate_run.id = sqlc.arg(candidate_run_id)
	WHERE EXISTS (SELECT 1 FROM advanced)
		AND candidate_run.model_run - previous_run.model_run > INTERVAL '24 hours'
	ON CONFLICT (model, grid, previous_run_id, next_run_id) DO NOTHING
	RETURNING id
)
SELECT COALESCE(
	(SELECT current_run_id FROM advanced),
	(SELECT observed.current_run_id FROM forecast_observed_runs observed WHERE observed.model = sqlc.arg(model) AND observed.grid = sqlc.arg(grid))
)::bigint AS current_run_id,
EXISTS (SELECT 1 FROM gap) AS gap_recorded;

-- name: RecordForecastSyncPassAttemptFailure :execrows
UPDATE forecast_sync_pass_targets
SET failure_category = sqlc.arg(failure_category)
WHERE pass_id = sqlc.arg(pass_id)
	AND target_revision_id = sqlc.arg(target_revision_id)
	AND attempted_at IS NOT NULL
	AND succeeded = false
	AND failure_category IS NULL;
