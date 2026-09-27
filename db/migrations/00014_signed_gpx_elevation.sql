-- +goose Up
ALTER TABLE route_revision_points
    DROP CONSTRAINT route_revision_points_gpx_elevation_m_check,
    ADD CONSTRAINT route_revision_points_gpx_elevation_m_check
        CHECK (gpx_elevation_m IS NULL OR
            (gpx_elevation_m > '-Infinity'::double precision AND
             gpx_elevation_m < 'Infinity'::double precision));

-- +goose Down
-- PostgreSQL refuses this rollback if signed GPX elevations have been stored;
-- it never removes or rewrites those values to make the rollback succeed.
ALTER TABLE route_revision_points
    DROP CONSTRAINT route_revision_points_gpx_elevation_m_check,
    ADD CONSTRAINT route_revision_points_gpx_elevation_m_check
        CHECK (gpx_elevation_m IS NULL OR
            (gpx_elevation_m >= 0 AND
             gpx_elevation_m < 'Infinity'::double precision));
