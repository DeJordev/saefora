-- name: UpsertForecastValue :execrows
-- Inserts one normalized numeric value, or replaces it in place when the
-- value at the same series identity/valid instant changed (ADR 0036,
-- "latest value wins"). The WHERE guard makes an identical replay affect
-- zero rows, so FC-14's own idempotency acceptance criterion holds without
-- the caller having to check first.
INSERT INTO forecast_values (
	target_revision_id, model, grid, model_run, valid_instant,
	variable, unit, value, effective_latitude, effective_longitude,
	source_field, source_version
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
ON CONFLICT (target_revision_id, model, grid, model_run, variable, unit, effective_latitude, effective_longitude, valid_instant)
DO UPDATE SET value = EXCLUDED.value, source_field = EXCLUDED.source_field, source_version = EXCLUDED.source_version
WHERE forecast_values.value IS DISTINCT FROM EXCLUDED.value;

-- name: ListForecastValuesForTargetRevision :many
-- Reads every value stored for a target revision. This is FC-14's own
-- round-trip primitive, not the FC-23/24 internal read contract.
SELECT id, target_revision_id, model, grid, model_run, valid_instant, variable, unit, value, effective_latitude, effective_longitude, source_field, source_version
FROM forecast_values
WHERE target_revision_id = sqlc.arg(target_revision_id)
ORDER BY variable, valid_instant;

-- name: UpsertForecastSkyCondition :execrows
-- Inserts one normalized sky condition, or replaces it in place when the
-- code at the same series identity/valid instant changed. Mirrors
-- UpsertForecastValue's idempotent-replay guard.
INSERT INTO forecast_sky_conditions (
	target_revision_id, model, grid, model_run, valid_instant,
	code, effective_latitude, effective_longitude,
	source_field, source_version
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
ON CONFLICT (target_revision_id, model, grid, model_run, effective_latitude, effective_longitude, valid_instant)
DO UPDATE SET code = EXCLUDED.code, source_field = EXCLUDED.source_field, source_version = EXCLUDED.source_version
WHERE forecast_sky_conditions.code IS DISTINCT FROM EXCLUDED.code;

-- name: ListForecastSkyConditionsForTargetRevision :many
-- Reads every sky condition stored for a target revision.
SELECT id, target_revision_id, model, grid, model_run, valid_instant, code, effective_latitude, effective_longitude, source_field, source_version
FROM forecast_sky_conditions
WHERE target_revision_id = sqlc.arg(target_revision_id)
ORDER BY valid_instant;
