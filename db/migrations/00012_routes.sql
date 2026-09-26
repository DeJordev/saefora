-- +goose Up

-- A curated hiking route in Galicia. Each route has a stable immutable UUID
-- that serves as its identifier across revisions and in public APIs once
-- published. A newly created route begins in a private draft state with
-- current_public_revision_id NULL.
CREATE TABLE routes (
	id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
	created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
	current_public_revision_id BIGINT
);

-- An immutable editorial revision of a route. Tracks the original GPX bytes,
-- source description, derived 2D WGS 84 track, and calculated distance/ascent.
-- A revision belongs to exactly one route, identified by revision_number
-- starting at 1.
CREATE TABLE route_revisions (
	id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
	route_id UUID NOT NULL REFERENCES routes (id) ON DELETE RESTRICT,
	revision_number INTEGER NOT NULL CHECK (revision_number > 0),
	source TEXT NOT NULL CHECK (length(trim(source)) > 0),
	raw_gpx BYTEA NOT NULL CHECK (
		octet_length(raw_gpx) > 0 AND octet_length(raw_gpx) <= 10485760
	),
	track geometry(LineString, 4326) NOT NULL CHECK (
		ST_SRID(track) = 4326 AND
		ST_GeometryType(track) = 'ST_LineString' AND
		NOT ST_IsEmpty(track) AND
		ST_CoordDim(track) = 2
	),
	distance_m DOUBLE PRECISION NOT NULL CHECK (
		distance_m > 0 AND distance_m < 'Infinity'::double precision
	),
	calculated_ascent_m DOUBLE PRECISION CHECK (
		calculated_ascent_m IS NULL OR (
			calculated_ascent_m >= 0 AND calculated_ascent_m < 'Infinity'::double precision
		)
	),
	created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
	UNIQUE (route_id, revision_number),
	UNIQUE (id, route_id)
);

-- Enforces that a route's published revision belongs to that exact route.
ALTER TABLE routes
	ADD CONSTRAINT routes_current_public_revision_fk
	FOREIGN KEY (current_public_revision_id, id)
	REFERENCES route_revisions (id, route_id);

-- Spatial index on route revision tracks for bounding-box and spatial queries.
CREATE INDEX route_revisions_track_idx ON route_revisions USING GIST (track);

-- +goose Down
ALTER TABLE routes DROP CONSTRAINT IF EXISTS routes_current_public_revision_fk;
DROP TABLE IF EXISTS route_revisions;
DROP TABLE IF EXISTS routes;
