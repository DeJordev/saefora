-- +goose Up
CREATE TABLE observation_stations (
    id integer PRIMARY KEY CHECK (id > 0),
    name text NOT NULL CHECK (name <> ''),
    position geometry(Point, 4326) NOT NULL,
    altitude_m double precision,
    synced_through date
);

CREATE TABLE observation_daily (
    station_id integer NOT NULL REFERENCES observation_stations(id),
    day date NOT NULL,
    parameter text NOT NULL,
    unit text NOT NULL,
    quality smallint NOT NULL,
    value double precision,
    PRIMARY KEY (station_id, day, parameter)
);

CREATE TABLE observation_source_responses (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    received_at timestamptz NOT NULL DEFAULT statement_timestamp(),
    request_url text NOT NULL,
    gzip_body bytea NOT NULL
);

CREATE INDEX observation_responses_by_age ON observation_source_responses (received_at);

-- +goose Down
DROP TABLE observation_source_responses;
DROP TABLE observation_daily;
DROP TABLE observation_stations;
