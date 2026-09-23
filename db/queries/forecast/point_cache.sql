-- name: InsertForecastPointGeneration :execrows
-- A zero row count means another filler committed the unique cell/run first.
INSERT INTO forecast_point_generations (run_id, easting_index, northing_index)
VALUES ($1, $2, $3)
ON CONFLICT (run_id, easting_index, northing_index) DO NOTHING;

-- name: GetForecastPointGeneration :one
-- Return a cache header only while its run remains globally observed.
SELECT g.id, g.run_id, g.easting_index, g.northing_index,
	 r.model, r.grid, r.model_run
FROM forecast_point_generations g
JOIN forecast_runs r ON r.id = g.run_id
JOIN forecast_observed_runs o ON o.model = r.model AND o.grid = r.grid
	AND o.current_run_id = r.id
WHERE g.run_id = sqlc.arg(run_id)
	AND g.easting_index = sqlc.arg(easting_index)
	AND g.northing_index = sqlc.arg(northing_index)
FOR SHARE OF o;

-- name: GetForecastPointGenerationByID :one
SELECT id, run_id, easting_index, northing_index
FROM forecast_point_generations
WHERE id = sqlc.arg(id);

-- name: InsertForecastPointValue :exec
INSERT INTO forecast_point_values (
	generation_id, valid_instant, variable, unit, value,
	effective_latitude, effective_longitude, source_field, source_version
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9);

-- name: ListForecastPointValues :many
SELECT valid_instant, variable, unit, value, effective_latitude,
	effective_longitude, source_field, source_version
FROM forecast_point_values
WHERE generation_id = sqlc.arg(generation_id)
ORDER BY valid_instant, variable, unit, effective_latitude, effective_longitude;

-- name: InsertForecastPointValueAbsence :exec
INSERT INTO forecast_point_value_absences (generation_id, valid_instant, source_field, cause, detail)
VALUES ($1, $2, $3, $4, $5);

-- name: ListForecastPointValueAbsences :many
SELECT valid_instant, source_field, cause, detail
FROM forecast_point_value_absences
WHERE generation_id = sqlc.arg(generation_id)
ORDER BY valid_instant, source_field;

-- name: InsertForecastPointSolarDay :exec
INSERT INTO forecast_point_solar_days (
	generation_id, civil_date, sunrise, solar_noon, sunset, duration_seconds, source_field, source_version
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8);

-- name: ListForecastPointSolarDays :many
SELECT civil_date, sunrise, solar_noon, sunset, duration_seconds, source_field, source_version
FROM forecast_point_solar_days
WHERE generation_id = sqlc.arg(generation_id)
ORDER BY civil_date;

-- name: InsertForecastPointSolarAbsence :exec
INSERT INTO forecast_point_solar_absences (generation_id, civil_date, cause, detail)
VALUES ($1, $2, $3, $4);

-- name: ListForecastPointSolarAbsences :many
SELECT civil_date, cause, detail
FROM forecast_point_solar_absences
WHERE generation_id = sqlc.arg(generation_id)
ORDER BY civil_date;

-- name: InsertForecastPointRawResponse :exec
INSERT INTO forecast_point_raw_responses (generation_id, retrieved_at, compressed_response)
VALUES ($1, $2, $3);

-- name: ListForecastPointRawResponses :many
SELECT retrieved_at, compressed_response
FROM forecast_point_raw_responses
WHERE generation_id = sqlc.arg(generation_id)
ORDER BY retrieved_at, id;
