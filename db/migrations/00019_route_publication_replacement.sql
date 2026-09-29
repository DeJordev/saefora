-- +goose Up

-- A withdrawn route stays hidden while keeping its stable id, its last public
-- revision in current_public_revision_id and its decision history. Only the
-- publication of a new revision clears the withdrawal.
ALTER TABLE routes
	ADD COLUMN withdrawn_at TIMESTAMPTZ,
	ADD CONSTRAINT routes_withdrawn_public CHECK (withdrawn_at IS NULL OR current_public_revision_id IS NOT NULL);

-- The formerly public revision that a publication replaced, or restored after
-- a withdrawal; null for a first publication. It must itself have been
-- published, belong to the same route and differ from the new revision.
ALTER TABLE route_publication_decisions
	ADD COLUMN replaced_revision_id BIGINT
		REFERENCES route_publication_decisions (route_revision_id) ON DELETE RESTRICT,
	ADD CONSTRAINT route_publication_decisions_replaced_route
		FOREIGN KEY (replaced_revision_id, route_id) REFERENCES route_revisions (id, route_id) ON DELETE RESTRICT,
	ADD CONSTRAINT route_publication_decisions_replaced_other
		CHECK (replaced_revision_id IS NULL OR replaced_revision_id <> route_revision_id);

-- A ready staging whose revision is no longer public keeps its status and
-- confirmed targets, and gains a pending retirement of its references. An
-- open staging never carries retirement state.
ALTER TABLE route_target_stagings
	ADD CONSTRAINT route_target_stagings_retirement_scope
		CHECK (retirement_status IS NULL OR status IN ('ready', 'closed'));

-- +goose Down
ALTER TABLE route_target_stagings DROP CONSTRAINT IF EXISTS route_target_stagings_retirement_scope;
ALTER TABLE route_publication_decisions
	DROP CONSTRAINT IF EXISTS route_publication_decisions_replaced_other,
	DROP CONSTRAINT IF EXISTS route_publication_decisions_replaced_route,
	DROP COLUMN IF EXISTS replaced_revision_id;
ALTER TABLE routes
	DROP CONSTRAINT IF EXISTS routes_withdrawn_public,
	DROP COLUMN IF EXISTS withdrawn_at;
