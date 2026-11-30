package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	history "github.com/DeJordev/saefora/internal/observationhistory"
	"github.com/jackc/pgx/v5"
)

// LoadHours validates the station day and distinguishes empty from unfetched
// windows. A day without any daily measurement is refused unless a window was
// already archived for it.
func (a Archive) LoadHours(ctx context.Context, station int32, date time.Time) ([]history.HourlyMeasurement, bool, error) {
	var through *time.Time
	var daily bool
	var measurements []history.HourlyMeasurement
	err := a.pool.QueryRow(ctx, `SELECT s.synced_through,
  EXISTS (SELECT 1 FROM observation_daily d WHERE d.station_id = s.id AND d.day = $2::date),
  h.measurements
FROM observation_stations s
LEFT JOIN observation_hourly_windows h ON h.station_id = s.id AND h.day = $2::date
WHERE s.id = $1`, station, date).Scan(&through, &daily, &measurements)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return nil, false, history.ErrUnknownStation
	case err != nil:
		return nil, false, fmt.Errorf("read hourly observation window: %w", err)
	case through == nil || date.After(*through):
		return nil, false, history.ErrDateNotArchived
	case measurements != nil:
		return measurements, true, nil
	case !daily:
		return nil, false, history.ErrDayWithoutRecords
	default:
		return nil, false, nil
	}
}

// SaveHours stores a whole window atomically and returns the committed snapshot.
// Concurrent first readers use the winning snapshot even if both reached the source.
func (a Archive) SaveHours(ctx context.Context, station int32, date time.Time, measures []history.HourlyMeasurement) ([]history.HourlyMeasurement, error) {
	if measures == nil {
		measures = []history.HourlyMeasurement{}
	}
	tag, err := a.pool.Exec(ctx, `INSERT INTO observation_hourly_windows (station_id, day, measurements)
VALUES ($1, $2::date, $3) ON CONFLICT (station_id, day) DO NOTHING`, station, date, measures)
	if err != nil {
		return nil, fmt.Errorf("archive hourly observation window: %w", err)
	}
	if tag.RowsAffected() != 0 {
		return measures, nil
	}
	var archived []history.HourlyMeasurement
	if err := a.pool.QueryRow(ctx, `SELECT measurements FROM observation_hourly_windows
WHERE station_id = $1 AND day = $2::date`, station, date).Scan(&archived); err != nil {
		return nil, fmt.Errorf("read concurrent hourly observation window: %w", err)
	}
	return archived, nil
}
