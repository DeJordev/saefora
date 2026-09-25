//go:build integration

package integration_test

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DeJordev/saefora/internal/forecast"
	forecastpostgres "github.com/DeJordev/saefora/internal/forecast/postgres"
	"github.com/DeJordev/saefora/internal/hiking"
	"github.com/DeJordev/saefora/internal/hiking/targeteval"
)

func TestHikingMonitoredEvaluationReadsThreeRevisionsFromPostgres(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	pool, ids, now := setupHikingRun(t, ctx)
	request := hiking.Request{Duration: 1, Points: []hiking.PointRequest{
		{Source: hiking.SourceTargetRevision, TargetRevision: hiking.TargetRevisionID(ids[1])},
		{Source: hiking.SourceTargetRevision, TargetRevision: hiking.TargetRevisionID(ids[0])},
		{Source: hiking.SourceTargetRevision, TargetRevision: hiking.TargetRevisionID(ids[2])},
	}}
	result, err := targeteval.Evaluate(ctx, request, forecastpostgres.NewSeriesReader(pool), func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Points) != 3 || result.Points[0].Reference.TargetRevision != hiking.TargetRevisionID(ids[1]) || len(result.Windows) != 1 || result.Windows[0].Category != hiking.CategoryUnfavorable {
		t.Fatalf("unexpected result: %+v", result)
	}
	if !hasHikingAbsence(result.Windows[0], hiking.CauseAttemptFailed) {
		t.Fatalf("partial revision absence missing: %+v", result.Windows[0])
	}
}

func setupHikingRun(t *testing.T, ctx context.Context) (*pgxpool.Pool, []forecast.TargetRevisionID, time.Time) {
	t.Helper()
	pool, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)

	previous := promotedRunID(t, ctx, pool)
	run := time.Date(2099, 1, 1, 0, 0, 0, 0, time.UTC)
	now := run.Add(10 * time.Hour)
	points := []forecast.Point{{Latitude: 42.781, Longitude: -8.781}, {Latitude: 42.782, Longitude: -8.782}, {Latitude: 42.783, Longitude: -8.783}}
	assertHikingFixtureIsUnused(t, ctx, pool, run, points)
	ids := make([]forecast.TargetRevisionID, 0, len(points))
	var runID forecast.RunID
	t.Cleanup(func() { cleanupHikingRun(t, pool, previous, runID, ids, points) })
	registerHikingPoints(t, ctx, pool, points, &ids)
	seedHikingValues(t, ctx, pool, run, now, ids, points)
	promoteHikingRun(t, ctx, pool, run, ids, &runID)
	return pool, ids, now
}

func assertHikingFixtureIsUnused(t *testing.T, ctx context.Context, pool *pgxpool.Pool, run time.Time, points []forecast.Point) {
	t.Helper()
	var count int
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM forecast_runs WHERE model='WRF' AND grid='1km' AND model_run=$1`, run).Scan(&count); err != nil || count != 0 {
		t.Fatalf("fixture run is unavailable: count=%d error=%v", count, err)
	}
	for _, point := range points {
		if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM forecast_target_revisions WHERE latitude=$1 AND longitude=$2`, point.Latitude, point.Longitude).Scan(&count); err != nil || count != 0 {
			t.Fatalf("fixture point is unavailable: count=%d error=%v", count, err)
		}
	}
}

func registerHikingPoints(t *testing.T, ctx context.Context, pool *pgxpool.Pool, points []forecast.Point, ids *[]forecast.TargetRevisionID) {
	t.Helper()
	registrations := forecastpostgres.NewTargetRegistry(pool)
	for i, point := range points {
		ref, err := registrations.Register(ctx, "hiking-test", t.Name()+string(rune('a'+i)), point)
		if err != nil {
			t.Fatal(err)
		}
		*ids = append(*ids, ref.Revision)
	}
}

func seedHikingValues(t *testing.T, ctx context.Context, pool *pgxpool.Pool, run, now time.Time, ids []forecast.TargetRevisionID, points []forecast.Point) {
	t.Helper()
	values := forecastpostgres.NewValueStore(pool)
	for i, revision := range ids[:2] {
		for _, item := range []struct {
			variable forecast.CanonicalVariable
			instant  time.Time
			unit     forecast.Unit
			value    float64
		}{
			{forecast.VariableAirTemperature, now, forecast.UnitDegreesCelsius, 12},
			{forecast.VariableAirTemperature, now.Add(time.Hour), forecast.UnitDegreesCelsius, 12},
			{forecast.VariableWindSpeed, now, forecast.UnitMetresPerSecond, 2},
			{forecast.VariableWindSpeed, now.Add(time.Hour), forecast.UnitMetresPerSecond, 2},
			{forecast.VariableHourlyPrecipitation, now.Add(time.Hour), forecast.UnitMillimetres, float64(i) * 3},
		} {
			_, err := values.StoreValue(ctx, revision, forecast.NumericValue{Model: "WRF", Grid: "1km", ModelRun: run,
				ValidInstant: item.instant, Variable: item.variable, Unit: item.unit, Value: item.value,
				RequestedPoint: points[i], EffectivePoint: points[i], Provenance: forecast.Provenance{SourceField: string(item.variable), SourceVersion: "v5"}})
			if err != nil {
				t.Fatal(err)
			}
		}
	}
}

func promoteHikingRun(t *testing.T, ctx context.Context, pool *pgxpool.Pool, run time.Time, ids []forecast.TargetRevisionID, runID *forecast.RunID) {
	t.Helper()
	runs := forecastpostgres.NewRunStore(pool)
	passID, storedRunID, err := runs.BeginPass(ctx, "WRF", "1km", run, ids)
	if err != nil {
		t.Fatal(err)
	}
	*runID = storedRunID
	for i, revision := range ids {
		if err := runs.RecordAttempt(ctx, passID, revision, i != 2); err != nil {
			t.Fatal(err)
		}
	}
	if promoted, err := runs.PromotePass(ctx, passID); err != nil || !promoted {
		t.Fatalf("promotion=%v error=%v", promoted, err)
	}
}

func promotedRunID(t *testing.T, ctx context.Context, pool *pgxpool.Pool) *int64 {
	t.Helper()
	var id int64
	err := pool.QueryRow(ctx, `SELECT current_run_id FROM forecast_promoted_runs WHERE model='WRF' AND grid='1km'`).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	return &id
}

func cleanupHikingRun(t *testing.T, pool *pgxpool.Pool, previous *int64, runID forecast.RunID, ids []forecast.TargetRevisionID, points []forecast.Point) {
	t.Helper()
	if runID != 0 {
		if previous == nil {
			mustExec(t, pool, `DELETE FROM forecast_promoted_runs WHERE model='WRF' AND grid='1km' AND current_run_id=$1`, int64(runID))
		} else {
			mustExec(t, pool, `UPDATE forecast_promoted_runs SET current_run_id=$1 WHERE model='WRF' AND grid='1km' AND current_run_id=$2`, *previous, int64(runID))
		}
		mustExec(t, pool, `DELETE FROM forecast_sync_pass_targets WHERE pass_id IN (SELECT id FROM forecast_sync_passes WHERE run_id=$1)`, int64(runID))
		mustExec(t, pool, `DELETE FROM forecast_sync_passes WHERE run_id=$1`, int64(runID))
		mustExec(t, pool, `DELETE FROM forecast_runs WHERE id=$1`, int64(runID))
	}
	for i, id := range ids {
		for _, table := range []string{"forecast_values", "forecast_value_absences", "forecast_solar_days", "forecast_solar_absences"} {
			mustExec(t, pool, `DELETE FROM `+table+` WHERE target_revision_id=$1`, int64(id))
		}
		mustExec(t, pool, `DELETE FROM forecast_target_references WHERE target_revision_id=$1`, int64(id))
		mustExec(t, pool, `DELETE FROM forecast_target_revisions WHERE latitude=$1 AND longitude=$2`, points[i].Latitude, points[i].Longitude)
	}
}

func hasHikingAbsence(window hiking.Window, cause hiking.AbsenceCause) bool {
	for _, indicator := range window.Indicators {
		for _, absence := range indicator.Absences {
			if absence.Cause == cause {
				return true
			}
		}
	}
	return false
}
