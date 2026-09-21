-- +goose Up

-- Compressed diagnostic copy of one original MeteoSIX numeric response
-- (SPEC.md "Original provider responses"). Never a source of truth for
-- reads; identified only by retrieval time and the model/grid/run it
-- reports, with no link to a target revision (a real request can cover up
-- to 20 points at once — see the FC-13 task contract's confirmed decision).
-- Deleted by DeleteOlderThan, called with a 90-day cutoff by FC-30's prune.
CREATE TABLE forecast_raw_responses (
	id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
	model TEXT NOT NULL CHECK (model <> ''),
	grid TEXT NOT NULL CHECK (grid <> ''),
	model_run TIMESTAMPTZ NOT NULL,
	retrieved_at TIMESTAMPTZ NOT NULL,
	compressed_response BYTEA NOT NULL
);

CREATE INDEX forecast_raw_responses_retrieved_at_idx
	ON forecast_raw_responses (retrieved_at);

-- +goose Down
DROP TABLE forecast_raw_responses;
