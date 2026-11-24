-- +goose Up

CREATE TABLE route_sync_blocks (
	route_revision_id BIGINT PRIMARY KEY
		REFERENCES route_withdrawal_decisions (route_revision_id) ON DELETE RESTRICT,
	route_id UUID NOT NULL REFERENCES route_source_identities (route_id) ON DELETE RESTRICT,
	lifted_at TIMESTAMPTZ,
	lifted_by TEXT CHECK (length(trim(lifted_by)) > 0),
	lift_reason TEXT CHECK (length(trim(lift_reason)) > 0),
	lifted_through_revision INTEGER CHECK (lifted_through_revision > 0),
	created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
	FOREIGN KEY (route_revision_id, route_id)
		REFERENCES route_revisions (id, route_id) ON DELETE RESTRICT,
	CONSTRAINT route_sync_blocks_lift CHECK (
		num_nonnulls(lifted_at, lifted_by, lift_reason, lifted_through_revision) IN (0, 4)
	)
);
CREATE UNIQUE INDEX route_sync_blocks_active ON route_sync_blocks (route_id) WHERE lifted_at IS NULL;

-- Existing withdrawals of routes with a source identity are operator decisions.
INSERT INTO route_sync_blocks (route_revision_id, route_id)
SELECT withdrawal.route_revision_id, route.id
FROM routes AS route
JOIN route_source_identities AS identity ON identity.route_id = route.id
JOIN route_withdrawal_decisions AS withdrawal
	ON withdrawal.route_revision_id = route.current_public_revision_id
	AND withdrawal.route_id = route.id
WHERE route.withdrawn_at IS NOT NULL;

-- +goose Down
LOCK TABLE route_sync_blocks IN ACCESS EXCLUSIVE MODE;
-- +goose StatementBegin
DO $$
BEGIN
	IF EXISTS (SELECT 1 FROM route_sync_blocks) THEN
		RAISE EXCEPTION 'route_sync_blocks contains withdrawal blocks';
	END IF;
END;
$$;
-- +goose StatementEnd
DROP TABLE route_sync_blocks;
