-- +goose Up

-- The administrative withdrawal of one published route revision. A row is
-- written once, in the same transaction that sets routes.withdrawn_at, and is
-- never updated by the application. It records who withdrew the revision, why
-- and when; the reason is private audit data. A revision is published at most
-- once, so it is withdrawn at most once: restoring the route requires a new
-- revision and leaves this row as history.
CREATE TABLE route_withdrawal_decisions (
	id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
	route_id UUID NOT NULL,
	route_revision_id BIGINT NOT NULL UNIQUE
		REFERENCES route_publication_decisions (route_revision_id) ON DELETE RESTRICT,
	actor TEXT NOT NULL CHECK (length(trim(actor)) > 0),
	reason TEXT NOT NULL CHECK (length(trim(reason)) > 0),
	decided_at TIMESTAMPTZ NOT NULL,
	created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
	FOREIGN KEY (route_revision_id, route_id)
		REFERENCES route_revisions (id, route_id) ON DELETE RESTRICT
);

-- +goose Down
DROP TABLE IF EXISTS route_withdrawal_decisions;
