-- name: InsertForecastRawResponse :one
-- Persists one compressed diagnostic raw-response artifact. No column can
-- carry a target revision, URL, header or key; one batched response can cover
-- many coordinates, so it is not attributed to one target revision.
INSERT INTO forecast_raw_responses (model, grid, model_run, retrieved_at, compressed_response)
VALUES ($1, $2, $3, $4, $5)
RETURNING id;

-- name: GetForecastRawResponse :one
-- Reads back one stored artifact by id, for diagnostic use only.
SELECT id, model, grid, model_run, retrieved_at, compressed_response
FROM forecast_raw_responses
WHERE id = sqlc.arg(id);

-- name: DeleteForecastRawResponsesOlderThan :execrows
-- Removes every artifact retrieved strictly before cutoff. The caller
-- decides the cutoff; the prune use case computes now - 90 days using its
-- injected clock. This query enforces the strict comparison and has no
-- notion of "expiry" of its own.
DELETE FROM forecast_raw_responses
WHERE retrieved_at < sqlc.arg(cutoff)::timestamptz;
