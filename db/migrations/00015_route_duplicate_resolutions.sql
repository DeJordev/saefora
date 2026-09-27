-- +goose Up

-- Duplicate resolution decisions recorded for route revisions.
-- An editor resolves a duplicate match by either preparing a new revision under
-- an existing route identity or recording a non-blank reason to keep a distinct
-- identity.
CREATE TABLE route_duplicate_resolutions (
	id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
	source_route_id UUID NOT NULL REFERENCES routes (id) ON DELETE RESTRICT,
	source_revision_id BIGINT NOT NULL REFERENCES route_revisions (id) ON DELETE RESTRICT,
	decision_kind TEXT NOT NULL CHECK (decision_kind IN ('existing_route', 'distinct_identity')),
	actor TEXT NOT NULL CHECK (length(trim(actor)) > 0),
	decided_at TIMESTAMPTZ NOT NULL,
	candidate_route_ids UUID[] NOT NULL CHECK (cardinality(candidate_route_ids) > 0),
	candidate_revision_ids BIGINT[] NOT NULL CHECK (cardinality(candidate_revision_ids) > 0),
	target_route_id UUID REFERENCES routes (id) ON DELETE RESTRICT,
	created_revision_id BIGINT REFERENCES route_revisions (id) ON DELETE RESTRICT,
	distinct_reason TEXT CHECK (
		(decision_kind = 'distinct_identity' AND distinct_reason IS NOT NULL AND length(trim(distinct_reason)) > 0 AND target_route_id IS NULL AND created_revision_id IS NULL) OR
		(decision_kind = 'existing_route' AND distinct_reason IS NULL AND target_route_id IS NOT NULL AND created_revision_id IS NOT NULL)
	),
	created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX route_duplicate_resolutions_source_idx
	ON route_duplicate_resolutions (source_route_id, source_revision_id, created_at DESC);

-- Extend route revisions with duplicate resolution traceability.
-- resolved_into_revision_id marks a source revision as consumed and resolved into
-- another route's revision, rendering it ineligible for independent approval.
-- derived_from_revision_id links the newly created revision to its source draft.
-- duplicate_resolution_id points to the resolution decision record.
ALTER TABLE route_revisions
	ADD COLUMN resolved_into_revision_id BIGINT REFERENCES route_revisions (id) ON DELETE RESTRICT,
	ADD COLUMN derived_from_revision_id BIGINT REFERENCES route_revisions (id) ON DELETE RESTRICT,
	ADD COLUMN duplicate_resolution_id BIGINT REFERENCES route_duplicate_resolutions (id) ON DELETE RESTRICT,
	ADD CONSTRAINT route_revisions_resolved_into_not_self CHECK (resolved_into_revision_id IS NULL OR resolved_into_revision_id != id),
	ADD CONSTRAINT route_revisions_derived_from_not_self CHECK (derived_from_revision_id IS NULL OR derived_from_revision_id != id);

CREATE INDEX route_revisions_resolved_into_idx ON route_revisions (resolved_into_revision_id);
CREATE INDEX route_revisions_derived_from_idx ON route_revisions (derived_from_revision_id);

-- +goose Down
ALTER TABLE route_revisions
	DROP CONSTRAINT IF EXISTS route_revisions_derived_from_not_self,
	DROP CONSTRAINT IF EXISTS route_revisions_resolved_into_not_self,
	DROP COLUMN IF EXISTS duplicate_resolution_id,
	DROP COLUMN IF EXISTS derived_from_revision_id,
	DROP COLUMN IF EXISTS resolved_into_revision_id;

DROP TABLE IF EXISTS route_duplicate_resolutions;
