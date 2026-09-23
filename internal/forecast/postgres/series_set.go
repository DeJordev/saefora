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

// seriesSet groups the rows of one or more runs of one model and grid into
// a Series per (run, requested revision). Each list query returns rows
// ordered by revision, run and then the Series field's documented order, so
// appending preserves that order.
type seriesSet struct {
	model     string
	grid      string
	runs      []readRun
	ids       []int64
	series    []reads.Series
	index     map[seriesKey]int
	solarDays []map[forecast.CivilDate]struct{}
}

// seriesKey identifies one Series by revision and model run in UnixNano.
type seriesKey struct {
	revision int64
	modelRun int64
}

// readRunSeries reads every requested revision's rows for each run with a
// fixed number of set-based queries, whatever the number of runs and
// revisions. Every run must belong to model/grid. Series follow the order
// of runs, then ascending revision. It returns ErrUnknownTargetRevision
// when any revision does not exist. Solar rows load last because the days
// they cover come from the rows loaded before them.
func readRunSeries(ctx context.Context, queries *generated.Queries, model, grid string, runs []readRun, revisions []forecast.TargetRevisionID) ([]reads.Series, error) {
	set := &seriesSet{model: model, grid: grid, runs: runs, ids: make([]int64, len(revisions))}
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

func (s *seriesSet) at(revision int64, modelRun pgtype.Timestamptz) *reads.Series {
	return &s.series[s.index[seriesKey{revision: revision, modelRun: modelRun.Time.UnixNano()}]]
}

func (s *seriesSet) modelRuns() []pgtype.Timestamptz {
	modelRuns := make([]pgtype.Timestamptz, len(s.runs))
	for i, run := range s.runs {
		modelRuns[i] = toTimestamptz(run.modelRun)
	}
	return modelRuns
}

func (s *seriesSet) loadRevisions(ctx context.Context, queries *generated.Queries) error {
	runIDs := make([]int64, len(s.runs))
	runsByID := make(map[int64]readRun, len(s.runs))
	for i, run := range s.runs {
		runIDs[i] = run.id
		runsByID[run.id] = run
	}
	rows, err := queries.ListForecastReadRevisions(ctx, generated.ListForecastReadRevisionsParams{RunIds: runIDs, TargetRevisionIds: s.ids})
	if err != nil {
		return fmt.Errorf("list target revisions: %w", err)
	}
	if len(rows) != len(s.ids)*len(s.runs) {
		return reads.ErrUnknownTargetRevision
	}
	s.series = make([]reads.Series, len(rows))
	s.index = make(map[seriesKey]int, len(rows))
	for i, row := range rows {
		run := runsByID[row.RunID]
		s.index[seriesKey{revision: row.ID, modelRun: run.modelRun.UnixNano()}] = i
		s.series[i] = reads.Series{
			TargetRevision: forecast.TargetRevisionID(row.ID),
			RequestedPoint: forecast.Point{Longitude: row.Longitude, Latitude: row.Latitude},
			Model:          s.model,
			Grid:           s.grid,
			ModelRun:       run.modelRun,
			Coverage:       coverageOf(row.AnySucceeded, row.AnyFailed),
		}
	}
	return nil
}

func (s *seriesSet) loadValues(ctx context.Context, queries *generated.Queries) error {
	rows, err := queries.ListForecastReadValues(ctx, generated.ListForecastReadValuesParams{
		TargetRevisionIds: s.ids, Model: s.model, Grid: s.grid, ModelRuns: s.modelRuns(),
	})
	if err != nil {
		return fmt.Errorf("list forecast values: %w", err)
	}
	for _, row := range rows {
		series := s.at(row.TargetRevisionID, row.ModelRun)
		series.Values = append(series.Values, forecast.NumericValue{
			Model:          s.model,
			Grid:           s.grid,
			ModelRun:       series.ModelRun,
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
		TargetRevisionIds: s.ids, Model: s.model, Grid: s.grid, ModelRuns: s.modelRuns(),
	})
	if err != nil {
		return fmt.Errorf("list forecast sky conditions: %w", err)
	}
	for _, row := range rows {
		series := s.at(row.TargetRevisionID, row.ModelRun)
		series.SkyConditions = append(series.SkyConditions, forecast.SkyCondition{
			Model:          s.model,
			Grid:           s.grid,
			ModelRun:       series.ModelRun,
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
		TargetRevisionIds: s.ids, Model: s.model, Grid: s.grid, ModelRuns: s.modelRuns(),
	})
	if err != nil {
		return fmt.Errorf("list forecast absences: %w", err)
	}
	for _, row := range rows {
		series := s.at(row.TargetRevisionID, row.ModelRun)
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
		date := fromReadDate(row.CivilDate)
		for _, series := range s.coveringSolarDate(row.TargetRevisionID, date) {
			series.SolarDays = append(series.SolarDays, forecast.SolarDay{
				Point:      series.RequestedPoint,
				Date:       date,
				Sunrise:    fromReadInstant(row.Sunrise),
				SolarNoon:  fromReadInstant(row.SolarNoon),
				Sunset:     fromReadInstant(row.Sunset),
				Duration:   time.Duration(row.DurationSeconds) * time.Second,
				Provenance: forecast.Provenance{SourceField: row.SourceField, SourceVersion: row.SourceVersion},
			})
		}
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
		date := fromReadDate(row.CivilDate)
		for _, series := range s.coveringSolarDate(row.TargetRevisionID, date) {
			series.SolarAbsences = append(series.SolarAbsences, forecast.SolarAbsence{
				Cause:  forecast.AbsenceCause(row.Cause),
				Point:  series.RequestedPoint,
				Date:   date,
				Detail: row.Detail,
			})
		}
	}
	return nil
}

// coveringSolarDate returns the series of revision whose solar coverage
// includes date. Solar rows belong to a revision, not to a run, so one row
// can belong to several runs' series.
func (s *seriesSet) coveringSolarDate(revision int64, date forecast.CivilDate) []*reads.Series {
	var covering []*reads.Series
	for i := range s.series {
		if int64(s.series[i].TargetRevision) != revision {
			continue
		}
		if _, covered := s.solarDays[i][date]; covered {
			covering = append(covering, &s.series[i])
		}
	}
	return covering
}

// solarCoverage records, per series, the civil dates whose solar rows belong
// to it: the UTC days of every value, sky condition and instant-bearing
// absence, the same days ingestion requested. A series that covers any day
// also covers the zero date holding a whole-point solar target_error
// absence. It returns the distinct (revision, civil date) pairs to query.
func (s *seriesSet) solarCoverage() (revisions []int64, dates []pgtype.Date) {
	type pair struct {
		revision int64
		date     forecast.CivilDate
	}
	s.solarDays = make([]map[forecast.CivilDate]struct{}, len(s.series))
	queried := map[pair]struct{}{}
	for i, series := range s.series {
		days := seriesDays(series)
		s.solarDays[i] = days
		for day := range days {
			key := pair{revision: int64(series.TargetRevision), date: day}
			if _, seen := queried[key]; seen {
				continue
			}
			queried[key] = struct{}{}
			revisions = append(revisions, key.revision)
			dates = append(dates, toDate(day))
		}
	}
	return revisions, dates
}

// seriesDays returns the UTC days a series' instants cover, plus the zero
// date when it covers any.
func seriesDays(series reads.Series) map[forecast.CivilDate]struct{} {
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
	if len(days) > 0 {
		days[forecast.CivilDate{}] = struct{}{}
	}
	return days
}

func utcCivilDate(t time.Time) forecast.CivilDate {
	utc := t.UTC()
	return forecast.CivilDate{Year: utc.Year(), Month: utc.Month(), Day: utc.Day()}
}
