-- +goose Up

-- One explicit, known-cause gap left in place of a NumericValue or
-- SkyCondition (SPEC.md "Missing data"; forecast.NumericAbsence). model_run
-- and valid_instant use the zero-time sentinel ('0001-01-01 00:00:00+00',
-- matching Go's time.Time{}) when the absence is not attributable to a
-- known run instant — never NULL, so the natural key below still
-- de-duplicates a repeated unknown-run absence (Postgres treats NULL <>
-- NULL as non-matching, which would defeat de-duplication). source_field
-- and detail are allowed blank: source_field is blank only for
-- target_error (a whole requested point failed before any source field was
-- read), and detail is blank whenever the cause needs no extra diagnostic
-- code (e.g. source_absent).
CREATE TABLE forecast_value_absences (
	id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
	target_revision_id BIGINT NOT NULL REFERENCES forecast_target_revisions (id),
	model TEXT NOT NULL CHECK (model <> ''),
	grid TEXT NOT NULL CHECK (grid <> ''),
	model_run TIMESTAMPTZ NOT NULL,
	valid_instant TIMESTAMPTZ NOT NULL,
	source_field TEXT NOT NULL,
	cause TEXT NOT NULL CHECK (cause IN ('source_absent', 'target_error', 'normalization_rejected', 'unprocessed')),
	detail TEXT NOT NULL,
	UNIQUE (target_revision_id, model, grid, model_run, source_field, valid_instant)
);

-- +goose Down
DROP TABLE forecast_value_absences;
