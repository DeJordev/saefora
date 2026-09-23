-- +goose Up

CREATE TABLE forecast_prune_jobs (
	id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
	started_at TIMESTAMPTZ NOT NULL,
	finished_at TIMESTAMPTZ,
	outcome TEXT CHECK (outcome IN ('complete', 'failed', 'canceled')),
	failure_category TEXT CHECK (failure_category IN ('persistence', 'canceled', 'unknown')),
	raw_response_count BIGINT NOT NULL DEFAULT 0 CHECK (raw_response_count >= 0),
	point_generation_count BIGINT NOT NULL DEFAULT 0 CHECK (point_generation_count >= 0),
	CHECK ((finished_at IS NULL) = (outcome IS NULL)),
	CHECK (finished_at IS NULL OR finished_at >= started_at),
	CHECK (
		(outcome = 'failed' AND failure_category IS NOT NULL)
		OR (outcome = 'canceled' AND failure_category = 'canceled')
		OR (outcome = 'complete' AND failure_category IS NULL)
		OR outcome IS NULL
	),
	CHECK (outcome = 'complete' OR (raw_response_count = 0 AND point_generation_count = 0))
);

-- +goose Down
DROP TABLE forecast_prune_jobs;
