-- +goose Up

-- One normalized numeric forecast value, keyed by its complete series
-- identity (SPEC.md "Normalized archive"; ADR 0032). Repeating the same key
-- with an identical value changes no row; a differing value replaces it in
-- place (ADR 0036, "latest value wins") via the paired UpsertForecastValue
-- query — this table's UNIQUE constraint is what its ON CONFLICT targets.
CREATE TABLE forecast_values (
	id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
	target_revision_id BIGINT NOT NULL REFERENCES forecast_target_revisions (id),
	model TEXT NOT NULL CHECK (model <> ''),
	grid TEXT NOT NULL CHECK (grid <> ''),
	model_run TIMESTAMPTZ NOT NULL,
	valid_instant TIMESTAMPTZ NOT NULL,
	variable TEXT NOT NULL CHECK (variable <> ''),
	unit TEXT NOT NULL CHECK (unit <> ''),
	value DOUBLE PRECISION NOT NULL CHECK (value > '-Infinity' AND value < 'Infinity'),
	effective_latitude DOUBLE PRECISION NOT NULL CHECK (effective_latitude BETWEEN -90 AND 90),
	effective_longitude DOUBLE PRECISION NOT NULL CHECK (effective_longitude BETWEEN -180 AND 180),
	source_field TEXT NOT NULL CHECK (source_field <> ''),
	source_version TEXT NOT NULL CHECK (source_version <> ''),
	UNIQUE (target_revision_id, model, grid, model_run, variable, unit, effective_latitude, effective_longitude, valid_instant)
);

-- One normalized sky-condition observation. Sky condition has no canonical
-- variable/unit of its own (model.go); its series identity omits both and
-- carries a source code instead of a numeric value.
CREATE TABLE forecast_sky_conditions (
	id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
	target_revision_id BIGINT NOT NULL REFERENCES forecast_target_revisions (id),
	model TEXT NOT NULL CHECK (model <> ''),
	grid TEXT NOT NULL CHECK (grid <> ''),
	model_run TIMESTAMPTZ NOT NULL,
	valid_instant TIMESTAMPTZ NOT NULL,
	code TEXT NOT NULL CHECK (code <> ''),
	effective_latitude DOUBLE PRECISION NOT NULL CHECK (effective_latitude BETWEEN -90 AND 90),
	effective_longitude DOUBLE PRECISION NOT NULL CHECK (effective_longitude BETWEEN -180 AND 180),
	source_field TEXT NOT NULL CHECK (source_field <> ''),
	source_version TEXT NOT NULL CHECK (source_version <> ''),
	UNIQUE (target_revision_id, model, grid, model_run, effective_latitude, effective_longitude, valid_instant)
);

-- +goose Down
DROP TABLE forecast_sky_conditions;
DROP TABLE forecast_values;
