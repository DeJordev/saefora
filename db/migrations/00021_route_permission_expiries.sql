-- +goose Up

-- The automatic record that a published revision's publication permission
-- expired. Public eligibility ends at permission_expires_at whether or not this
-- row exists; the row is written once by a reconciliation, in the same
-- transaction that makes the revision's reference retirement pending, and is
-- never updated by the application. effective_at is the stored expiry instant
-- and recorded_at when the reconciliation found it. The row has no actor and is
-- never a withdrawal: it neither sets routes.withdrawn_at nor touches
-- route_withdrawal_decisions, so a prior or later editorial withdrawal keeps
-- its own decision. A revision is published at most once, so it expires at
-- most once.
CREATE TABLE route_permission_expiries (
	id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
	route_id UUID NOT NULL,
	route_revision_id BIGINT NOT NULL UNIQUE
		REFERENCES route_publication_decisions (route_revision_id) ON DELETE RESTRICT,
	effective_at TIMESTAMPTZ NOT NULL,
	recorded_at TIMESTAMPTZ NOT NULL,
	created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
	FOREIGN KEY (route_revision_id, route_id)
		REFERENCES route_revisions (id, route_id) ON DELETE RESTRICT,
	CONSTRAINT route_permission_expiries_recorded_after CHECK (recorded_at >= effective_at)
);

-- +goose Down
DROP TABLE IF EXISTS route_permission_expiries;
