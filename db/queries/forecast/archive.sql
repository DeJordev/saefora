-- name: UpsertForecastValue :one
-- Inserts one normalized numeric value, or replaces it in place when the
-- value at the same series identity/valid instant changed (ADR 0036,
-- "latest value wins"). The WHERE guard makes an identical replay touch no
-- row, so FC-14's own idempotency acceptance criterion holds without the
-- caller having to check first. existed/touched let the caller (FC-16)
-- derive corrected = existed AND touched, distinguishing a genuine
-- correction from a first-time insert (existed = false) and a no-op replay
-- (touched = false), without relying on the xmax system column.
WITH existing AS (
	SELECT 1 FROM forecast_values fv
	WHERE fv.target_revision_id = $1 AND fv.model = $2 AND fv.grid = $3 AND fv.model_run = $4
		AND fv.valid_instant = $5 AND fv.variable = $6 AND fv.unit = $7
		AND fv.effective_latitude = $9 AND fv.effective_longitude = $10
),
upserted AS (
	INSERT INTO forecast_values (
		target_revision_id, model, grid, model_run, valid_instant,
		variable, unit, value, effective_latitude, effective_longitude,
		source_field, source_version
	) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
	ON CONFLICT (target_revision_id, model, grid, model_run, variable, unit, effective_latitude, effective_longitude, valid_instant)
	DO UPDATE SET value = EXCLUDED.value, source_field = EXCLUDED.source_field, source_version = EXCLUDED.source_version
	WHERE forecast_values.value IS DISTINCT FROM EXCLUDED.value
	RETURNING 1
)
SELECT
	EXISTS (SELECT 1 FROM existing) AS existed,
	EXISTS (SELECT 1 FROM upserted) AS touched;

-- name: ListForecastValuesForTargetRevision :many
-- Reads every value stored for a target revision. This is FC-14's own
-- round-trip primitive, not the FC-23/24 internal read contract.
SELECT id, target_revision_id, model, grid, model_run, valid_instant, variable, unit, value, effective_latitude, effective_longitude, source_field, source_version
FROM forecast_values
WHERE target_revision_id = sqlc.arg(target_revision_id)
ORDER BY variable, valid_instant;

-- name: UpsertForecastSkyCondition :one
-- Inserts one normalized sky condition, or replaces it in place when the
-- code at the same series identity/valid instant changed. Mirrors
-- UpsertForecastValue's idempotent-replay guard and existed/touched shape.
WITH existing AS (
	SELECT 1 FROM forecast_sky_conditions sc
	WHERE sc.target_revision_id = $1 AND sc.model = $2 AND sc.grid = $3 AND sc.model_run = $4
		AND sc.valid_instant = $5 AND sc.effective_latitude = $7 AND sc.effective_longitude = $8
),
upserted AS (
	INSERT INTO forecast_sky_conditions (
		target_revision_id, model, grid, model_run, valid_instant,
		code, effective_latitude, effective_longitude,
		source_field, source_version
	) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
	ON CONFLICT (target_revision_id, model, grid, model_run, effective_latitude, effective_longitude, valid_instant)
	DO UPDATE SET code = EXCLUDED.code, source_field = EXCLUDED.source_field, source_version = EXCLUDED.source_version
	WHERE forecast_sky_conditions.code IS DISTINCT FROM EXCLUDED.code
	RETURNING 1
)
SELECT
	EXISTS (SELECT 1 FROM existing) AS existed,
	EXISTS (SELECT 1 FROM upserted) AS touched;

-- name: ListForecastSkyConditionsForTargetRevision :many
-- Reads every sky condition stored for a target revision.
SELECT id, target_revision_id, model, grid, model_run, valid_instant, code, effective_latitude, effective_longitude, source_field, source_version
FROM forecast_sky_conditions
WHERE target_revision_id = sqlc.arg(target_revision_id)
ORDER BY valid_instant;

-- name: UpsertForecastValueAbsence :exec
-- Inserts one explicit absence, or replaces its cause/detail in place when
-- either changed at the same key (latest cause wins, mirroring the value
-- upserts' idempotency; not counted as a correction, per FC-16's task
-- contract).
INSERT INTO forecast_value_absences (
	target_revision_id, model, grid, model_run, valid_instant, source_field, cause, detail
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
ON CONFLICT (target_revision_id, model, grid, model_run, source_field, valid_instant)
DO UPDATE SET cause = EXCLUDED.cause, detail = EXCLUDED.detail
WHERE forecast_value_absences.cause IS DISTINCT FROM EXCLUDED.cause
	OR forecast_value_absences.detail IS DISTINCT FROM EXCLUDED.detail;

-- name: ListForecastValueAbsencesForTargetRevision :many
-- This task's own round-trip primitive, not the FC-23/24 read contract.
SELECT id, target_revision_id, model, grid, model_run, valid_instant, source_field, cause, detail
FROM forecast_value_absences
WHERE target_revision_id = sqlc.arg(target_revision_id)
ORDER BY source_field, valid_instant;
