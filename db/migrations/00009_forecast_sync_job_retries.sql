-- +goose Up

-- Rows written before this migration made no recorded retry, so they read as
-- zero without a backfill. A job with no active target makes no provider
-- request, so it can never have retried one.
ALTER TABLE forecast_sync_jobs
	ADD COLUMN retry_count INTEGER NOT NULL DEFAULT 0 CHECK (retry_count >= 0),
	ADD CONSTRAINT forecast_sync_jobs_no_targets_zero_retries
	CHECK (outcome <> 'no_targets' OR retry_count = 0);

-- +goose Down
ALTER TABLE forecast_sync_jobs
	DROP CONSTRAINT forecast_sync_jobs_no_targets_zero_retries,
	DROP COLUMN retry_count;
