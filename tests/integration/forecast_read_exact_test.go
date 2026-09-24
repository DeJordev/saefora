//go:build integration

package integration_test

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DeJordev/saefora/internal/forecast"
	forecastpostgres "github.com/DeJordev/saefora/internal/forecast/postgres"
	"github.com/DeJordev/saefora/internal/forecast/reads"
)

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
	assertSingleSkyCondition(t, series.SkyConditions, sky)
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
	if _, _, err := observeRun(context.Background(), f.pool, f.model, readGrid, observedOnly); err != nil {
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

// assertSingleSkyCondition requires got to hold only want, compared field
// by field with its valid instant as an instant.
func assertSingleSkyCondition(t *testing.T, got []forecast.SkyCondition, want forecast.SkyCondition) {
	t.Helper()
	if len(got) != 1 || got[0].Code != want.Code ||
		got[0].EffectivePoint != want.EffectivePoint || got[0].RequestedPoint != want.RequestedPoint ||
		got[0].Provenance != want.Provenance || !got[0].ValidInstant.Equal(want.ValidInstant) {
		t.Fatalf("sky conditions = %+v, want %+v", got, want)
	}
}
