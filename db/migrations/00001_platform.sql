-- +goose Up
CREATE EXTENSION IF NOT EXISTS postgis;

-- +goose Down
-- PostGIS is a platform capability and may own data created by later migrations.
-- Rolling back the schema marker must never cascade into those objects.
SELECT 1;
