-- name: GetPromotedForecastReadRun :one
-- The queries in this file are the FC-23 internal read path (SPEC.md
-- "Internal read interfaces"). Callers run them in one read-only
-- repeatable-read transaction, so a concurrent promotion never splits a read
-- across two runs; list queries order by target revision first so rows group
-- without sorting.
SELECT r.id, r.model_run
FROM forecast_promoted_runs p
JOIN forecast_runs r ON r.id = p.current_run_id
WHERE p.model = sqlc.arg(model) AND p.grid = sqlc.arg(grid);

-- name: GetEligibleForecastReadRun :one
-- A run qualifies for an exact read when it is the promoted run of its
-- model/grid, or when it is not newer than that run and at least one of its
-- passes has a terminal attempt for every snapshotted revision: the same bar
-- PromoteForecastSyncPass requires (FC-23 task contract, decision 2).
SELECT r.id, r.model_run
FROM forecast_runs r
JOIN forecast_promoted_runs p ON p.model = r.model AND p.grid = r.grid
JOIN forecast_runs promoted ON promoted.id = p.current_run_id
WHERE r.model = sqlc.arg(model) AND r.grid = sqlc.arg(grid) AND r.model_run = sqlc.arg(model_run)
	AND (
		r.id = promoted.id
		OR (
			r.model_run <= promoted.model_run
			AND EXISTS (
				SELECT 1 FROM forecast_sync_passes sp
				WHERE sp.run_id = r.id
					AND NOT EXISTS (
						SELECT 1 FROM forecast_sync_pass_targets spt
						WHERE spt.pass_id = sp.id AND spt.attempted_at IS NULL
					)
			)
		)
	);

-- name: ListForecastReadRevisions :many
-- Returns each requested revision that exists, with its requested point and
-- whether any pass for the run recorded a successful or a failed attempt
-- for it. A missing row means the revision does not exist.
SELECT
	tr.id,
	tr.latitude,
	tr.longitude,
	COALESCE(bool_or(spt.succeeded) FILTER (WHERE spt.attempted_at IS NOT NULL), false)::boolean AS any_succeeded,
	COALESCE(bool_or(NOT spt.succeeded) FILTER (WHERE spt.attempted_at IS NOT NULL), false)::boolean AS any_failed
FROM forecast_target_revisions tr
LEFT JOIN forecast_sync_pass_targets spt
	ON spt.target_revision_id = tr.id
	AND spt.pass_id IN (SELECT sp.id FROM forecast_sync_passes sp WHERE sp.run_id = sqlc.arg(run_id))
WHERE tr.id = ANY(sqlc.arg(target_revision_ids)::bigint[])
GROUP BY tr.id
ORDER BY tr.id;

-- name: ListForecastReadValues :many
SELECT target_revision_id, valid_instant, variable, unit, value, effective_latitude, effective_longitude, source_field, source_version
FROM forecast_values
WHERE target_revision_id = ANY(sqlc.arg(target_revision_ids)::bigint[])
	AND model = sqlc.arg(model) AND grid = sqlc.arg(grid) AND model_run = sqlc.arg(model_run)
ORDER BY target_revision_id, valid_instant, variable, unit, effective_latitude, effective_longitude;

-- name: ListForecastReadSkyConditions :many
SELECT target_revision_id, valid_instant, code, effective_latitude, effective_longitude, source_field, source_version
FROM forecast_sky_conditions
WHERE target_revision_id = ANY(sqlc.arg(target_revision_ids)::bigint[])
	AND model = sqlc.arg(model) AND grid = sqlc.arg(grid) AND model_run = sqlc.arg(model_run)
ORDER BY target_revision_id, valid_instant, effective_latitude, effective_longitude;

-- name: ListForecastReadAbsences :many
-- Only absences stored under this exact run. Run-less absences carry the
-- zero-time model_run sentinel and never match a real run.
SELECT target_revision_id, valid_instant, source_field, cause, detail
FROM forecast_value_absences
WHERE target_revision_id = ANY(sqlc.arg(target_revision_ids)::bigint[])
	AND model = sqlc.arg(model) AND grid = sqlc.arg(grid) AND model_run = sqlc.arg(model_run)
ORDER BY target_revision_id, valid_instant, source_field;

-- name: ListForecastReadSolarDays :many
-- Solar days on the UTC calendar days of the run's instants for each
-- revision, the same days ingestion requested (ingestion.civilDateOf).
WITH covered AS (
	SELECT fv.target_revision_id, (fv.valid_instant AT TIME ZONE 'UTC')::date AS civil_date
	FROM forecast_values fv
	WHERE fv.target_revision_id = ANY(sqlc.arg(target_revision_ids)::bigint[])
		AND fv.model = sqlc.arg(model) AND fv.grid = sqlc.arg(grid) AND fv.model_run = sqlc.arg(model_run)
	UNION
	SELECT sc.target_revision_id, (sc.valid_instant AT TIME ZONE 'UTC')::date
	FROM forecast_sky_conditions sc
	WHERE sc.target_revision_id = ANY(sqlc.arg(target_revision_ids)::bigint[])
		AND sc.model = sqlc.arg(model) AND sc.grid = sqlc.arg(grid) AND sc.model_run = sqlc.arg(model_run)
	UNION
	SELECT va.target_revision_id, (va.valid_instant AT TIME ZONE 'UTC')::date
	FROM forecast_value_absences va
	WHERE va.target_revision_id = ANY(sqlc.arg(target_revision_ids)::bigint[])
		AND va.model = sqlc.arg(model) AND va.grid = sqlc.arg(grid) AND va.model_run = sqlc.arg(model_run)
		AND va.valid_instant <> '0001-01-01 00:00:00+00'
)
SELECT sd.target_revision_id, sd.civil_date, sd.sunrise, sd.solar_noon, sd.sunset, sd.duration_seconds, sd.source_field, sd.source_version
FROM forecast_solar_days sd
JOIN covered c ON c.target_revision_id = sd.target_revision_id AND c.civil_date = sd.civil_date
ORDER BY sd.target_revision_id, sd.civil_date;

-- name: ListForecastReadSolarAbsences :many
-- Solar absences on the same covered days, plus a revision's zero-date
-- target_error absence whenever the revision covers at least one day.
WITH covered AS (
	SELECT fv.target_revision_id, (fv.valid_instant AT TIME ZONE 'UTC')::date AS civil_date
	FROM forecast_values fv
	WHERE fv.target_revision_id = ANY(sqlc.arg(target_revision_ids)::bigint[])
		AND fv.model = sqlc.arg(model) AND fv.grid = sqlc.arg(grid) AND fv.model_run = sqlc.arg(model_run)
	UNION
	SELECT sc.target_revision_id, (sc.valid_instant AT TIME ZONE 'UTC')::date
	FROM forecast_sky_conditions sc
	WHERE sc.target_revision_id = ANY(sqlc.arg(target_revision_ids)::bigint[])
		AND sc.model = sqlc.arg(model) AND sc.grid = sqlc.arg(grid) AND sc.model_run = sqlc.arg(model_run)
	UNION
	SELECT va.target_revision_id, (va.valid_instant AT TIME ZONE 'UTC')::date
	FROM forecast_value_absences va
	WHERE va.target_revision_id = ANY(sqlc.arg(target_revision_ids)::bigint[])
		AND va.model = sqlc.arg(model) AND va.grid = sqlc.arg(grid) AND va.model_run = sqlc.arg(model_run)
		AND va.valid_instant <> '0001-01-01 00:00:00+00'
)
SELECT sa.target_revision_id, sa.civil_date, sa.cause, sa.detail
FROM forecast_solar_absences sa
WHERE EXISTS (
	SELECT 1 FROM covered c
	WHERE c.target_revision_id = sa.target_revision_id
		AND (c.civil_date = sa.civil_date OR sa.civil_date = '0001-01-01')
)
ORDER BY sa.target_revision_id, sa.civil_date;
