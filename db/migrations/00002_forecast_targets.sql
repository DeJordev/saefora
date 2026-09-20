-- +goose Up

-- A target revision is the exact-coordinate identity forecast-core archives
-- against. Multiple provenance references at the same coordinate share one
-- revision (ADR 0029); a coordinate change never rewrites this row, it opens
-- a new one (ADR 0035). latitude/longitude never change value once written;
-- the get-or-create upsert (see db/queries/forecast/targets.sql) can still
-- issue a same-value UPDATE on conflict, which is the accepted cost of the
-- concurrency-safe ON CONFLICT DO UPDATE idiom.
CREATE TABLE forecast_target_revisions (
	id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
	latitude DOUBLE PRECISION NOT NULL CHECK (latitude BETWEEN -90 AND 90),
	longitude DOUBLE PRECISION NOT NULL CHECK (longitude BETWEEN -180 AND 180),
	created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
	UNIQUE (latitude, longitude)
);

-- A provenance reference's association with a revision over time. A row with
-- valid_until IS NULL is the reference's current revision. Deactivate closes
-- the open row without opening another; reactivate opens a new row at the
-- same target_revision_id the last closed row had; moving to a new
-- coordinate closes the open row and opens one at the new/shared revision.
-- forecast-core does not interpret source_capability/source_reference.
CREATE TABLE forecast_target_references (
	id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
	source_capability TEXT NOT NULL CHECK (source_capability <> ''),
	source_reference TEXT NOT NULL CHECK (source_reference <> ''),
	target_revision_id BIGINT NOT NULL REFERENCES forecast_target_revisions (id),
	valid_from TIMESTAMPTZ NOT NULL DEFAULT now(),
	valid_until TIMESTAMPTZ,
	CHECK (valid_until IS NULL OR valid_until > valid_from),
	UNIQUE (source_capability, source_reference, valid_from)
);

-- Enforces at most one currently-active association per reference at the
-- database level, so concurrent register/deactivate/reactivate/move attempts
-- cannot create two open rows for the same reference (FC-11).
CREATE UNIQUE INDEX forecast_target_references_active_idx
	ON forecast_target_references (source_capability, source_reference)
	WHERE valid_until IS NULL;

-- +goose Down
DROP TABLE forecast_target_references;
DROP TABLE forecast_target_revisions;
