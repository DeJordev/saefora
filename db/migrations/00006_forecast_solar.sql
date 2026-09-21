-- +goose Up

-- One normalized day of solar information for a monitored target revision
-- (SPEC.md "Solar information"; ADR 0033; forecast.SolarDay). No model, grid
-- or model_run: solar is not a model variable and is retained indefinitely,
-- independent of any WRF run. civil_date is a DATE (no time-of-day or
-- zone), matching forecast.CivilDate's own documented shape.
CREATE TABLE forecast_solar_days (
	id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
	target_revision_id BIGINT NOT NULL REFERENCES forecast_target_revisions (id),
	civil_date DATE NOT NULL,
	sunrise TIMESTAMPTZ NOT NULL,
	solar_noon TIMESTAMPTZ NOT NULL,
	sunset TIMESTAMPTZ NOT NULL,
	duration_seconds INTEGER NOT NULL CHECK (duration_seconds >= 0),
	source_field TEXT NOT NULL CHECK (source_field <> ''),
	source_version TEXT NOT NULL CHECK (source_version <> ''),
	UNIQUE (target_revision_id, civil_date)
);

-- One explicit, known-cause gap left in place of a SolarDay
-- (forecast.SolarAbsence). civil_date uses the zero-date sentinel
-- ('0001-01-01', matching Go's zero time.Time formatted as a date) only for
-- cause = 'target_error', which affects every day requested for the point
-- rather than one day — never NULL, so the natural key below still
-- de-duplicates a repeated unknown-date absence (Postgres treats NULL <>
-- NULL as non-matching, which would defeat de-duplication).
CREATE TABLE forecast_solar_absences (
	id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
	target_revision_id BIGINT NOT NULL REFERENCES forecast_target_revisions (id),
	civil_date DATE NOT NULL,
	cause TEXT NOT NULL CHECK (cause IN ('source_absent', 'target_error', 'normalization_rejected', 'unprocessed')),
	detail TEXT NOT NULL,
	UNIQUE (target_revision_id, civil_date)
);

-- +goose Down
DROP TABLE forecast_solar_absences;
DROP TABLE forecast_solar_days;
