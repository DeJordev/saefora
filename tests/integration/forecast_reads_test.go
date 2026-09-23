//go:build integration

package integration_test

import (
	"context"
	"errors"
	"os"
	"sync"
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

func TestForecastReadCurrentReturnsPromotedPartialRunWithoutFallback(t *testing.T) {
	f := newReadFixture(t, 42.301)
	revision := f.revision()

	f.temperature(revision, readRunOld, readHour1, 10)
	f.temperature(revision, readRunOld, readHour2, 11)
	f.promote(readRunOld, map[forecast.TargetRevisionID]bool{revision: true})

	fresh := f.temperature(revision, readRunNew, readHour1, 20)
	gap := f.absence(revision, readRunNew, forecast.NumericAbsence{
		Cause: forecast.CauseSourceAbsent, SourceField: "temperature", ValidInstant: readHour2,
	})
	f.promote(readRunNew, map[forecast.TargetRevisionID]bool{revision: true})

	snapshot := f.readCurrent(revision)

	if snapshot.Model != f.model || snapshot.Grid != readGrid || !snapshot.ModelRun.Equal(readRunNew) || len(snapshot.Series) != 1 {
		t.Fatalf("snapshot = %+v, want one series of run %s", snapshot, readRunNew)
	}
	series := snapshot.Series[0]
	assertSeriesIdentity(t, series, revision, f.model, readRunNew, reads.CoverageAttempted)
	if series.RequestedPoint != f.point(revision) {
		t.Fatalf("requested point = %+v, want %+v", series.RequestedPoint, f.point(revision))
	}
	assertValues(t, series.Values, fresh)
	assertAbsences(t, series.Absences, gap)
}

func TestForecastReadCurrentReportsCoveragePerRevision(t *testing.T) {
	f := newReadFixture(t, 42.311)
	succeeded, failed, late := f.revision(), f.revision(), f.revision()

	good := f.temperature(succeeded, readRunNew, readHour1, 15)
	beforeFailure := f.temperature(failed, readRunNew, readHour1, 16)
	f.promote(readRunNew, map[forecast.TargetRevisionID]bool{succeeded: true, failed: false})

	snapshot := f.readCurrent(late, succeeded, failed)

	if len(snapshot.Series) != 3 {
		t.Fatalf("series = %+v, want three", snapshot.Series)
	}
	byRevision := map[forecast.TargetRevisionID]reads.Series{}
	for i, series := range snapshot.Series {
		if i > 0 && snapshot.Series[i-1].TargetRevision >= series.TargetRevision {
			t.Fatalf("series not ordered by revision: %+v", snapshot.Series)
		}
		byRevision[series.TargetRevision] = series
	}
	assertSeriesIdentity(t, byRevision[succeeded], succeeded, f.model, readRunNew, reads.CoverageAttempted)
	assertValues(t, byRevision[succeeded].Values, good)
	assertSeriesIdentity(t, byRevision[failed], failed, f.model, readRunNew, reads.CoverageAttemptFailed)
	assertValues(t, byRevision[failed].Values, beforeFailure)
	assertSeriesIdentity(t, byRevision[late], late, f.model, readRunNew, reads.CoverageNotAttempted)
	assertValues(t, byRevision[late].Values)
	assertAbsences(t, byRevision[late].Absences)
}

func TestForecastReadCurrentTreatsPendingAttemptAsNotAttempted(t *testing.T) {
	f := newReadFixture(t, 42.321)
	first, joined := f.revision(), f.revision()
	f.promote(readRunNew, map[forecast.TargetRevisionID]bool{first: true})
	// A repeated sync of the same run snapshots a newly active revision and
	// has not attempted it yet.
	f.pass(readRunNew, []forecast.TargetRevisionID{first, joined}, map[forecast.TargetRevisionID]bool{first: true})

	snapshot := f.readCurrent(joined)

	assertSeriesIdentity(t, snapshot.Series[0], joined, f.model, readRunNew, reads.CoverageNotAttempted)
}

func TestForecastReadCurrentIsolatesOtherModelsAndRevisions(t *testing.T) {
	f := newReadFixture(t, 42.331)
	target, neighbour := f.revision(), f.revision()

	own := f.temperature(target, readRunNew, readHour1, 12)
	f.temperature(neighbour, readRunNew, readHour1, 99)
	otherModel := own
	otherModel.Model, otherModel.Value = f.model+"-other", 98
	f.storeValue(target, otherModel)
	otherGrid := own
	otherGrid.Grid, otherGrid.Value = "4km", 97
	f.storeValue(target, otherGrid)
	t.Cleanup(func() { mustExec(t, f.pool, `DELETE FROM forecast_values WHERE model = $1`, otherModel.Model) })
	f.promote(readRunNew, map[forecast.TargetRevisionID]bool{target: true, neighbour: true})

	snapshot := f.readCurrent(target)

	assertValues(t, snapshot.Series[0].Values, own)
}

func TestForecastReadCurrentRejectsUnknownRevisionAndMissingPromotion(t *testing.T) {
	f := newReadFixture(t, 42.341)
	known := f.revision()

	_, err := f.reader.ReadCurrent(context.Background(), f.model, readGrid, []forecast.TargetRevisionID{known})
	if !errors.Is(err, reads.ErrNoPromotedRun) {
		t.Fatalf("error before promotion = %v, want ErrNoPromotedRun", err)
	}

	f.promote(readRunNew, map[forecast.TargetRevisionID]bool{known: true})
	_, err = f.reader.ReadCurrent(context.Background(), f.model, readGrid, []forecast.TargetRevisionID{known, known + 1_000_000_000})
	if !errors.Is(err, reads.ErrUnknownTargetRevision) {
		t.Fatalf("error for unknown revision = %v, want ErrUnknownTargetRevision", err)
	}
}

func TestForecastReadCurrentRejectsInvalidInputBeforeDatabaseIO(t *testing.T) {
	// A reader over a closed pool proves validation runs before any query.
	pool, err := pgxpool.New(context.Background(), os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatalf("configure database pool: %v", err)
	}
	pool.Close()
	reader := forecastpostgres.NewSeriesReader(pool)

	_, err = reader.ReadCurrent(context.Background(), "WRF", readGrid, nil)
	var validation reads.ReadValidationError
	if !errors.As(err, &validation) {
		t.Fatalf("error = %v, want ReadValidationError", err)
	}
}

func TestForecastReadCurrentNeverMixesRunsDuringPromotion(t *testing.T) {
	f := newReadFixture(t, 42.361)
	first, second := f.revision(), f.revision()
	for _, revision := range []forecast.TargetRevisionID{first, second} {
		f.temperature(revision, readRunOld, readHour1, 1)
		f.temperature(revision, readRunNew, readHour1, 2)
	}
	f.promote(readRunOld, map[forecast.TargetRevisionID]bool{first: true, second: true})

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	var wg sync.WaitGroup
	errs := make(chan error, 4)
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 25 {
				snapshot, err := f.reader.ReadCurrent(ctx, f.model, readGrid, []forecast.TargetRevisionID{first, second})
				if err != nil {
					errs <- err
					return
				}
				for _, series := range snapshot.Series {
					for _, value := range series.Values {
						if !series.ModelRun.Equal(snapshot.ModelRun) || !value.ModelRun.Equal(snapshot.ModelRun) {
							errs <- errors.New("snapshot mixes runs")
							return
						}
					}
				}
			}
		}()
	}
	f.promote(readRunNew, map[forecast.TargetRevisionID]bool{first: true, second: true})
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatal(err)
	}
	if snapshot := f.readCurrent(first, second); !snapshot.ModelRun.Equal(readRunNew) {
		t.Fatalf("run after promotion = %s, want %s", snapshot.ModelRun, readRunNew)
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

func TestForecastReadExactPreservesProvenanceAbsencesAndSolar(t *testing.T) {
	f := newReadFixture(t, 42.371)
	revision := f.revision()
	lateEvening := time.Date(2026, 9, 21, 23, 0, 0, 0, time.UTC)
	midnight := time.Date(2026, 9, 22, 0, 0, 0, 0, time.UTC)

	shifted := forecast.NumericValue{
		Model: f.model, Grid: readGrid, ModelRun: readRunNew, ValidInstant: lateEvening,
		Variable: forecast.VariableWindSpeed, Unit: forecast.UnitMetresPerSecond, Value: 4.5,
		RequestedPoint: f.point(revision), EffectivePoint: forecast.Point{Latitude: 42.4, Longitude: -8.95},
		Provenance: forecast.Provenance{SourceField: "wind", SourceVersion: "v5"},
	}
	f.storeValue(revision, shifted)
	onPoint := f.temperature(revision, readRunNew, midnight, 13)
	sky := forecast.SkyCondition{
		Model: f.model, Grid: readGrid, ModelRun: readRunNew, ValidInstant: midnight, Code: "103",
		RequestedPoint: f.point(revision), EffectivePoint: shifted.EffectivePoint,
		Provenance: forecast.Provenance{SourceField: "sky_state", SourceVersion: "v5"},
	}
	if _, err := f.values.StoreSkyCondition(context.Background(), revision, sky); err != nil {
		t.Fatalf("store sky condition: %v", err)
	}
	wholePoint := f.absence(revision, readRunNew, forecast.NumericAbsence{Cause: forecast.CauseTargetError, Detail: "out_of_domain"})
	missing := f.absence(revision, readRunNew, forecast.NumericAbsence{Cause: forecast.CauseSourceAbsent, SourceField: "snow_level", ValidInstant: lateEvening})
	rejected := f.absence(revision, readRunNew, forecast.NumericAbsence{Cause: forecast.CauseNormalizationRejected, SourceField: "wind", ValidInstant: midnight, Detail: "non_finite"})
	unprocessed := f.absence(revision, readRunNew, forecast.NumericAbsence{Cause: forecast.CauseUnprocessed, SourceField: "relative_humidity", ValidInstant: midnight})
	f.absence(revision, time.Time{}, forecast.NumericAbsence{Cause: forecast.CauseTargetError, Detail: "run_less"})

	sunday := f.solarDay(revision, forecast.CivilDate{Year: 2026, Month: time.September, Day: 21})
	solarWholePoint := f.solarAbsence(revision, forecast.SolarAbsence{Cause: forecast.CauseTargetError, Detail: "out_of_domain"})
	solarMissing := f.solarAbsence(revision, forecast.SolarAbsence{Cause: forecast.CauseSourceAbsent, Date: forecast.CivilDate{Year: 2026, Month: time.September, Day: 22}})
	f.solarDay(revision, forecast.CivilDate{Year: 2026, Month: time.September, Day: 23})
	f.promote(readRunNew, map[forecast.TargetRevisionID]bool{revision: true})

	series := f.readExact(readRunNew, revision)

	assertSeriesIdentity(t, series, revision, f.model, readRunNew, reads.CoverageAttempted)
	assertValues(t, series.Values, shifted, onPoint)
	if len(series.SkyConditions) != 1 || series.SkyConditions[0].Code != sky.Code ||
		series.SkyConditions[0].EffectivePoint != sky.EffectivePoint || series.SkyConditions[0].RequestedPoint != sky.RequestedPoint ||
		series.SkyConditions[0].Provenance != sky.Provenance || !series.SkyConditions[0].ValidInstant.Equal(midnight) {
		t.Fatalf("sky conditions = %+v, want %+v", series.SkyConditions, sky)
	}
	assertAbsences(t, series.Absences, wholePoint, missing, unprocessed, rejected)
	assertSolarDays(t, series.SolarDays, sunday)
	if len(series.SolarAbsences) != 2 || series.SolarAbsences[0] != solarWholePoint || series.SolarAbsences[1] != solarMissing {
		t.Fatalf("solar absences = %+v, want %+v and %+v", series.SolarAbsences, solarWholePoint, solarMissing)
	}
}

func TestForecastReadExactReturnsEarlierPromotedRun(t *testing.T) {
	f := newReadFixture(t, 42.381)
	revision := f.revision()
	earlier := f.temperature(revision, readRunOld, readHour1, 8)
	f.promote(readRunOld, map[forecast.TargetRevisionID]bool{revision: true})
	f.temperature(revision, readRunNew, readHour1, 9)
	f.promote(readRunNew, map[forecast.TargetRevisionID]bool{revision: true})

	series := f.readExact(readRunOld, revision)

	assertSeriesIdentity(t, series, revision, f.model, readRunOld, reads.CoverageAttempted)
	assertValues(t, series.Values, earlier)
}

func TestForecastReadExactRejectsRunsThatNeverMetPromotion(t *testing.T) {
	f := newReadFixture(t, 42.391)
	revision, other := f.revision(), f.revision()
	incomplete := time.Date(2026, 9, 19, 0, 0, 0, 0, time.UTC)
	observedOnly := time.Date(2026, 9, 22, 0, 0, 0, 0, time.UTC)
	f.temperature(revision, incomplete, readHour1, 5)
	f.temperature(revision, observedOnly, readHour1, 6)

	assertExactError(t, f, readRunNew, revision, reads.ErrRunNotFound) // nothing promoted yet

	f.promote(readRunNew, map[forecast.TargetRevisionID]bool{revision: true})
	if f.pass(incomplete, []forecast.TargetRevisionID{revision, other}, map[forecast.TargetRevisionID]bool{revision: true}) {
		t.Fatal("an older pass with a pending attempt must not promote")
	}
	if _, _, err := f.runs.ObserveRun(context.Background(), f.model, readGrid, observedOnly); err != nil {
		t.Fatalf("observe run: %v", err)
	}

	assertExactError(t, f, incomplete, revision, reads.ErrRunNotFound)
	assertExactError(t, f, observedOnly, revision, reads.ErrRunNotFound)
	assertExactError(t, f, readRunOld, revision, reads.ErrRunNotFound) // unknown run
	assertExactError(t, f, readRunNew, revision+1_000_000_000, reads.ErrUnknownTargetRevision)
}

func TestForecastReadExactRejectsInvalidInputBeforeDatabaseIO(t *testing.T) {
	pool, err := pgxpool.New(context.Background(), os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatalf("configure database pool: %v", err)
	}
	pool.Close()
	reader := forecastpostgres.NewSeriesReader(pool)

	_, err = reader.ReadExact(context.Background(), "WRF", readGrid, time.Time{}, 1)
	var validation reads.ReadValidationError
	if !errors.As(err, &validation) {
		t.Fatalf("error = %v, want ReadValidationError", err)
	}
}

func assertExactError(t *testing.T, f *readFixture, run time.Time, revision forecast.TargetRevisionID, want error) {
	t.Helper()
	if _, err := f.reader.ReadExact(context.Background(), f.model, readGrid, run, revision); !errors.Is(err, want) {
		t.Fatalf("read exact %s rev %d error = %v, want %v", run, revision, err, want)
	}
}
