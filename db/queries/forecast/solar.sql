-- name: UpsertForecastSolarDay :exec
-- Inserts one normalized solar day, or replaces it in place when any field
-- at the same target revision/civil date changed (latest wins, mirroring
-- UpsertForecastValue's idempotent-replay guard; not counted as a
-- correction).
INSERT INTO forecast_solar_days (
	target_revision_id, civil_date, sunrise, solar_noon, sunset,
	duration_seconds, source_field, source_version
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
ON CONFLICT (target_revision_id, civil_date)
DO UPDATE SET
	sunrise = EXCLUDED.sunrise, solar_noon = EXCLUDED.solar_noon, sunset = EXCLUDED.sunset,
	duration_seconds = EXCLUDED.duration_seconds,
	source_field = EXCLUDED.source_field, source_version = EXCLUDED.source_version
WHERE forecast_solar_days.sunrise IS DISTINCT FROM EXCLUDED.sunrise
	OR forecast_solar_days.solar_noon IS DISTINCT FROM EXCLUDED.solar_noon
	OR forecast_solar_days.sunset IS DISTINCT FROM EXCLUDED.sunset
	OR forecast_solar_days.duration_seconds IS DISTINCT FROM EXCLUDED.duration_seconds;

-- name: ListForecastSolarDaysForTargetRevision :many
-- Persistence primitive for reading solar days back by target revision.
SELECT id, target_revision_id, civil_date, sunrise, solar_noon, sunset, duration_seconds, source_field, source_version
FROM forecast_solar_days
WHERE target_revision_id = sqlc.arg(target_revision_id)
ORDER BY civil_date;

-- name: UpsertForecastSolarAbsence :exec
-- Inserts one explicit absence, or replaces its cause/detail in place when
-- either changed at the same key (latest cause wins, mirroring
-- UpsertForecastValueAbsence; not counted as a correction).
INSERT INTO forecast_solar_absences (
	target_revision_id, civil_date, cause, detail
) VALUES ($1, $2, $3, $4)
ON CONFLICT (target_revision_id, civil_date)
DO UPDATE SET cause = EXCLUDED.cause, detail = EXCLUDED.detail
WHERE forecast_solar_absences.cause IS DISTINCT FROM EXCLUDED.cause
	OR forecast_solar_absences.detail IS DISTINCT FROM EXCLUDED.detail;

-- name: ListForecastSolarAbsencesForTargetRevision :many
SELECT id, target_revision_id, civil_date, cause, detail
FROM forecast_solar_absences
WHERE target_revision_id = sqlc.arg(target_revision_id)
ORDER BY civil_date;
