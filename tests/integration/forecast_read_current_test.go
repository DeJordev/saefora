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

// readCurrentUnmixed reads the current snapshot of revisions reads times
// and fails on a read error or on a snapshot that mixes runs.
func readCurrentUnmixed(ctx context.Context, f *readFixture, reads int, revisions ...forecast.TargetRevisionID) error {
	for range reads {
		snapshot, err := f.reader.ReadCurrent(ctx, f.model, readGrid, revisions)
		if err != nil {
			return err
		}
		for _, series := range snapshot.Series {
			for _, value := range series.Values {
				if !series.ModelRun.Equal(snapshot.ModelRun) || !value.ModelRun.Equal(snapshot.ModelRun) {
					return errors.New("snapshot mixes runs")
				}
			}
		}
	}
	return nil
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
			if err := readCurrentUnmixed(ctx, f, 25, first, second); err != nil {
				errs <- err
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
