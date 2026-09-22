-- +goose Up

CREATE TABLE forecast_archive_gaps (
	id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
	model TEXT NOT NULL CHECK (model <> ''),
	grid TEXT NOT NULL CHECK (grid <> ''),
	previous_run_id BIGINT NOT NULL REFERENCES forecast_runs (id),
	next_run_id BIGINT NOT NULL REFERENCES forecast_runs (id),
	starts_at TIMESTAMPTZ NOT NULL,
	ends_at TIMESTAMPTZ NOT NULL,
	cause TEXT NOT NULL CHECK (cause = 'unknown'),
	CHECK (starts_at < ends_at),
	UNIQUE (model, grid, previous_run_id, next_run_id)
);

CREATE TABLE forecast_sync_jobs (
	id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
	run_id BIGINT REFERENCES forecast_runs (id),
	started_at TIMESTAMPTZ NOT NULL,
	finished_at TIMESTAMPTZ,
	outcome TEXT CHECK (outcome IN ('complete', 'partial', 'failed', 'canceled', 'no_targets')),
	failure_category TEXT CHECK (failure_category IN ('provider', 'persistence', 'run_identity', 'canceled', 'unknown')),
	target_count INTEGER NOT NULL DEFAULT 0 CHECK (target_count >= 0),
	succeeded_target_count INTEGER NOT NULL DEFAULT 0 CHECK (succeeded_target_count >= 0),
	failed_target_count INTEGER NOT NULL DEFAULT 0 CHECK (failed_target_count >= 0),
	value_count INTEGER NOT NULL DEFAULT 0 CHECK (value_count >= 0),
	absence_count INTEGER NOT NULL DEFAULT 0 CHECK (absence_count >= 0),
	rejected_count INTEGER NOT NULL DEFAULT 0 CHECK (rejected_count >= 0),
	correction_count INTEGER NOT NULL DEFAULT 0 CHECK (correction_count >= 0),
	gap_count INTEGER NOT NULL DEFAULT 0 CHECK (gap_count >= 0),
	CHECK ((finished_at IS NULL) = (outcome IS NULL)),
	CHECK (succeeded_target_count + failed_target_count <= target_count),
	CHECK (
		(outcome = 'failed' AND failure_category IS NOT NULL)
		OR (outcome = 'canceled' AND failure_category = 'canceled')
		OR (outcome IN ('complete', 'partial', 'no_targets') AND failure_category IS NULL)
		OR outcome IS NULL
	),
	CHECK (
		outcome <> 'no_targets'
		OR (run_id IS NULL AND target_count = 0 AND succeeded_target_count = 0 AND failed_target_count = 0
			AND value_count = 0 AND absence_count = 0 AND rejected_count = 0 AND correction_count = 0 AND gap_count = 0)
	)
);

ALTER TABLE forecast_sync_pass_targets
	ADD COLUMN failure_category TEXT
	CHECK (failure_category IS NULL OR failure_category IN ('provider', 'persistence', 'run_identity', 'canceled', 'unknown')),
	ADD CONSTRAINT forecast_sync_pass_targets_failure_category_matches_outcome
	CHECK ((succeeded AND failure_category IS NULL) OR (NOT succeeded));

-- +goose Down
ALTER TABLE forecast_sync_pass_targets
	DROP CONSTRAINT forecast_sync_pass_targets_failure_category_matches_outcome,
	DROP COLUMN failure_category;
DROP TABLE forecast_sync_jobs;
DROP TABLE forecast_archive_gaps;
