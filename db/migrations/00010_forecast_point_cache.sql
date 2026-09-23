-- +goose Up

-- One immutable cache generation per cell and model run. Cell indices are
-- the only persisted location identity; the centre is derived from them.
CREATE TABLE forecast_point_generations (
	id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
	run_id BIGINT NOT NULL REFERENCES forecast_runs (id) ON DELETE CASCADE,
	easting_index BIGINT NOT NULL,
	northing_index BIGINT NOT NULL,
	created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
	UNIQUE (run_id, easting_index, northing_index)
);

CREATE TABLE forecast_point_values (
	id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
	generation_id BIGINT NOT NULL REFERENCES forecast_point_generations (id) ON DELETE CASCADE,
	valid_instant TIMESTAMPTZ NOT NULL,
	variable TEXT NOT NULL CHECK (variable <> ''),
	unit TEXT NOT NULL CHECK (unit <> ''),
	value DOUBLE PRECISION NOT NULL CHECK (value > '-Infinity' AND value < 'Infinity'),
	effective_latitude DOUBLE PRECISION NOT NULL CHECK (effective_latitude BETWEEN -90 AND 90),
	effective_longitude DOUBLE PRECISION NOT NULL CHECK (effective_longitude BETWEEN -180 AND 180),
	source_field TEXT NOT NULL CHECK (source_field <> ''),
	source_version TEXT NOT NULL CHECK (source_version <> ''),
	UNIQUE (generation_id, variable, unit, effective_latitude, effective_longitude, valid_instant)
);

CREATE TABLE forecast_point_value_absences (
	id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
	generation_id BIGINT NOT NULL REFERENCES forecast_point_generations (id) ON DELETE CASCADE,
	valid_instant TIMESTAMPTZ NOT NULL,
	source_field TEXT NOT NULL,
	cause TEXT NOT NULL CHECK (cause IN ('source_absent', 'target_error', 'normalization_rejected', 'unprocessed')),
	detail TEXT NOT NULL,
	UNIQUE (generation_id, source_field, valid_instant)
);

CREATE TABLE forecast_point_solar_days (
	id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
	generation_id BIGINT NOT NULL REFERENCES forecast_point_generations (id) ON DELETE CASCADE,
	civil_date DATE NOT NULL,
	sunrise TIMESTAMPTZ NOT NULL,
	solar_noon TIMESTAMPTZ NOT NULL,
	sunset TIMESTAMPTZ NOT NULL,
	duration_seconds INTEGER NOT NULL CHECK (duration_seconds >= 0),
	source_field TEXT NOT NULL CHECK (source_field <> ''),
	source_version TEXT NOT NULL CHECK (source_version <> ''),
	UNIQUE (generation_id, civil_date)
);

CREATE TABLE forecast_point_solar_absences (
	id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
	generation_id BIGINT NOT NULL REFERENCES forecast_point_generations (id) ON DELETE CASCADE,
	civil_date DATE NOT NULL,
	cause TEXT NOT NULL CHECK (cause IN ('source_absent', 'target_error', 'normalization_rejected', 'unprocessed')),
	detail TEXT NOT NULL,
	UNIQUE (generation_id, civil_date)
);

CREATE TABLE forecast_point_raw_responses (
	id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
	generation_id BIGINT NOT NULL REFERENCES forecast_point_generations (id) ON DELETE CASCADE,
	retrieved_at TIMESTAMPTZ NOT NULL,
	compressed_response BYTEA NOT NULL CHECK (octet_length(compressed_response) > 0)
);

-- +goose Down
DROP TABLE forecast_point_raw_responses;
DROP TABLE forecast_point_solar_absences;
DROP TABLE forecast_point_solar_days;
DROP TABLE forecast_point_value_absences;
DROP TABLE forecast_point_values;
DROP TABLE forecast_point_generations;
