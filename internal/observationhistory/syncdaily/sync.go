// Package syncdaily updates the daily archive from the station inventory.
package syncdaily

import (
	"context"
	"fmt"
	"slices"
	"time"

	history "github.com/DeJordev/saefora/internal/observationhistory"
)

// Source supplies the current inventory and inclusive daily ranges.
type Source interface {
	Stations(context.Context) ([]history.Station, error)
	Daily(context.Context, []int32, time.Time, time.Time) ([]history.Measurement, error)
}

// Archive persists each successfully fetched batch independently.
type Archive interface {
	SaveStations(context.Context, []history.Station) error
	Progress(context.Context, []int32) (map[int32]time.Time, error)
	SaveDaily(context.Context, []int32, time.Time, []history.Measurement) error
}

// Run backfills eleven calendar years through yesterday UTC and revisits at
// least 30 dates ending on the latest fetched day for each station.
func Run(ctx context.Context, source Source, archive Archive, now time.Time) error {
	stations, err := source.Stations(ctx)
	if err != nil {
		return err
	}
	if err := archive.SaveStations(ctx, stations); err != nil {
		return err
	}
	utc := now.UTC()
	first := time.Date(utc.Year()-10, time.January, 1, 0, 0, 0, 0, time.UTC)
	through := utc.Truncate(24*time.Hour).AddDate(0, 0, -1)
	groups, err := groupByStart(ctx, archive, stations, first)
	if err != nil {
		return err
	}
	starts := make([]time.Time, 0, len(groups))
	for from := range groups {
		starts = append(starts, from)
	}
	slices.SortFunc(starts, time.Time.Compare)
	for _, from := range starts {
		if err := syncRange(ctx, source, archive, groups[from], from, through); err != nil {
			return err
		}
	}
	return nil
}

func groupByStart(ctx context.Context, archive Archive, stations []history.Station, first time.Time) (map[time.Time][]int32, error) {
	ids := make([]int32, len(stations))
	for i, station := range stations {
		ids[i] = station.ID
	}
	progress, err := archive.Progress(ctx, ids)
	if err != nil {
		return nil, err
	}
	groups := make(map[time.Time][]int32)
	for _, id := range ids {
		from := maxDate(first, progress[id].AddDate(0, 0, -30))
		groups[from] = append(groups[from], id)
	}
	return groups, nil
}

func maxDate(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}

func syncRange(ctx context.Context, source Source, archive Archive, ids []int32, from, through time.Time) error {
	for start := from; !start.After(through); {
		end := time.Date(start.Year(), time.December, 31, 0, 0, 0, 0, time.UTC)
		if through.Before(end) {
			end = through
		}
		for group := range slices.Chunk(ids, 5) {
			data, err := source.Daily(ctx, group, start, end)
			if err != nil {
				return fmt.Errorf("fetch station days %s to %s: %w", start.Format(time.DateOnly), end.Format(time.DateOnly), err)
			}
			if err := archive.SaveDaily(ctx, group, end, data); err != nil {
				return err
			}
		}
		start = end.AddDate(0, 0, 1)
	}
	return nil
}
