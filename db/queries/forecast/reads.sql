-- name: GetPromotedForecastReadRun :one
-- The queries in this file are the internal read path (SPEC.md "Internal
-- read interfaces"). Callers run them in one read-only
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
-- ListEligibleForecastReadRuns repeats this predicate; keep both identical.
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

-- name: ListEligibleForecastReadRuns :many
-- The runs of model/grid in [from_run, to_run] that GetEligibleForecastReadRun
-- would accept, newest first, optionally only those older than before_run.
-- model_run is unique per model/grid, so the order is total and a keyset
-- cursor on it never skips or repeats a run. Keep the eligibility predicate
-- identical to GetEligibleForecastReadRun.
SELECT r.id, r.model_run
FROM forecast_runs r
JOIN forecast_promoted_runs p ON p.model = r.model AND p.grid = r.grid
JOIN forecast_runs promoted ON promoted.id = p.current_run_id
WHERE r.model = sqlc.arg(model) AND r.grid = sqlc.arg(grid)
	AND r.model_run BETWEEN sqlc.arg(from_run) AND sqlc.arg(to_run)
	AND (sqlc.narg(before_run)::timestamptz IS NULL OR r.model_run < sqlc.narg(before_run))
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
	)
ORDER BY r.model_run DESC
LIMIT sqlc.arg(run_limit);

-- name: ForecastReadRevisionExists :one
SELECT EXISTS (SELECT 1 FROM forecast_target_revisions WHERE id = sqlc.arg(id));

-- name: ListForecastReadRevisions :many
-- Returns each requested revision that exists once per requested run, with
-- its requested point and whether any pass for that run recorded a
-- successful or a failed attempt for it. Rows follow the order of run_ids,
-- then ascending revision. A revision without rows does not exist.
-- The passes join the pass targets inside the LEFT JOIN rather than through
-- a correlated IN in its ON clause: PostgreSQL cannot flatten that IN, and
-- running it once per pass-target row made the read cost grow faster than
-- the archive (FC-25 evidence).
SELECT
	runs.run_id::bigint AS run_id,
	tr.id,
	tr.latitude,
	tr.longitude,
	COALESCE(bool_or(spt.succeeded) FILTER (WHERE spt.attempted_at IS NOT NULL), false)::boolean AS any_succeeded,
	COALESCE(bool_or(NOT spt.succeeded) FILTER (WHERE spt.attempted_at IS NOT NULL), false)::boolean AS any_failed
FROM forecast_target_revisions tr
CROSS JOIN unnest(sqlc.arg(run_ids)::bigint[]) WITH ORDINALITY AS runs(run_id, position)
LEFT JOIN (forecast_sync_passes sp JOIN forecast_sync_pass_targets spt ON spt.pass_id = sp.id)
	ON sp.run_id = runs.run_id AND spt.target_revision_id = tr.id
WHERE tr.id = ANY(sqlc.arg(target_revision_ids)::bigint[])
GROUP BY runs.position, runs.run_id, tr.id
ORDER BY runs.position, tr.id;

-- name: ListForecastReadValues :many
SELECT target_revision_id, model_run, valid_instant, variable, unit, value, effective_latitude, effective_longitude, source_field, source_version
FROM forecast_values
WHERE target_revision_id = ANY(sqlc.arg(target_revision_ids)::bigint[])
	AND model = sqlc.arg(model) AND grid = sqlc.arg(grid) AND model_run = ANY(sqlc.arg(model_runs)::timestamptz[])
ORDER BY target_revision_id, model_run, valid_instant, variable, unit, effective_latitude, effective_longitude;

-- name: ListForecastReadSkyConditions :many
SELECT target_revision_id, model_run, valid_instant, code, effective_latitude, effective_longitude, source_field, source_version
FROM forecast_sky_conditions
WHERE target_revision_id = ANY(sqlc.arg(target_revision_ids)::bigint[])
	AND model = sqlc.arg(model) AND grid = sqlc.arg(grid) AND model_run = ANY(sqlc.arg(model_runs)::timestamptz[])
ORDER BY target_revision_id, model_run, valid_instant, effective_latitude, effective_longitude;

-- name: ListForecastReadAbsences :many
-- Only absences stored under the requested runs. Run-less absences carry the
-- zero-time model_run sentinel and never match a real run.
SELECT target_revision_id, model_run, valid_instant, source_field, cause, detail
FROM forecast_value_absences
WHERE target_revision_id = ANY(sqlc.arg(target_revision_ids)::bigint[])
	AND model = sqlc.arg(model) AND grid = sqlc.arg(grid) AND model_run = ANY(sqlc.arg(model_runs)::timestamptz[])
ORDER BY target_revision_id, model_run, valid_instant, source_field;

-- name: ListForecastReadSolarDays :many
-- Solar days of the (revision, civil date) pairs the caller derived from the
-- runs' instants.
SELECT sd.target_revision_id, sd.civil_date, sd.sunrise, sd.solar_noon, sd.sunset, sd.duration_seconds, sd.source_field, sd.source_version
FROM forecast_solar_days sd
WHERE (sd.target_revision_id, sd.civil_date) IN (
	-- Both arrays have one element per pair, so the two unnests zip together.
	SELECT unnest(sqlc.arg(target_revision_ids)::bigint[]), unnest(sqlc.arg(civil_dates)::date[])
)
ORDER BY sd.target_revision_id, sd.civil_date;

-- name: ListForecastReadSolarAbsences :many
-- Solar absences of the (revision, civil date) pairs the caller derived from
-- the runs' instants; a pair with the '0001-01-01' sentinel selects the
-- revision's whole-point target_error absence.
SELECT sa.target_revision_id, sa.civil_date, sa.cause, sa.detail
FROM forecast_solar_absences sa
WHERE (sa.target_revision_id, sa.civil_date) IN (
	-- Both arrays have one element per pair, so the two unnests zip together.
	SELECT unnest(sqlc.arg(target_revision_ids)::bigint[]), unnest(sqlc.arg(civil_dates)::date[])
)
ORDER BY sa.target_revision_id, sa.civil_date;
