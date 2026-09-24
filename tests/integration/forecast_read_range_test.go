//go:build integration

package integration_test

import (
	"context"
	"errors"
	"os"
	"reflect"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DeJordev/saefora/internal/forecast"
	forecastpostgres "github.com/DeJordev/saefora/internal/forecast/postgres"
	"github.com/DeJordev/saefora/internal/forecast/reads"
)

// rangeRun returns the n-th run of a twice-daily cycle starting on
// 2026-09-16 00:00Z.
func rangeRun(n int) time.Time {
	return time.Date(2026, 9, 16, 0, 0, 0, 0, time.UTC).Add(time.Duration(n) * 12 * time.Hour)
}

// archiveRun stores values for revision and for a neighbour at the same
// valid instants in every run, so rows of different runs tie on instants.
func (f *readFixture) archiveRun(run time.Time, revision, neighbour forecast.TargetRevisionID, value float64) {
	f.t.Helper()
	f.temperature(revision, run, readHour1, value)
	f.temperature(revision, run, readHour2, value+0.5)
	f.temperature(neighbour, run, readHour1, value+100)
}

func TestForecastReadRangePagesEligibleRunsNewestFirst(t *testing.T) {
	f := newReadFixture(t, 42.401)
	revision, neighbour := f.revision(), f.revision()
	for n := 0; n <= 5; n++ {
		f.archiveRun(rangeRun(n), revision, neighbour, float64(n))
		f.promote(rangeRun(n), map[forecast.TargetRevisionID]bool{revision: true, neighbour: true})
	}
	f.solarDay(revision, forecast.CivilDate{Year: 2026, Month: time.September, Day: 21})
	f.absence(revision, rangeRun(3), forecast.NumericAbsence{Cause: forecast.CauseSourceAbsent, SourceField: "snow_level", ValidInstant: readHour2})
	f.absence(revision, rangeRun(3), forecast.NumericAbsence{Cause: forecast.CauseTargetError, Detail: "out_of_domain"})
	f.absence(revision, rangeRun(3), forecast.NumericAbsence{Cause: forecast.CauseNormalizationRejected, SourceField: "wind", ValidInstant: readHour1, Detail: "non_finite"})
	f.absence(revision, rangeRun(3), forecast.NumericAbsence{Cause: forecast.CauseUnprocessed, SourceField: "relative_humidity", ValidInstant: readHour2})
	shiftedPoint := forecast.Point{Latitude: 42.4, Longitude: -8.95}
	f.storeValue(revision, forecast.NumericValue{
		Model: f.model, Grid: readGrid, ModelRun: rangeRun(3), ValidInstant: readHour2.Add(24 * time.Hour),
		Variable: forecast.VariableWindSpeed, Unit: forecast.UnitMetresPerSecond, Value: 4.5,
		RequestedPoint: f.point(revision), EffectivePoint: shiftedPoint,
		Provenance: forecast.Provenance{SourceField: "wind", SourceVersion: "v5"},
	})
	if _, err := f.values.StoreSkyCondition(context.Background(), revision, forecast.SkyCondition{
		Model: f.model, Grid: readGrid, ModelRun: rangeRun(3), ValidInstant: readHour2,
		Code: "103", RequestedPoint: f.point(revision), EffectivePoint: shiftedPoint,
		Provenance: forecast.Provenance{SourceField: "sky_state", SourceVersion: "v5"},
	}); err != nil {
		t.Fatalf("store sky condition: %v", err)
	}
	f.solarAbsence(revision, forecast.SolarAbsence{Cause: forecast.CauseTargetError, Detail: "out_of_domain"})
	f.solarAbsence(revision, forecast.SolarAbsence{
		Cause: forecast.CauseSourceAbsent, Date: forecast.CivilDate{Year: 2026, Month: time.September, Day: 22},
	})
	want := []time.Time{rangeRun(4), rangeRun(3), rangeRun(2), rangeRun(1)}

	for _, limit := range []int{1, 2, 3, 4} {
		pages := f.readAllRange(revision, rangeRun(1), rangeRun(4), limit)

		var got []reads.Series
		for i, page := range pages {
			if len(page.Series) > limit || len(page.Series) == 0 {
				t.Fatalf("limit %d page %d holds %d runs", limit, i, len(page.Series))
			}
			got = append(got, page.Series...)
		}
		if len(got) != len(want) {
			t.Fatalf("limit %d returned %d runs, want %d", limit, len(got), len(want))
		}
		for i, series := range got {
			if !series.ModelRun.Equal(want[i]) {
				t.Fatalf("limit %d run %d = %s, want %s", limit, i, series.ModelRun, want[i])
			}
			assertSameSeries(t, series, f.readExact(want[i], revision))
		}
	}
}

func TestForecastReadRangeSkipsRunsThatNeverMetPromotion(t *testing.T) {
	f := newReadFixture(t, 42.411)
	revision, other := f.revision(), f.revision()
	incomplete, observedOnly, inProgress := rangeRun(1), rangeRun(2), rangeRun(4)
	for _, run := range []time.Time{rangeRun(0), incomplete, observedOnly, rangeRun(3), inProgress} {
		f.temperature(revision, run, readHour1, 1)
	}
	f.promote(rangeRun(0), map[forecast.TargetRevisionID]bool{revision: true})
	f.promote(rangeRun(3), map[forecast.TargetRevisionID]bool{revision: true})
	for _, pending := range []time.Time{incomplete, inProgress} {
		if f.pass(pending, []forecast.TargetRevisionID{revision, other}, map[forecast.TargetRevisionID]bool{revision: true}) {
			t.Fatalf("a pass with a pending attempt for run %s must not promote", pending)
		}
	}
	if _, _, err := observeRun(context.Background(), f.pool, f.model, readGrid, observedOnly); err != nil {
		t.Fatalf("observe run: %v", err)
	}

	page := f.readRange(revision, rangeRun(0), rangeRun(9), reads.MaxRunPageSize, "")

	assertRangeRuns(t, page, rangeRun(3), rangeRun(0))
	if page.Next != "" {
		t.Fatalf("next = %q, want no further page", page.Next)
	}
	for _, rejected := range []time.Time{incomplete, observedOnly, inProgress} {
		assertExactError(t, f, rejected, revision, reads.ErrRunNotFound)
	}
}

func TestForecastReadRangeStaysGapFreeWhileEligibilityGrows(t *testing.T) {
	f := newReadFixture(t, 42.421)
	revision, other := f.revision(), f.revision()
	for _, n := range []int{0, 2, 4} {
		f.temperature(revision, rangeRun(n), readHour1, float64(n))
		f.promote(rangeRun(n), map[forecast.TargetRevisionID]bool{revision: true})
	}
	ctx := context.Background()
	f.temperature(revision, rangeRun(1), readHour1, 1)
	pendingPass, _, err := f.runs.BeginPass(ctx, f.model, readGrid, rangeRun(1), []forecast.TargetRevisionID{revision, other})
	if err != nil {
		t.Fatalf("begin pass: %v", err)
	}

	first := f.readRange(revision, rangeRun(0), rangeRun(9), 1, "")
	assertRangeRuns(t, first, rangeRun(4))

	f.temperature(revision, rangeRun(5), readHour1, 5)
	f.promote(rangeRun(5), map[forecast.TargetRevisionID]bool{revision: true})
	for _, revisionInPass := range []forecast.TargetRevisionID{revision, other} {
		if err := f.runs.RecordAttempt(ctx, pendingPass, revisionInPass, true); err != nil {
			t.Fatalf("record attempt: %v", err)
		}
	}

	rest := f.readRange(revision, rangeRun(0), rangeRun(9), reads.MaxRunPageSize, first.Next)
	assertRangeRuns(t, rest, rangeRun(2), rangeRun(1), rangeRun(0))
}

func TestForecastReadRangeReportsUnknownInputsAndEmptyRanges(t *testing.T) {
	f := newReadFixture(t, 42.431)
	revision := f.revision()
	f.temperature(revision, rangeRun(4), readHour1, 4)
	f.promote(rangeRun(4), map[forecast.TargetRevisionID]bool{revision: true})
	query := reads.RunRange{Model: f.model, Grid: readGrid, Revision: revision, From: rangeRun(0), To: rangeRun(9), Limit: 1}

	unknownRevision := query
	unknownRevision.Revision = revision + 1_000_000_000
	if _, err := f.reader.ReadRange(context.Background(), unknownRevision); !errors.Is(err, reads.ErrUnknownTargetRevision) {
		t.Fatalf("unknown revision error = %v, want ErrUnknownTargetRevision", err)
	}
	unknownModel := query
	unknownModel.Model = f.model + "-unknown"
	if _, err := f.reader.ReadRange(context.Background(), unknownModel); !errors.Is(err, reads.ErrNoPromotedRun) {
		t.Fatalf("unknown model error = %v, want ErrNoPromotedRun", err)
	}

	empty := f.readRange(revision, rangeRun(0), rangeRun(3), 1, "")
	if len(empty.Series) != 0 || empty.Next != "" {
		t.Fatalf("empty range = %+v, want no series and no next page", empty)
	}
	single := f.readRange(revision, rangeRun(4), rangeRun(4), 1, "")
	assertRangeRuns(t, single, rangeRun(4))
	if single.Next != "" {
		t.Fatalf("single-run range next = %q, want none", single.Next)
	}
}

func TestForecastReadRangeRejectsInvalidInputBeforeDatabaseIO(t *testing.T) {
	pool, err := pgxpool.New(context.Background(), os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatalf("configure database pool: %v", err)
	}
	pool.Close()
	reader := forecastpostgres.NewSeriesReader(pool)

	_, err = reader.ReadRange(context.Background(), reads.RunRange{
		Model: "WRF", Grid: readGrid, Revision: 1, From: rangeRun(1), To: rangeRun(0), Limit: 1,
	})
	var validation reads.ReadValidationError
	if !errors.As(err, &validation) {
		t.Fatalf("error = %v, want ReadValidationError", err)
	}
}

func (f *readFixture) readRange(revision forecast.TargetRevisionID, from, to time.Time, limit int, after reads.RunCursor) reads.RunPage {
	f.t.Helper()
	page, err := f.reader.ReadRange(context.Background(), reads.RunRange{
		Model: f.model, Grid: readGrid, Revision: revision, From: from, To: to, Limit: limit, After: after,
	})
	if err != nil {
		f.t.Fatalf("read range: %v", err)
	}
	return page
}

// readAllRange follows Next until the range is exhausted, bounded so a
// cursor that never ends fails the test instead of hanging it.
func (f *readFixture) readAllRange(revision forecast.TargetRevisionID, from, to time.Time, limit int) []reads.RunPage {
	f.t.Helper()
	var pages []reads.RunPage
	var after reads.RunCursor
	for range 20 {
		page := f.readRange(revision, from, to, limit, after)
		pages = append(pages, page)
		if page.Next == "" {
			return pages
		}
		after = page.Next
	}
	f.t.Fatalf("range with limit %d did not end after 20 pages", limit)
	return nil
}

func assertRangeRuns(t *testing.T, page reads.RunPage, want ...time.Time) {
	t.Helper()
	if len(page.Series) != len(want) {
		t.Fatalf("page holds %d runs, want %d", len(page.Series), len(want))
	}
	for i, series := range page.Series {
		if !series.ModelRun.Equal(want[i]) {
			t.Fatalf("run %d = %s, want %s", i, series.ModelRun, want[i])
		}
	}
}

func assertSameSeries(t *testing.T, got, want reads.Series) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("range series = %+v, exact series = %+v", got, want)
	}
}
