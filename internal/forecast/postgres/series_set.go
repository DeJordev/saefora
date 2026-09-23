package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/DeJordev/saefora/internal/forecast"
	"github.com/DeJordev/saefora/internal/forecast/postgres/generated"
	"github.com/DeJordev/saefora/internal/forecast/reads"
)

// seriesSet groups one run's rows into a Series per requested revision.
// Each list query returns rows ordered by revision and then by the Series
// field's documented order, so appending preserves that order.
type seriesSet struct {
	run    readRun
	ids    []int64
	series []reads.Series
	index  map[int64]int
}

// readRunSeries reads every requested revision's rows for run with a fixed
// number of set-based queries, whatever the number of revisions. It returns
// ErrUnknownTargetRevision when any revision does not exist. Solar rows load
// last because the days they cover come from the rows loaded before them.
func readRunSeries(ctx context.Context, queries *generated.Queries, run readRun, revisions []forecast.TargetRevisionID) ([]reads.Series, error) {
	set := &seriesSet{run: run, ids: make([]int64, len(revisions))}
	for i, revision := range revisions {
		set.ids[i] = int64(revision)
	}
	loaders := []func(context.Context, *generated.Queries) error{
		set.loadRevisions,
		set.loadValues,
		set.loadSkyConditions,
		set.loadAbsences,
		set.loadSolarDays,
		set.loadSolarAbsences,
	}
	for _, load := range loaders {
		if err := load(ctx, queries); err != nil {
			return nil, err
		}
	}
	return set.series, nil
}

func (s *seriesSet) at(revision int64) *reads.Series {
	return &s.series[s.index[revision]]
}

func (s *seriesSet) modelRun() pgtype.Timestamptz {
	return toTimestamptz(s.run.modelRun)
}

func (s *seriesSet) loadRevisions(ctx context.Context, queries *generated.Queries) error {
	rows, err := queries.ListForecastReadRevisions(ctx, generated.ListForecastReadRevisionsParams{RunID: s.run.id, TargetRevisionIds: s.ids})
	if err != nil {
		return fmt.Errorf("list target revisions: %w", err)
	}
	if len(rows) != len(s.ids) {
		return reads.ErrUnknownTargetRevision
	}
	s.series = make([]reads.Series, len(rows))
	s.index = make(map[int64]int, len(rows))
	for i, row := range rows {
		s.index[row.ID] = i
		s.series[i] = reads.Series{
			TargetRevision: forecast.TargetRevisionID(row.ID),
			RequestedPoint: forecast.Point{Longitude: row.Longitude, Latitude: row.Latitude},
			Model:          s.run.model,
			Grid:           s.run.grid,
			ModelRun:       s.run.modelRun,
			Coverage:       coverageOf(row.AnySucceeded, row.AnyFailed),
		}
	}
	return nil
}

func (s *seriesSet) loadValues(ctx context.Context, queries *generated.Queries) error {
	rows, err := queries.ListForecastReadValues(ctx, generated.ListForecastReadValuesParams{
		TargetRevisionIds: s.ids, Model: s.run.model, Grid: s.run.grid, ModelRun: s.modelRun(),
	})
	if err != nil {
		return fmt.Errorf("list forecast values: %w", err)
	}
	for _, row := range rows {
		series := s.at(row.TargetRevisionID)
		series.Values = append(series.Values, forecast.NumericValue{
			Model:          s.run.model,
			Grid:           s.run.grid,
			ModelRun:       s.run.modelRun,
			ValidInstant:   fromReadInstant(row.ValidInstant),
			Variable:       forecast.CanonicalVariable(row.Variable),
			Unit:           forecast.Unit(row.Unit),
			Value:          row.Value,
			RequestedPoint: series.RequestedPoint,
			EffectivePoint: forecast.Point{Longitude: row.EffectiveLongitude, Latitude: row.EffectiveLatitude},
			Provenance:     forecast.Provenance{SourceField: row.SourceField, SourceVersion: row.SourceVersion},
		})
	}
	return nil
}

func (s *seriesSet) loadSkyConditions(ctx context.Context, queries *generated.Queries) error {
	rows, err := queries.ListForecastReadSkyConditions(ctx, generated.ListForecastReadSkyConditionsParams{
		TargetRevisionIds: s.ids, Model: s.run.model, Grid: s.run.grid, ModelRun: s.modelRun(),
	})
	if err != nil {
		return fmt.Errorf("list forecast sky conditions: %w", err)
	}
	for _, row := range rows {
		series := s.at(row.TargetRevisionID)
		series.SkyConditions = append(series.SkyConditions, forecast.SkyCondition{
			Model:          s.run.model,
			Grid:           s.run.grid,
			ModelRun:       s.run.modelRun,
			ValidInstant:   fromReadInstant(row.ValidInstant),
			Code:           row.Code,
			RequestedPoint: series.RequestedPoint,
			EffectivePoint: forecast.Point{Longitude: row.EffectiveLongitude, Latitude: row.EffectiveLatitude},
			Provenance:     forecast.Provenance{SourceField: row.SourceField, SourceVersion: row.SourceVersion},
		})
	}
	return nil
}

func (s *seriesSet) loadAbsences(ctx context.Context, queries *generated.Queries) error {
	rows, err := queries.ListForecastReadAbsences(ctx, generated.ListForecastReadAbsencesParams{
		TargetRevisionIds: s.ids, Model: s.run.model, Grid: s.run.grid, ModelRun: s.modelRun(),
	})
	if err != nil {
		return fmt.Errorf("list forecast absences: %w", err)
	}
	for _, row := range rows {
		series := s.at(row.TargetRevisionID)
		series.Absences = append(series.Absences, forecast.NumericAbsence{
			Cause:          forecast.AbsenceCause(row.Cause),
			SourceField:    row.SourceField,
			RequestedPoint: series.RequestedPoint,
			ValidInstant:   fromReadInstant(row.ValidInstant),
			Detail:         row.Detail,
		})
	}
	return nil
}

func (s *seriesSet) loadSolarDays(ctx context.Context, queries *generated.Queries) error {
	revisions, dates := s.solarCoverage()
	rows, err := queries.ListForecastReadSolarDays(ctx, generated.ListForecastReadSolarDaysParams{TargetRevisionIds: revisions, CivilDates: dates})
	if err != nil {
		return fmt.Errorf("list forecast solar days: %w", err)
	}
	for _, row := range rows {
		series := s.at(row.TargetRevisionID)
		series.SolarDays = append(series.SolarDays, forecast.SolarDay{
			Point:      series.RequestedPoint,
			Date:       fromReadDate(row.CivilDate),
			Sunrise:    fromReadInstant(row.Sunrise),
			SolarNoon:  fromReadInstant(row.SolarNoon),
			Sunset:     fromReadInstant(row.Sunset),
			Duration:   time.Duration(row.DurationSeconds) * time.Second,
			Provenance: forecast.Provenance{SourceField: row.SourceField, SourceVersion: row.SourceVersion},
		})
	}
	return nil
}

func (s *seriesSet) loadSolarAbsences(ctx context.Context, queries *generated.Queries) error {
	revisions, dates := s.solarCoverage()
	rows, err := queries.ListForecastReadSolarAbsences(ctx, generated.ListForecastReadSolarAbsencesParams{TargetRevisionIds: revisions, CivilDates: dates})
	if err != nil {
		return fmt.Errorf("list forecast solar absences: %w", err)
	}
	for _, row := range rows {
		series := s.at(row.TargetRevisionID)
		series.SolarAbsences = append(series.SolarAbsences, forecast.SolarAbsence{
			Cause:  forecast.AbsenceCause(row.Cause),
			Point:  series.RequestedPoint,
			Date:   fromReadDate(row.CivilDate),
			Detail: row.Detail,
		})
	}
	return nil
}

// solarCoverage returns the (revision, civil date) pairs whose solar rows
// belong to the loaded series: the UTC days of every value, sky condition and
// instant-bearing absence, the same days ingestion requested. A revision that
// covers any day also covers the zero date holding a whole-point solar
// target_error absence.
func (s *seriesSet) solarCoverage() (revisions []int64, dates []pgtype.Date) {
	for _, series := range s.series {
		days := map[forecast.CivilDate]struct{}{}
		for _, value := range series.Values {
			days[utcCivilDate(value.ValidInstant)] = struct{}{}
		}
		for _, condition := range series.SkyConditions {
			days[utcCivilDate(condition.ValidInstant)] = struct{}{}
		}
		for _, absence := range series.Absences {
			if !absence.ValidInstant.IsZero() {
				days[utcCivilDate(absence.ValidInstant)] = struct{}{}
			}
		}
		if len(days) == 0 {
			continue
		}
		days[forecast.CivilDate{}] = struct{}{}
		for day := range days {
			revisions = append(revisions, int64(series.TargetRevision))
			dates = append(dates, toDate(day))
		}
	}
	return revisions, dates
}

func utcCivilDate(t time.Time) forecast.CivilDate {
	utc := t.UTC()
	return forecast.CivilDate{Year: utc.Year(), Month: utc.Month(), Day: utc.Day()}
}
