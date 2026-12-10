// Package postgres stores and reads station observations in PostgreSQL.
package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	history "github.com/DeJordev/saefora/internal/observationhistory"
)

// Archive stores observations in a shared pool owned by its caller.
type Archive struct{ pool *pgxpool.Pool }

// New constructs an archive that can read and update stations and observations.
func New(pool *pgxpool.Pool) Archive { return Archive{pool: pool} }

// SaveStations upserts inventory entries and keeps stations with archived days.
func (a Archive) SaveStations(ctx context.Context, stations []history.Station) error {
	batch := &pgx.Batch{}
	for _, station := range stations {
		batch.Queue(`INSERT INTO observation_stations (id, name, position, altitude_m)
VALUES ($1, $2, ST_SetSRID(ST_MakePoint($3, $4), 4326), $5)
ON CONFLICT (id) DO UPDATE SET name = excluded.name, position = excluded.position, altitude_m = excluded.altitude_m`,
			station.ID, station.Name, station.Longitude, station.Latitude, station.Altitude)
	}
	if err := a.pool.SendBatch(ctx, batch).Close(); err != nil {
		return fmt.Errorf("save station inventory: %w", err)
	}
	return nil
}

// SaveDaily atomically upserts a batch and records the fully fetched range.
// An absent row never deletes a prior observation.
func (a Archive) SaveDaily(ctx context.Context, ids []int32, through time.Time, measurements []history.Measurement) error {
	batch := &pgx.Batch{}
	for _, row := range measurements {
		batch.Queue(`INSERT INTO observation_daily (station_id, day, parameter, unit, quality, value)
VALUES ($1, $2::date, $3, $4, $5, $6)
ON CONFLICT (station_id, day, parameter) DO UPDATE
SET unit = excluded.unit, quality = excluded.quality, value = excluded.value
WHERE (observation_daily.unit, observation_daily.quality, observation_daily.value)
IS DISTINCT FROM (excluded.unit, excluded.quality, excluded.value)`,
			row.StationID, row.Day, row.Parameter, row.Unit, row.Quality, row.Value)
	}
	batch.Queue(`UPDATE observation_stations
SET synced_through = greatest(synced_through, $2::date) WHERE id = ANY($1)`, ids, through)
	if err := a.pool.SendBatch(ctx, batch).Close(); err != nil {
		return fmt.Errorf("save daily measurements: %w", err)
	}
	return nil
}

// Stations lists archived stations, sorted by name and identifier, with the
// dates bounding their original or interpolated values, the same values the
// per-parameter coverage counts.
func (a Archive) Stations(ctx context.Context) ([]history.Station, error) {
	rows, err := a.pool.Query(ctx, `SELECT s.id, s.name, ST_Y(s.position), ST_X(s.position), s.altitude_m, r.first, r.last
FROM observation_stations s CROSS JOIN LATERAL (SELECT min(d.day) AS first, max(d.day) AS last
	FROM observation_daily d WHERE d.station_id = s.id AND d.value IS NOT NULL AND d.quality IN (1, 5)) r
ORDER BY s.name, s.id`)
	if err != nil {
		return nil, fmt.Errorf("query observation stations: %w", err)
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (history.Station, error) {
		var station history.Station
		var first, last *time.Time
		err := row.Scan(&station.ID, &station.Name, &station.Latitude, &station.Longitude, &station.Altitude, &first, &last)
		if first != nil && last != nil {
			station.Archived = &history.DateRange{First: *first, Last: *last}
		}
		return station, err
	})
}

// Day distinguishes an unknown station and a date not yet fully fetched from a
// known station day with no measurements.
func (a Archive) Day(ctx context.Context, id int32, day time.Time) (history.Day, error) {
	rows, err := a.pool.Query(ctx, `SELECT s.name, s.synced_through, d.parameter, d.unit, d.quality, d.value
FROM observation_stations s LEFT JOIN observation_daily d ON d.station_id = s.id AND d.day = $2::date
WHERE s.id = $1 ORDER BY d.parameter`, id, day)
	if err != nil {
		return history.Day{}, fmt.Errorf("query station day: %w", err)
	}
	result, err := collectDay(rows, id, day)
	if err != nil {
		return history.Day{}, err
	}
	result.Coverage, err = a.coverage(ctx, id)
	return result, err
}

func collectDay(rows pgx.Rows, id int32, date time.Time) (history.Day, error) {
	defer rows.Close()
	day := history.Day{StationID: id, Date: date}
	var syncedThrough *time.Time
	for rows.Next() {
		row := history.Measurement{StationID: id, Day: date}
		var parameter *string
		var unit *string
		var quality *int16
		if err := rows.Scan(&day.StationName, &syncedThrough, &parameter, &unit, &quality, &row.Value); err != nil {
			return history.Day{}, fmt.Errorf("read station day: %w", err)
		}
		if parameter != nil {
			row.Parameter, row.Unit, row.Quality = *parameter, *unit, *quality
			day.Measurements = append(day.Measurements, row)
		}
	}
	if err := rows.Err(); err != nil {
		return history.Day{}, fmt.Errorf("read station day: %w", err)
	}
	if day.StationName == "" {
		return history.Day{}, history.ErrUnknownStation
	}
	if syncedThrough == nil || date.After(*syncedThrough) {
		return history.Day{}, history.ErrDateNotArchived
	}
	return day, nil
}

// Progress reports the last successfully fetched date for each requested station.
func (a Archive) Progress(ctx context.Context, ids []int32) (map[int32]time.Time, error) {
	rows, err := a.pool.Query(ctx, `SELECT id, synced_through FROM observation_stations
 WHERE id = ANY($1) AND synced_through IS NOT NULL`, ids)
	if err != nil {
		return nil, fmt.Errorf("query observation sync progress: %w", err)
	}
	defer rows.Close()
	progress := make(map[int32]time.Time)
	for rows.Next() {
		var id int32
		var through time.Time
		if err := rows.Scan(&id, &through); err != nil {
			return nil, fmt.Errorf("read observation sync progress: %w", err)
		}
		progress[id] = through
	}
	return progress, rows.Err()
}

func (a Archive) coverage(ctx context.Context, stationID int32) ([]history.Coverage, error) {
	rows, err := a.pool.Query(ctx, `SELECT parameter, min(day), max(day), count(*)
FROM observation_daily WHERE station_id = $1 AND value IS NOT NULL AND quality IN (1, 5)
GROUP BY parameter ORDER BY parameter`, stationID)
	if err != nil {
		return nil, fmt.Errorf("query observation coverage: %w", err)
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (history.Coverage, error) {
		var coverage history.Coverage
		err := row.Scan(&coverage.Parameter, &coverage.First, &coverage.Last, &coverage.Days)
		return coverage, err
	})
}
