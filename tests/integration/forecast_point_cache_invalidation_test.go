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
	runs := forecastpostgres.NewRunStore(pool)
	runA, advanced, err := runs.ObserveRun(ctx, model, "1km", modelRun)
	if err != nil || !advanced {
		t.Fatalf("observe first run: advanced=%v err=%v", advanced, err)
	}
	cellA := forecast.PointGridCell{EastingIndex: 10, NorthingIndex: 20, Center: forecast.Point{Longitude: -8.4, Latitude: 42.6}}
	cellB := forecast.PointGridCell{EastingIndex: 11, NorthingIndex: 20, Center: forecast.Point{Longitude: -8.39, Latitude: 42.6}}
	cache := forecastpostgres.NewPointCacheStore(pool)
	if _, err := cache.Fill(ctx, completePointGeneration(model, runA, modelRun, cellA)); err != nil {
		t.Fatalf("fill first cell: %v", err)
	}
	if _, err := cache.Fill(ctx, completePointGeneration(model, runA, modelRun, cellB)); err != nil {
		t.Fatalf("fill adjacent cell: %v", err)
	}
	otherRun, advanced, err := runs.ObserveRun(ctx, otherModel, "1km", modelRun)
	if err != nil || !advanced {
		t.Fatalf("observe independent run: advanced=%v err=%v", advanced, err)
	}
	if _, err := cache.Fill(ctx, completePointGeneration(otherModel, otherRun, modelRun, cellA)); err != nil {
		t.Fatalf("fill same cell under another run: %v", err)
	}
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
	store := forecastpostgres.NewRunStore(pool)
	grid := "1km"
	firstRun := time.Date(2026, 9, 20, 6, 0, 0, 0, time.UTC)
	oldID, advanced, err := store.ObserveRun(ctx, model, grid, firstRun)
	if err != nil || !advanced {
		t.Fatalf("observe first run: advanced=%v, err=%v", advanced, err)
	}
	cell := forecast.PointGridCell{EastingIndex: 1200, NorthingIndex: 3400, Center: forecast.Point{Longitude: -8.2, Latitude: 42.7}}
	oldGeneration := completePointGeneration(model, oldID, firstRun, cell)
	if _, err := forecastpostgres.NewPointCacheStore(pool).Fill(ctx, oldGeneration); err != nil {
		t.Fatalf("fill old generation: %v", err)
	}
	otherGridID, advanced, err := store.ObserveRun(ctx, model, "500m", firstRun)
	if err != nil || !advanced {
		t.Fatalf("observe independent grid run: advanced=%v err=%v", advanced, err)
	}
	otherGridCell := forecast.PointGridCell{EastingIndex: 1201, NorthingIndex: 3401, Center: forecast.Point{Longitude: -8.19, Latitude: 42.71}}
	otherGridGeneration := completePointGeneration(model, otherGridID, firstRun, otherGridCell)
	otherGridGeneration.Values[0].Grid = "500m"
	if _, err := forecastpostgres.NewPointCacheStore(pool).Fill(ctx, otherGridGeneration); err != nil {
		t.Fatalf("fill independent grid generation: %v", err)
	}
	otherModelID, advanced, err := store.ObserveRun(ctx, otherModel, grid, firstRun)
	if err != nil || !advanced {
		t.Fatalf("observe independent model run: advanced=%v err=%v", advanced, err)
	}
	otherModelCell := forecast.PointGridCell{EastingIndex: 1202, NorthingIndex: 3402, Center: forecast.Point{Longitude: -8.18, Latitude: 42.72}}
	if _, err := forecastpostgres.NewPointCacheStore(pool).Fill(ctx, completePointGeneration(otherModel, otherModelID, firstRun, otherModelCell)); err != nil {
		t.Fatalf("fill independent model generation: %v", err)
	}

	registry := forecastpostgres.NewTargetRegistry(pool)
	revision := archiveTargetRevision(t, registry, pool, "point-cache-preserved-archive", cell.Center)
	archived := forecast.NumericValue{
		Model: model, Grid: grid, ModelRun: firstRun, ValidInstant: firstRun.Add(time.Hour),
		Variable: forecast.VariableAirTemperature, Unit: forecast.UnitDegreesCelsius, Value: 17,
		EffectivePoint: cell.Center, Provenance: forecast.Provenance{SourceField: "temperature", SourceVersion: "fixture-v1"},
	}
	if _, err := forecastpostgres.NewValueStore(pool).StoreValue(ctx, revision, archived); err != nil {
		t.Fatalf("store monitored archive value: %v", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO forecast_promoted_runs (model, grid, current_run_id) VALUES ($1, $2, $3)`, model, grid, oldID); err != nil {
		t.Fatalf("seed promoted pointer: %v", err)
	}

	newRun := firstRun.Add(time.Hour)
	newID, advanced, err := store.ObserveRun(ctx, model, grid, newRun)
	if err != nil || !advanced {
		t.Fatalf("observe newer run: advanced=%v, err=%v", advanced, err)
	}
	assertPointGenerationCounts(t, pool, oldID, cell, 0, 0, 0, 0, 0, 0)
	assertPointGenerationCounts(t, pool, otherGridID, otherGridCell, 1, 1, 1, 1, 1, 2)
	assertPointGenerationCounts(t, pool, otherModelID, otherModelCell, 1, 1, 1, 1, 1, 2)
	if _, err := forecastpostgres.NewPointCacheStore(pool).Fill(ctx, oldGeneration); !errors.Is(err, forecast.ErrStalePointGeneration) {
		t.Fatalf("fill for old observed run should be stale, got %v", err)
	}
	if _, hit, err := forecastpostgres.NewPointCacheStore(pool).Get(ctx, oldID, cell); err != nil || hit {
		t.Fatalf("old generation should not be readable: hit=%v err=%v", hit, err)
	}
	var archiveCount int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM forecast_values WHERE target_revision_id = $1`, int64(revision)).Scan(&archiveCount); err != nil {
		t.Fatalf("count monitored values after invalidation: %v", err)
	}
	if archiveCount != 1 {
		t.Fatalf("observed-run advance changed monitored archive rows: got %d, want 1", archiveCount)
	}
	var promotedID int64
	if err := pool.QueryRow(ctx, `SELECT current_run_id FROM forecast_promoted_runs WHERE model = $1 AND grid = $2`, model, grid).Scan(&promotedID); err != nil {
		t.Fatalf("read promoted pointer after invalidation: %v", err)
	}
	if promotedID != int64(oldID) {
		t.Fatalf("point invalidation changed monitored promotion from %d to %d", oldID, promotedID)
	}

	current := completePointGeneration(model, newID, newRun, cell)
	if _, err := forecastpostgres.NewPointCacheStore(pool).Fill(ctx, current); err != nil {
		t.Fatalf("fill current generation: %v", err)
	}
	if _, advanced, err := store.ObserveRun(ctx, model, grid, newRun); err != nil || advanced {
		t.Fatalf("re-observe current run should not advance: advanced=%v, err=%v", advanced, err)
	}
	if _, advanced, err := store.ObserveRun(ctx, model, grid, firstRun); err != nil || advanced {
		t.Fatalf("observe older run should not advance: advanced=%v, err=%v", advanced, err)
	}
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
	firstRun := time.Date(2026, 9, 20, 6, 0, 0, 0, time.UTC)
	runID, advanced, err := forecastpostgres.NewRunStore(pool).ObserveRun(ctx, model, grid, firstRun)
	if err != nil || !advanced {
		t.Fatalf("observe first run: advanced=%v, err=%v", advanced, err)
	}
	cell := forecast.PointGridCell{EastingIndex: 4500, NorthingIndex: 6700, Center: forecast.Point{Longitude: -8.3, Latitude: 42.8}}
	if _, err := forecastpostgres.NewPointCacheStore(pool).Fill(ctx, completePointGeneration(model, runID, firstRun, cell)); err != nil {
		t.Fatalf("fill old generation: %v", err)
	}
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
	if _, err := forecastpostgres.NewPointCacheStore(pool).Fill(ctx, completePointGeneration(model, newID, newRun, cell)); err != nil {
		t.Fatalf("fill current sync generation: %v", err)
	}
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
	oldID, advanced, err := forecastpostgres.NewRunStore(pool).ObserveRun(ctx, model, grid, oldRun)
	if err != nil || !advanced {
		t.Fatalf("observe original run: advanced=%v err=%v", advanced, err)
	}
	cell := forecast.PointGridCell{EastingIndex: 8300, NorthingIndex: 4200, Center: forecast.Point{Longitude: -8.1, Latitude: 42.9}}
	fillTx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin cache fill transaction: %v", err)
	}
	defer fillTx.Rollback(ctx)
	if _, err := forecastpostgres.NewPointCacheStore(fillTx).Fill(ctx, completePointGeneration(model, oldID, oldRun, cell)); err != nil {
		t.Fatalf("fill old cache in outer transaction: %v", err)
	}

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
		_, _, err := forecastpostgres.NewRunStore(observerConn).ObserveRun(ctx, model, grid, newRun)
		done <- err
	}()
	<-started
	waitForDatabaseLockWait(t, pool, pid)
	if err := fillTx.Commit(ctx); err != nil {
		t.Fatalf("commit cache fill before observer proceeds: %v", err)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("advance observed run after fill commit: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("observed-run advance did not finish after cache fill committed")
	}
	assertPointGenerationCounts(t, pool, oldID, cell, 0, 0, 0, 0, 0, 0)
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
