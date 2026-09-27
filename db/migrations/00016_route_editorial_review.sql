-- +goose Up

-- Private editorial state of a route revision. Validation freezes the
-- revision's content; approval never changes public visibility. Every
-- existing revision starts as a draft because no review decision exists yet.
ALTER TABLE route_revisions
	ADD COLUMN editorial_state TEXT NOT NULL DEFAULT 'draft' CHECK (
		editorial_state IN ('draft', 'validated', 'approved', 'rejected')
	);

-- Successful editorial decisions on one revision. Each row records who decided,
-- when, the transition taken and a digest of the content decided upon. Failed
-- or blocked attempts are not recorded. Rows are written once and never
-- updated by the application.
CREATE TABLE route_revision_decisions (
	id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
	route_id UUID NOT NULL,
	route_revision_id BIGINT NOT NULL,
	decision_kind TEXT NOT NULL CHECK (decision_kind IN ('validate', 'approve', 'reject')),
	actor TEXT NOT NULL CHECK (length(trim(actor)) > 0),
	decided_at TIMESTAMPTZ NOT NULL,
	previous_state TEXT NOT NULL,
	resulting_state TEXT NOT NULL,
	reasons TEXT[],
	content_digest TEXT NOT NULL CHECK (length(content_digest) > 0),
	boundary_edition TEXT,
	track_identity TEXT,
	geographic_status TEXT,
	geographic_reason TEXT,
	created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
	FOREIGN KEY (route_revision_id, route_id)
		REFERENCES route_revisions (id, route_id) ON DELETE RESTRICT,
	UNIQUE (route_revision_id, decision_kind),
	UNIQUE (id, decision_kind),
	CONSTRAINT route_revision_decisions_transition CHECK (
		(decision_kind = 'validate' AND previous_state = 'draft' AND resulting_state = 'validated') OR
		(decision_kind = 'approve' AND previous_state = 'validated' AND resulting_state = 'approved') OR
		(decision_kind = 'reject' AND previous_state IN ('draft', 'validated') AND resulting_state = 'rejected')
	),
	CONSTRAINT route_revision_decisions_reasons CHECK (
		(decision_kind = 'reject' AND reasons IS NOT NULL AND cardinality(reasons) > 0 AND
			array_position(reasons, NULL) IS NULL) OR
		(decision_kind <> 'reject' AND reasons IS NULL)
	),
	CONSTRAINT route_revision_decisions_geography CHECK (
		(decision_kind = 'reject' AND boundary_edition IS NULL AND track_identity IS NULL AND
			geographic_status IS NULL AND geographic_reason IS NULL) OR
		(decision_kind <> 'reject' AND boundary_edition IS NOT NULL AND track_identity IS NOT NULL AND
			geographic_status = 'eligible' AND geographic_reason IS NOT NULL)
	)
);

-- A revision ends its review with at most one approval or rejection.
CREATE UNIQUE INDEX route_revision_decisions_one_terminal_idx
	ON route_revision_decisions (route_revision_id)
	WHERE decision_kind IN ('approve', 'reject');

-- The affirmative boundary-band finding accepted by one validation decision.
-- It is private editorial evidence: public and administrative outputs never
-- carry its evidence or rationale.
CREATE TABLE route_boundary_findings (
	id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
	decision_id BIGINT NOT NULL UNIQUE,
	decision_kind TEXT NOT NULL CHECK (decision_kind = 'validate'),
	boundary_edition TEXT NOT NULL CHECK (length(trim(boundary_edition)) > 0),
	track_identity TEXT NOT NULL CHECK (length(trim(track_identity)) > 0),
	affected TEXT NOT NULL CHECK (length(trim(affected)) > 0),
	reviewer TEXT NOT NULL CHECK (length(trim(reviewer)) > 0),
	reviewed_at TIMESTAMPTZ NOT NULL,
	evidence TEXT NOT NULL CHECK (length(trim(evidence)) > 0),
	rationale TEXT NOT NULL CHECK (length(trim(rationale)) > 0),
	whole_route_in_galicia BOOLEAN NOT NULL CHECK (whole_route_in_galicia),
	created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
	FOREIGN KEY (decision_id, decision_kind)
		REFERENCES route_revision_decisions (id, decision_kind) ON DELETE RESTRICT
);

-- +goose Down
DROP TABLE IF EXISTS route_boundary_findings;
DROP TABLE IF EXISTS route_revision_decisions;
ALTER TABLE route_revisions DROP COLUMN IF EXISTS editorial_state;
