-- +goose Up

-- The successful publication of one route revision. A row is written once,
-- in the same transaction that sets routes.current_public_revision_id to
-- that revision, and is never updated by the application. It records who
-- decided and when; the published forecast targets are the revision's
-- confirmed staging references. Failed, ineligible or conflicting attempts
-- are not recorded. A revision is published at most once: restoring a
-- withdrawn route requires a new revision.
CREATE TABLE route_publication_decisions (
	id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
	route_id UUID NOT NULL,
	route_revision_id BIGINT NOT NULL UNIQUE
		REFERENCES route_target_stagings (route_revision_id) ON DELETE RESTRICT,
	outcome TEXT NOT NULL CHECK (outcome = 'published'),
	actor TEXT NOT NULL CHECK (length(trim(actor)) > 0),
	decided_at TIMESTAMPTZ NOT NULL,
	created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
	FOREIGN KEY (route_revision_id, route_id)
		REFERENCES route_revisions (id, route_id) ON DELETE RESTRICT
);

-- +goose Down
DROP TABLE IF EXISTS route_publication_decisions;
