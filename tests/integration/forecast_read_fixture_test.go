//go:build integration

package integration_test

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DeJordev/saefora/internal/forecast"
	forecastpostgres "github.com/DeJordev/saefora/internal/forecast/postgres"
	"github.com/DeJordev/saefora/internal/forecast/reads"
)

const readGrid = "1km"

var (
	readRunOld = time.Date(2026, 9, 20, 0, 0, 0, 0, time.UTC)
	readRunNew = time.Date(2026, 9, 21, 0, 0, 0, 0, time.UTC)
	readHour1  = time.Date(2026, 9, 21, 12, 0, 0, 0, time.UTC)
	readHour2  = time.Date(2026, 9, 21, 13, 0, 0, 0, time.UTC)
)

// readFixture seeds the archive through the production stores for one test.
// Its model name is unique to the test, so run pointers never collide, and
// one cleanup removes every row it created in dependency order.
type readFixture struct {
	t         *testing.T
	pool      *pgxpool.Pool
	values    *forecastpostgres.ValueStore
	runs      *forecastpostgres.RunStore
	registry  *forecastpostgres.TargetRegistry
	reader    *forecastpostgres.SeriesReader
	model     string
	latitude  float64
	revisions []forecast.TargetRevisionID
	points    []forecast.Point
}

func newReadFixture(t *testing.T, latitude float64) *readFixture {
	t.Helper()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatalf("configure database pool: %v", err)
	}
	t.Cleanup(pool.Close)

	f := &readFixture{
		t:        t,
		pool:     pool,
		values:   forecastpostgres.NewValueStore(pool),
		runs:     forecastpostgres.NewRunStore(pool),
		registry: forecastpostgres.NewTargetRegistry(pool),
		reader:   forecastpostgres.NewSeriesReader(pool),
		model:    "read-test-" + t.Name(),
		latitude: latitude,
	}
	t.Cleanup(f.cleanup)
	return f
}

func (f *readFixture) cleanup() {
	t, pool := f.t, f.pool
	mustExec(t, pool, `DELETE FROM forecast_sync_pass_targets WHERE pass_id IN (
		SELECT sp.id FROM forecast_sync_passes sp JOIN forecast_runs r ON r.id = sp.run_id WHERE r.model = $1)`, f.model)
	mustExec(t, pool, `DELETE FROM forecast_sync_passes WHERE run_id IN (SELECT id FROM forecast_runs WHERE model = $1)`, f.model)
	mustExec(t, pool, `DELETE FROM forecast_observed_runs WHERE model = $1`, f.model)
	mustExec(t, pool, `DELETE FROM forecast_promoted_runs WHERE model = $1`, f.model)
	mustExec(t, pool, `DELETE FROM forecast_runs WHERE model = $1`, f.model)
	for i, revision := range f.revisions {
		for _, table := range []string{"forecast_values", "forecast_sky_conditions", "forecast_value_absences", "forecast_solar_days", "forecast_solar_absences"} {
			mustExec(t, pool, `DELETE FROM `+table+` WHERE target_revision_id = $1`, int64(revision))
		}
		mustExec(t, pool, `DELETE FROM forecast_target_references WHERE target_revision_id = $1`, int64(revision))
		mustExec(t, pool, `DELETE FROM forecast_target_revisions WHERE latitude = $1 AND longitude = $2`,
			f.points[i].Latitude, f.points[i].Longitude)
	}
}

// revision registers a target at a coordinate unique to the fixture.
func (f *readFixture) revision() forecast.TargetRevisionID {
	f.t.Helper()
	n := len(f.revisions)
	point := forecast.Point{Latitude: f.latitude + float64(n)*0.001, Longitude: -8.9}
	ref, err := f.registry.Register(context.Background(), "forecast-read-test", f.model+"-"+string(rune('a'+n)), point)
	if err != nil {
		f.t.Fatalf("register forecast target: %v", err)
	}
	f.revisions = append(f.revisions, ref.Revision)
	f.points = append(f.points, point)
	return ref.Revision
}

func (f *readFixture) point(revision forecast.TargetRevisionID) forecast.Point {
	for i, candidate := range f.revisions {
		if candidate == revision {
			return f.points[i]
		}
	}
	f.t.Fatalf("revision %d is not part of the fixture", revision)
	return forecast.Point{}
}

func (f *readFixture) temperature(revision forecast.TargetRevisionID, run, instant time.Time, value float64) forecast.NumericValue {
	f.t.Helper()
	stored := forecast.NumericValue{
		Model:          f.model,
		Grid:           readGrid,
		ModelRun:       run,
		ValidInstant:   instant,
		Variable:       forecast.VariableAirTemperature,
		Unit:           forecast.UnitDegreesCelsius,
		Value:          value,
		RequestedPoint: f.point(revision),
		EffectivePoint: f.point(revision),
		Provenance:     forecast.Provenance{SourceField: "temperature", SourceVersion: "v5"},
	}
	f.storeValue(revision, stored)
	return stored
}

func (f *readFixture) storeValue(revision forecast.TargetRevisionID, value forecast.NumericValue) {
	f.t.Helper()
	if _, err := f.values.StoreValue(context.Background(), revision, value); err != nil {
		f.t.Fatalf("store forecast value: %v", err)
	}
}

func (f *readFixture) absence(revision forecast.TargetRevisionID, run time.Time, absence forecast.NumericAbsence) forecast.NumericAbsence {
	f.t.Helper()
	absence.RequestedPoint = f.point(revision)
	if err := f.values.StoreAbsence(context.Background(), revision, f.model, readGrid, run, absence); err != nil {
		f.t.Fatalf("store forecast absence: %v", err)
	}
	return absence
}

// pass snapshots revisions against run, records each outcome in attempts
// (a revision missing from attempts stays pending) and tries to promote.
func (f *readFixture) pass(run time.Time, revisions []forecast.TargetRevisionID, attempts map[forecast.TargetRevisionID]bool) bool {
	f.t.Helper()
	ctx := context.Background()
	passID, _, err := f.runs.BeginPass(ctx, f.model, readGrid, run, revisions)
	if err != nil {
		f.t.Fatalf("begin pass: %v", err)
	}
	for revision, succeeded := range attempts {
		if err := f.runs.RecordAttempt(ctx, passID, revision, succeeded); err != nil {
			f.t.Fatalf("record attempt: %v", err)
		}
	}
	promoted, err := f.runs.PromotePass(ctx, passID)
	if err != nil {
		f.t.Fatalf("promote pass: %v", err)
	}
	return promoted
}

func (f *readFixture) promote(run time.Time, attempts map[forecast.TargetRevisionID]bool) {
	f.t.Helper()
	revisions := make([]forecast.TargetRevisionID, 0, len(attempts))
	for revision := range attempts {
		revisions = append(revisions, revision)
	}
	if !f.pass(run, revisions, attempts) {
		f.t.Fatalf("pass for run %s was not promoted", run)
	}
}

func (f *readFixture) readCurrent(revisions ...forecast.TargetRevisionID) reads.Snapshot {
	f.t.Helper()
	snapshot, err := f.reader.ReadCurrent(context.Background(), f.model, readGrid, revisions)
	if err != nil {
		f.t.Fatalf("read current: %v", err)
	}
	return snapshot
}

func assertSeriesIdentity(t *testing.T, series reads.Series, revision forecast.TargetRevisionID, model string, run time.Time, coverage reads.Coverage) {
	t.Helper()
	if series.TargetRevision != revision || series.Model != model || series.Grid != readGrid || !series.ModelRun.Equal(run) || series.Coverage != coverage {
		t.Fatalf("series identity = rev %d %s/%s/%s coverage %s, want rev %d %s/%s/%s coverage %s",
			series.TargetRevision, series.Model, series.Grid, series.ModelRun, series.Coverage,
			revision, model, readGrid, run, coverage)
	}
}

func assertValues(t *testing.T, got []forecast.NumericValue, want ...forecast.NumericValue) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("values = %+v, want %+v", got, want)
	}
	for i := range want {
		if !got[i].ModelRun.Equal(want[i].ModelRun) || !got[i].ValidInstant.Equal(want[i].ValidInstant) {
			t.Fatalf("value %d instants = %+v, want %+v", i, got[i], want[i])
		}
		gotComparable, wantComparable := got[i], want[i]
		gotComparable.ModelRun, gotComparable.ValidInstant = time.Time{}, time.Time{}
		wantComparable.ModelRun, wantComparable.ValidInstant = time.Time{}, time.Time{}
		if gotComparable != wantComparable {
			t.Fatalf("value %d = %+v, want %+v", i, got[i], want[i])
		}
	}
}

func assertAbsences(t *testing.T, got []forecast.NumericAbsence, want ...forecast.NumericAbsence) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("absences = %+v, want %+v", got, want)
	}
	for i := range want {
		if !got[i].ValidInstant.Equal(want[i].ValidInstant) || got[i].ValidInstant.IsZero() != want[i].ValidInstant.IsZero() {
			t.Fatalf("absence %d instant = %+v, want %+v", i, got[i], want[i])
		}
		gotComparable, wantComparable := got[i], want[i]
		gotComparable.ValidInstant, wantComparable.ValidInstant = time.Time{}, time.Time{}
		if gotComparable != wantComparable {
			t.Fatalf("absence %d = %+v, want %+v", i, got[i], want[i])
		}
	}
}

func (f *readFixture) readExact(run time.Time, revision forecast.TargetRevisionID) reads.Series {
	f.t.Helper()
	series, err := f.reader.ReadExact(context.Background(), f.model, readGrid, run, revision)
	if err != nil {
		f.t.Fatalf("read exact: %v", err)
	}
	return series
}

func (f *readFixture) solarDay(revision forecast.TargetRevisionID, date forecast.CivilDate) forecast.SolarDay {
	f.t.Helper()
	noon := time.Date(date.Year, date.Month, date.Day, 13, 30, 0, 0, time.UTC)
	day := forecast.SolarDay{
		Point:      f.point(revision),
		Date:       date,
		Sunrise:    noon.Add(-6 * time.Hour),
		SolarNoon:  noon,
		Sunset:     noon.Add(6 * time.Hour),
		Duration:   12 * time.Hour,
		Provenance: forecast.Provenance{SourceField: "sun", SourceVersion: "v5"},
	}
	if err := f.values.StoreSolarDay(context.Background(), revision, day); err != nil {
		f.t.Fatalf("store solar day: %v", err)
	}
	return day
}

func (f *readFixture) solarAbsence(revision forecast.TargetRevisionID, absence forecast.SolarAbsence) forecast.SolarAbsence {
	f.t.Helper()
	absence.Point = f.point(revision)
	if err := f.values.StoreSolarAbsence(context.Background(), revision, absence); err != nil {
		f.t.Fatalf("store solar absence: %v", err)
	}
	return absence
}

func assertSolarDays(t *testing.T, got []forecast.SolarDay, want ...forecast.SolarDay) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("solar days = %+v, want %+v", got, want)
	}
	for i := range want {
		if got[i].Point != want[i].Point || got[i].Date != want[i].Date || got[i].Duration != want[i].Duration ||
			got[i].Provenance != want[i].Provenance || !got[i].Sunrise.Equal(want[i].Sunrise) ||
			!got[i].SolarNoon.Equal(want[i].SolarNoon) || !got[i].Sunset.Equal(want[i].Sunset) {
			t.Fatalf("solar day %d = %+v, want %+v", i, got[i], want[i])
		}
	}
}
