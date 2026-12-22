-- +goose Up

-- The concellos a route revision crosses, derived from its immutable track and
-- one pinned CNIG/IGN boundary edition. length_m is the projected length inside
-- the concello; the longest one is the main concello, ties going to the lowest
-- official code. Boundaries themselves are not stored. The rows are
-- recalculable, so they follow their revision when it is deleted.
CREATE TABLE route_revision_municipalities (
	route_revision_id BIGINT NOT NULL REFERENCES route_revisions (id) ON DELETE CASCADE,
	boundary_edition TEXT NOT NULL CHECK (length(trim(boundary_edition)) > 0),
	municipality_code TEXT NOT NULL CHECK (municipality_code ~ '^[0-9]{5}$'),
	length_m DOUBLE PRECISION NOT NULL CHECK (
		length_m > 0 AND length_m < 'Infinity'::double precision
	),
	PRIMARY KEY (route_revision_id, boundary_edition, municipality_code)
);

-- +goose Down
-- The next reconciliation after a new Up assigns every public revision again.
DROP TABLE route_revision_municipalities;
