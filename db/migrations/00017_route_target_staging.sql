-- +goose Up

-- Private staging of one approved revision's forecast targets. A row is the
-- durable intent written before the first forecast-core registry call; it is
-- ready once every reference below has a confirmed target revision id. Ready
-- never means public: routes.current_public_revision_id alone decides that.
-- Cancellation or permission expiry closes the staging for publication once
-- and forever and leaves retirement of its references pending until every
-- reference is deactivated or proven never registered.
CREATE TABLE route_target_stagings (
	route_revision_id BIGINT PRIMARY KEY,
	route_id UUID NOT NULL,
	status TEXT NOT NULL CHECK (status IN ('staging', 'ready', 'closed')),
	created_at TIMESTAMPTZ NOT NULL,
	ready_at TIMESTAMPTZ,
	closure_kind TEXT CHECK (closure_kind IN ('cancelled', 'permission_expired')),
	closed_at TIMESTAMPTZ,
	closure_recorded_at TIMESTAMPTZ,
	cancelled_by TEXT CHECK (cancelled_by IS NULL OR length(trim(cancelled_by)) > 0),
	cancellation_reason TEXT CHECK (cancellation_reason IS NULL OR length(trim(cancellation_reason)) > 0),
	retirement_status TEXT CHECK (retirement_status IN ('pending', 'retired')),
	retirement_attempts INTEGER NOT NULL DEFAULT 0 CHECK (retirement_attempts >= 0),
	last_retirement_attempt_at TIMESTAMPTZ,
	retired_at TIMESTAMPTZ,
	FOREIGN KEY (route_revision_id, route_id)
		REFERENCES route_revisions (id, route_id) ON DELETE RESTRICT,
	CONSTRAINT route_target_stagings_ready CHECK (status <> 'ready' OR ready_at IS NOT NULL),
	CONSTRAINT route_target_stagings_closure CHECK (
		(status = 'closed') = (
			closure_kind IS NOT NULL AND closed_at IS NOT NULL AND
			closure_recorded_at IS NOT NULL AND retirement_status IS NOT NULL
		)
	),
	CONSTRAINT route_target_stagings_cancellation CHECK (
		(COALESCE(closure_kind, '') = 'cancelled') = (cancelled_by IS NOT NULL AND cancellation_reason IS NOT NULL) AND
		(cancelled_by IS NULL) = (cancellation_reason IS NULL)
	),
	CONSTRAINT route_target_stagings_retired CHECK (
		(COALESCE(retirement_status, '') = 'retired') = (retired_at IS NOT NULL)
	)
);

-- One intended forecast target reference of a staging, per evaluation point.
-- source_reference is the immutable key registered with forecast-core under
-- source capability 'route-catalog'; it is never reused for another revision
-- or point. The coordinate is the point's frozen track vertex; the target
-- revision id is null until its registration result is confirmed. It is not a
-- foreign key: forecast-core owns its tables and route-catalog reaches them
-- only through the registry interface.
CREATE TABLE route_target_references (
	route_revision_id BIGINT NOT NULL
		REFERENCES route_target_stagings (route_revision_id) ON DELETE RESTRICT,
	ordinal INTEGER NOT NULL CHECK (ordinal >= 0 AND ordinal < 5),
	source_reference TEXT NOT NULL UNIQUE CHECK (length(trim(source_reference)) > 0),
	latitude DOUBLE PRECISION NOT NULL CHECK (latitude BETWEEN -90 AND 90),
	longitude DOUBLE PRECISION NOT NULL CHECK (longitude BETWEEN -180 AND 180),
	target_revision_id BIGINT CHECK (target_revision_id IS NULL OR target_revision_id > 0),
	confirmed_at TIMESTAMPTZ,
	retirement_outcome TEXT CHECK (retirement_outcome IN ('deactivated', 'never_registered')),
	retired_at TIMESTAMPTZ,
	PRIMARY KEY (route_revision_id, ordinal),
	FOREIGN KEY (route_revision_id, ordinal)
		REFERENCES route_revision_points (route_revision_id, ordinal) ON DELETE RESTRICT,
	CONSTRAINT route_target_references_confirmed CHECK ((target_revision_id IS NULL) = (confirmed_at IS NULL)),
	CONSTRAINT route_target_references_retired CHECK ((retirement_outcome IS NULL) = (retired_at IS NULL))
);

-- +goose Down
DROP TABLE IF EXISTS route_target_references;
DROP TABLE IF EXISTS route_target_stagings;
