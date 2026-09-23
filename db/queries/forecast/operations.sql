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
	gap_count = sqlc.arg(gap_count),
	retry_count = sqlc.arg(retry_count)
WHERE id = sqlc.arg(id) AND finished_at IS NULL;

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
EXISTS (SELECT 1 FROM gap) AS gap_recorded,
EXISTS (SELECT 1 FROM advanced) AS advanced;

-- name: RecordForecastSyncPassAttemptFailure :execrows
UPDATE forecast_sync_pass_targets
SET failure_category = sqlc.arg(failure_category)
WHERE pass_id = sqlc.arg(pass_id)
	AND target_revision_id = sqlc.arg(target_revision_id)
	AND attempted_at IS NOT NULL
	AND succeeded = false
	AND failure_category IS NULL;

-- name: ListForecastRunStates :many
-- One row per model and grid with its observed and promoted run, if any.
SELECT COALESCE(observed.model, promoted.model)::text AS model,
	COALESCE(observed.grid, promoted.grid)::text AS grid,
	observed.current_run_id AS observed_run_id,
	observed_run.model_run AS observed_model_run,
	promoted.current_run_id AS promoted_run_id,
	promoted_run.model_run AS promoted_model_run
FROM forecast_observed_runs observed
FULL OUTER JOIN forecast_promoted_runs promoted
	ON promoted.model = observed.model AND promoted.grid = observed.grid
LEFT JOIN forecast_runs observed_run ON observed_run.id = observed.current_run_id
LEFT JOIN forecast_runs promoted_run ON promoted_run.id = promoted.current_run_id
ORDER BY 1, 2;

-- name: GetLatestFinishedForecastSyncJob :one
SELECT * FROM forecast_sync_jobs
WHERE outcome IS NOT NULL
ORDER BY finished_at DESC, id DESC
LIMIT 1;

-- name: GetLatestSuccessfulForecastSyncJob :one
SELECT * FROM forecast_sync_jobs
WHERE outcome IN ('complete', 'partial')
ORDER BY finished_at DESC, id DESC
LIMIT 1;

-- name: GetLatestUnfinishedForecastSyncJob :one
-- The newest job without an outcome, only when it started after the latest
-- finished job; older rows were interrupted and are superseded.
WITH last_finished AS (
	SELECT started_at, id FROM forecast_sync_jobs
	WHERE outcome IS NOT NULL
	ORDER BY finished_at DESC, id DESC
	LIMIT 1
)
SELECT job.id, job.started_at, job.run_id
FROM forecast_sync_jobs job
WHERE job.outcome IS NULL
	AND NOT EXISTS (
		SELECT 1 FROM last_finished
		WHERE (last_finished.started_at, last_finished.id) >= (job.started_at, job.id)
	)
ORDER BY job.started_at DESC, job.id DESC
LIMIT 1;

-- name: CountForecastArchiveGaps :one
SELECT count(*) FROM forecast_archive_gaps;

-- name: StartForecastPruneJob :one
INSERT INTO forecast_prune_jobs (started_at)
VALUES (sqlc.arg(started_at))
RETURNING id;

-- name: FinishForecastPruneJob :execrows
UPDATE forecast_prune_jobs
SET finished_at = sqlc.arg(finished_at),
	outcome = sqlc.arg(outcome),
	failure_category = sqlc.narg(failure_category),
	raw_response_count = sqlc.arg(raw_response_count),
	point_generation_count = sqlc.arg(point_generation_count)
WHERE id = sqlc.arg(id) AND finished_at IS NULL;

-- name: GetLatestFinishedForecastPruneJob :one
SELECT * FROM forecast_prune_jobs
WHERE outcome IS NOT NULL
ORDER BY finished_at DESC, id DESC
LIMIT 1;

-- name: GetLatestSuccessfulForecastPruneJob :one
SELECT * FROM forecast_prune_jobs
WHERE outcome = 'complete'
ORDER BY finished_at DESC, id DESC
LIMIT 1;

-- name: GetLatestForecastArchiveGap :one
SELECT model, grid, starts_at, ends_at FROM forecast_archive_gaps
ORDER BY ends_at DESC, id DESC
LIMIT 1;
