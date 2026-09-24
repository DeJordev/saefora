//go:build integration

package integration_test

import (
	"context"
	"errors"
	"os"
	"runtime"
	"testing"
	"time"

	"github.com/DeJordev/saefora/internal/forecast"
	forecastpostgres "github.com/DeJordev/saefora/internal/forecast/postgres"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestForecastPointCacheDistinctCellAndRunKeysDoNotInterfere(t *testing.T) {
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatalf("configure database pool: %v", err)
	}
	defer pool.Close()
	model := "point-cache-distinct-" + t.Name()
	defer cleanupPointCacheRun(t, pool, model)
	otherModel := "point-cache-distinct-other-" + t.Name()
	defer cleanupPointCacheRun(t, pool, otherModel)
	modelRun := time.Date(2026, 9, 23, 9, 0, 0, 0, time.UTC)
	runA := observeNewRun(ctx, t, pool, "observe first run", model, "1km", modelRun)
	cellA := forecast.PointGridCell{EastingIndex: 10, NorthingIndex: 20, Center: forecast.Point{Longitude: -8.4, Latitude: 42.6}}
	cellB := forecast.PointGridCell{EastingIndex: 11, NorthingIndex: 20, Center: forecast.Point{Longitude: -8.39, Latitude: 42.6}}
	cache := forecastpostgres.NewPointCacheStore(pool)
	fillPointGeneration(ctx, t, cache, "fill first cell", completePointGeneration(model, runA, modelRun, cellA))
	fillPointGeneration(ctx, t, cache, "fill adjacent cell", completePointGeneration(model, runA, modelRun, cellB))
	otherRun := observeNewRun(ctx, t, pool, "observe independent run", otherModel, "1km", modelRun)
	fillPointGeneration(ctx, t, cache, "fill same cell under another run", completePointGeneration(otherModel, otherRun, modelRun, cellA))
	for _, key := range []struct {
		run  forecast.RunID
		cell forecast.PointGridCell
	}{{runA, cellA}, {runA, cellB}, {otherRun, cellA}} {
		if _, hit, err := cache.Get(ctx, key.run, key.cell); err != nil || !hit {
			t.Errorf("expected independent cache hit for run %d cell (%d,%d): hit=%v err=%v", key.run, key.cell.EastingIndex, key.cell.NorthingIndex, hit, err)
		}
	}
	assertPointGenerationCounts(t, pool, runA, cellA, 1, 1, 1, 1, 1, 2)
	assertPointGenerationCounts(t, pool, runA, cellB, 1, 1, 1, 1, 1, 2)
	assertPointGenerationCounts(t, pool, otherRun, cellA, 1, 1, 1, 1, 1, 2)
}

// independentPointGenerations are cached generations for the same model
// under another grid, and for another model under the same grid; neither
// may be invalidated by the first model's observed-run advance.
type independentPointGenerations struct {
	otherGridID, otherModelID     forecast.RunID
	otherGridCell, otherModelCell forecast.PointGridCell
}

func fillIndependentPointGenerations(ctx context.Context, t *testing.T, pool *pgxpool.Pool, cache *forecastpostgres.PointCacheStore, model, otherModel, grid string, modelRun time.Time) independentPointGenerations {
	t.Helper()
	independent := independentPointGenerations{
		otherGridCell:  forecast.PointGridCell{EastingIndex: 1201, NorthingIndex: 3401, Center: forecast.Point{Longitude: -8.19, Latitude: 42.71}},
		otherModelCell: forecast.PointGridCell{EastingIndex: 1202, NorthingIndex: 3402, Center: forecast.Point{Longitude: -8.18, Latitude: 42.72}},
	}
	independent.otherGridID = observeNewRun(ctx, t, pool, "observe independent grid run", model, "500m", modelRun)
	otherGridGeneration := completePointGeneration(model, independent.otherGridID, modelRun, independent.otherGridCell)
	otherGridGeneration.Values[0].Grid = "500m"
	fillPointGeneration(ctx, t, cache, "fill independent grid generation", otherGridGeneration)
	independent.otherModelID = observeNewRun(ctx, t, pool, "observe independent model run", otherModel, grid, modelRun)
	fillPointGeneration(ctx, t, cache, "fill independent model generation", completePointGeneration(otherModel, independent.otherModelID, modelRun, independent.otherModelCell))
	return independent
}

// archiveMonitoredValue stores one monitored archive value for a fresh
// target at point and returns its revision.
func archiveMonitoredValue(ctx context.Context, t *testing.T, pool *pgxpool.Pool, model, grid string, modelRun time.Time, point forecast.Point) forecast.TargetRevisionID {
	t.Helper()
	revision := archiveTargetRevision(t, forecastpostgres.NewTargetRegistry(pool), pool, "point-cache-preserved-archive", point)
	archived := forecast.NumericValue{
		Model: model, Grid: grid, ModelRun: modelRun, ValidInstant: modelRun.Add(time.Hour),
		Variable: forecast.VariableAirTemperature, Unit: forecast.UnitDegreesCelsius, Value: 17,
		EffectivePoint: point, Provenance: forecast.Provenance{SourceField: "temperature", SourceVersion: "fixture-v1"},
	}
	if _, err := forecastpostgres.NewValueStore(pool).StoreValue(ctx, revision, archived); err != nil {
		t.Fatalf("store monitored archive value: %v", err)
	}
	return revision
}

func assertMonitoredValueCount(ctx context.Context, t *testing.T, pool *pgxpool.Pool, revision forecast.TargetRevisionID, want int) {
	t.Helper()
	var archiveCount int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM forecast_values WHERE target_revision_id = $1`, int64(revision)).Scan(&archiveCount); err != nil {
		t.Fatalf("count monitored values after invalidation: %v", err)
	}
	if archiveCount != want {
		t.Fatalf("observed-run advance changed monitored archive rows: got %d, want %d", archiveCount, want)
	}
}

func TestForecastPointCacheObservedRunAdvanceDeletesOnlyOlderPointData(t *testing.T) {
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatalf("configure database pool: %v", err)
	}
	t.Cleanup(pool.Close)
	model := "point-cache-invalidation-" + t.Name()
	defer cleanupPointCacheRun(t, pool, model)
	otherModel := "point-cache-other-model-" + t.Name()
	defer cleanupPointCacheRun(t, pool, otherModel)
	grid := "1km"
	cache := forecastpostgres.NewPointCacheStore(pool)
	firstRun := time.Date(2026, 9, 20, 6, 0, 0, 0, time.UTC)
	oldID := observeNewRun(ctx, t, pool, "observe first run", model, grid, firstRun)
	cell := forecast.PointGridCell{EastingIndex: 1200, NorthingIndex: 3400, Center: forecast.Point{Longitude: -8.2, Latitude: 42.7}}
	oldGeneration := completePointGeneration(model, oldID, firstRun, cell)
	fillPointGeneration(ctx, t, cache, "fill old generation", oldGeneration)
	independent := fillIndependentPointGenerations(ctx, t, pool, cache, model, otherModel, grid, firstRun)

	revision := archiveMonitoredValue(ctx, t, pool, model, grid, firstRun, cell.Center)
	if _, err := pool.Exec(ctx, `INSERT INTO forecast_promoted_runs (model, grid, current_run_id) VALUES ($1, $2, $3)`, model, grid, oldID); err != nil {
		t.Fatalf("seed promoted pointer: %v", err)
	}

	newRun := firstRun.Add(time.Hour)
	newID := observeNewRun(ctx, t, pool, "observe newer run", model, grid, newRun)
	assertPointGenerationCounts(t, pool, oldID, cell, 0, 0, 0, 0, 0, 0)
	assertPointGenerationCounts(t, pool, independent.otherGridID, independent.otherGridCell, 1, 1, 1, 1, 1, 2)
	assertPointGenerationCounts(t, pool, independent.otherModelID, independent.otherModelCell, 1, 1, 1, 1, 1, 2)
	if _, err := cache.Fill(ctx, oldGeneration); !errors.Is(err, forecast.ErrStalePointGeneration) {
		t.Fatalf("fill for old observed run should be stale, got %v", err)
	}
	if _, hit, err := cache.Get(ctx, oldID, cell); err != nil || hit {
		t.Fatalf("old generation should not be readable: hit=%v err=%v", hit, err)
	}
	assertMonitoredValueCount(ctx, t, pool, revision, 1)
	assertPromotedRun(ctx, t, pool, model, grid, oldID)

	fillPointGeneration(ctx, t, cache, "fill current generation", completePointGeneration(model, newID, newRun, cell))
	assertObservationDoesNotAdvance(ctx, t, pool, "re-observe current run should not advance", model, grid, newRun)
	assertObservationDoesNotAdvance(ctx, t, pool, "observe older run should not advance", model, grid, firstRun)
	assertPointGenerationCounts(t, pool, newID, cell, 1, 1, 1, 1, 1, 2)
}

func TestForecastPointCacheSyncObservationAlsoInvalidatesOlderGenerations(t *testing.T) {
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatalf("configure database pool: %v", err)
	}
	defer pool.Close()
	model := "point-cache-sync-invalidation-" + t.Name()
	defer cleanupPointCacheRun(t, pool, model)
	grid := "1km"
	cache := forecastpostgres.NewPointCacheStore(pool)
	firstRun := time.Date(2026, 9, 20, 6, 0, 0, 0, time.UTC)
	runID := observeNewRun(ctx, t, pool, "observe first run", model, grid, firstRun)
	cell := forecast.PointGridCell{EastingIndex: 4500, NorthingIndex: 6700, Center: forecast.Point{Longitude: -8.3, Latitude: 42.8}}
	fillPointGeneration(ctx, t, cache, "fill old generation", completePointGeneration(model, runID, firstRun, cell))
	newID, gap, err := forecastpostgres.NewOperationalStore(pool).ObserveRunAndRecordGap(ctx, model, grid, firstRun.Add(25*time.Hour))
	if err != nil || !gap || newID == runID {
		t.Fatalf("observe newer sync run and record cadence gap: run=%d gap=%v err=%v", newID, gap, err)
	}
	assertPointGenerationCounts(t, pool, runID, cell, 0, 0, 0, 0, 0, 0)
	var gaps int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM forecast_archive_gaps WHERE model = $1`, model).Scan(&gaps); err != nil {
		t.Fatalf("count sync archive gaps: %v", err)
	}
	if gaps != 1 {
		t.Fatalf("expected the existing sync path to retain its gap record, got %d", gaps)
	}
	newRun := firstRun.Add(25 * time.Hour)
	fillPointGeneration(ctx, t, cache, "fill current sync generation", completePointGeneration(model, newID, newRun, cell))
	if _, gap, err := forecastpostgres.NewOperationalStore(pool).ObserveRunAndRecordGap(ctx, model, grid, newRun); err != nil || gap {
		t.Fatalf("re-observing sync run should not advance or record a gap: gap=%v err=%v", gap, err)
	}
	assertPointGenerationCounts(t, pool, newID, cell, 1, 1, 1, 1, 1, 2)
}

func TestForecastPointCacheFillRacingObservedRunAdvanceLeavesNoOldGeneration(t *testing.T) {
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatalf("configure database pool: %v", err)
	}
	defer pool.Close()
	model := "point-cache-fill-race-" + t.Name()
	defer cleanupPointCacheRun(t, pool, model)
	grid := "1km"
	oldRun := time.Date(2026, 9, 20, 6, 0, 0, 0, time.UTC)
	oldID := observeNewRun(ctx, t, pool, "observe original run", model, grid, oldRun)
	cell := forecast.PointGridCell{EastingIndex: 8300, NorthingIndex: 4200, Center: forecast.Point{Longitude: -8.1, Latitude: 42.9}}
	fillTx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin cache fill transaction: %v", err)
	}
	defer fillTx.Rollback(ctx)
	fillPointGeneration(ctx, t, forecastpostgres.NewPointCacheStore(fillTx), "fill old cache in outer transaction", completePointGeneration(model, oldID, oldRun, cell))

	observerConn, err := pool.Acquire(ctx)
	if err != nil {
		t.Fatalf("acquire observer connection: %v", err)
	}
	defer observerConn.Release()
	pid := observerConn.Conn().PgConn().PID()
	started := make(chan struct{})
	done := make(chan error, 1)
	newRun := oldRun.Add(time.Hour)
	go func() {
		close(started)
		_, _, err := observeRun(ctx, observerConn, model, grid, newRun)
		done <- err
	}()
	<-started
	waitForDatabaseLockWait(t, pool, pid)
	if err := fillTx.Commit(ctx); err != nil {
		t.Fatalf("commit cache fill before observer proceeds: %v", err)
	}
	awaitObservedRunAdvance(t, done)
	assertPointGenerationCounts(t, pool, oldID, cell, 0, 0, 0, 0, 0, 0)
}

// awaitObservedRunAdvance requires the blocked observation to finish
// without error within five seconds.
func awaitObservedRunAdvance(t *testing.T, done <-chan error) {
	t.Helper()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("advance observed run after fill commit: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("observed-run advance did not finish after cache fill committed")
	}
}

func waitForDatabaseLockWait(t *testing.T, pool *pgxpool.Pool, pid uint32) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		var waitEvent string
		if err := pool.QueryRow(context.Background(), `SELECT COALESCE(wait_event_type, '') FROM pg_stat_activity WHERE pid = $1`, pid).Scan(&waitEvent); err != nil {
			t.Fatalf("inspect observer lock state: %v", err)
		}
		if waitEvent == "Lock" {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("observer did not wait on the point fill lock; last wait event %q", waitEvent)
		}
		runtime.Gosched()
	}
}
