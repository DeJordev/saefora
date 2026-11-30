-- +goose Up
CREATE TABLE observation_hourly_windows (
    station_id integer NOT NULL REFERENCES observation_stations(id) ON DELETE CASCADE,
    day date NOT NULL,
    measurements jsonb NOT NULL CHECK (jsonb_typeof(measurements) = 'array'),
    PRIMARY KEY (station_id, day)
);

-- +goose Down
DROP TABLE observation_hourly_windows;
