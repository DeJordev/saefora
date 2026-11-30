// Package readhourly opens an archived station day and fills its hourly detail on demand.
package readhourly

import (
	"context"
	"errors"
	"fmt"
	"time"

	history "github.com/DeJordev/saefora/internal/observationhistory"
)

// ErrSourceUnavailable identifies retryable failures to obtain an hourly window.
var ErrSourceUnavailable = errors.New("hourly observation source unavailable")

// Archive validates station days and persists complete fetches, including empty windows.
type Archive interface {
	LoadHours(context.Context, int32, time.Time) ([]history.HourlyMeasurement, bool, error)
	SaveHours(context.Context, int32, time.Time, []history.HourlyMeasurement) ([]history.HourlyMeasurement, error)
}

// Source reads one day's bounded MeteoGalicia window.
type Source interface {
	Hourly(context.Context, int32, time.Time) ([]history.HourlyMeasurement, error)
}

// Reader serves a stored window or retrieves it within the public request deadline.
type Reader struct {
	archive Archive
	source  Source
}

// New composes the archive and the hourly source.
func New(archive Archive, source Source) Reader {
	return Reader{archive: archive, source: source}
}

// Hours reads a complete window or fetches both blocks before archiving them.
func (r Reader) Hours(ctx context.Context, station int32, date time.Time) ([]history.HourlyMeasurement, error) {
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	rows, found, err := r.archive.LoadHours(ctx, station, date)
	if err != nil || found {
		return rows, err
	}
	rows, err = r.source.Hourly(ctx, station, date)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrSourceUnavailable, err)
	}
	return r.archive.SaveHours(ctx, station, date, rows)
}
