-- +goose Up

-- Each complete Overpass inventory of the OSM hiking relations of Galicia:
-- the Overpass database timestamp, how many relations had an admitted
-- reference and when the synchronization read it. The latest row bounds how
-- far the next inventory can drop and still prove an absence. Rows are
-- append-only.
CREATE TABLE route_osm_inventories (
	id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
	source_timestamp TIMESTAMPTZ NOT NULL,
	admitted_count INTEGER NOT NULL CHECK (admitted_count >= 0),
	captured_at TIMESTAMPTZ NOT NULL,
	CHECK (source_timestamp <= captured_at)
);

-- +goose Down
-- Dropping the archive only loses the drop reference: the next complete
-- inventory after a new Up becomes the first reference again.
DROP TABLE route_osm_inventories;
