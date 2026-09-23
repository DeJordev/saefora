//go:build integration

package integration_test

import (
	"context"
	"fmt"
	"maps"
	"strings"
	"testing"
	"time"

	"github.com/DeJordev/saefora/internal/forecast"
	forecastpostgres "github.com/DeJordev/saefora/internal/forecast/postgres"
	"github.com/DeJordev/saefora/internal/forecast/prune"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestForecastPruneRetentionInventoryAndIdempotency(t *testing.T) {
	ctx := context.Background()
	pool := syncPool(t)
	now := time.Now().UTC().Truncate(time.Microsecond)
	cutoff := now.Add(-90 * 24 * time.Hour)
	model := "prune-" + strings.ReplaceAll(t.Name(), "/", "-")
	otherModel := model + "-other"
	defer cleanupPointCacheRun(t, pool, model)
	defer cleanupPointCacheRun(t, pool, otherModel)
	t.Cleanup(func() {
		if _, err := pool.Exec(context.Background(), `DELETE FROM forecast_raw_responses WHERE model = $1`, model); err != nil {
			t.Errorf("delete monitored raw response fixtures: %v", err)
		}
		if _, err := pool.Exec(context.Background(), `DELETE FROM forecast_prune_jobs WHERE started_at = $1`, now); err != nil {
			t.Errorf("delete prune job fixtures: %v", err)
		}
	})

	for _, retrieved := range []time.Time{cutoff.Add(-time.Microsecond), cutoff, cutoff.Add(time.Microsecond)} {
		if _, err := pool.Exec(ctx, `INSERT INTO forecast_raw_responses (model, grid, model_run, retrieved_at, compressed_response)
			VALUES ($1, '1km', $2, $3, $4)`, model, now, retrieved, []byte("fixture")); err != nil {
			t.Fatalf("seed monitored raw response: %v", err)
		}
	}

	runs := forecastpostgres.NewRunStore(pool)
	oldRunAt := now.Add(-48 * time.Hour)
	oldRun, advanced, err := runs.ObserveRun(ctx, model, "1km", oldRunAt)
	if err != nil || !advanced {
		t.Fatalf("observe old cache run: advanced=%v err=%v", advanced, err)
	}
	cell := forecast.PointGridCell{EastingIndex: 10, NorthingIndex: 20, Center: forecast.Point{Longitude: -8.4, Latitude: 42.6}}
	cache := forecastpostgres.NewPointCacheStore(pool)
	if _, err := cache.Fill(ctx, completePointGeneration(model, oldRun, oldRunAt, cell)); err != nil {
		t.Fatalf("fill obsolete cache generation: %v", err)
	}
	newRunAt := now.Add(-24 * time.Hour)
	var currentRun int64
	if err := pool.QueryRow(ctx, `INSERT INTO forecast_runs (model, grid, model_run) VALUES ($1, '1km', $2) RETURNING id`, model, newRunAt).Scan(&currentRun); err != nil {
		t.Fatalf("seed newer run: %v", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE forecast_observed_runs SET current_run_id = $2 WHERE model = $1 AND grid = '1km'`, model, currentRun); err != nil {
		t.Fatalf("advance observed pointer without invalidation: %v", err)
	}
	otherRunAt := now.Add(-72 * time.Hour)
	otherRun, advanced, err := runs.ObserveRun(ctx, otherModel, "4km", otherRunAt)
	if err != nil || !advanced {
		t.Fatalf("observe independent current run: advanced=%v err=%v", advanced, err)
	}
	otherCell := forecast.PointGridCell{EastingIndex: 11, NorthingIndex: 21, Center: forecast.Point{Longitude: -8.39, Latitude: 42.61}}
	otherGeneration := completePointGeneration(otherModel, otherRun, otherRunAt, otherCell)
	otherGeneration.Values[0].Grid = "4km"
	if _, err := cache.Fill(ctx, otherGeneration); err != nil {
		t.Fatalf("fill current cache generation: %v", err)
	}

	registry := forecastpostgres.NewTargetRegistry(pool)
	revision := archiveTargetRevision(t, registry, pool, model+"-archive", cell.Center)
	value := forecast.NumericValue{
		Model: model, Grid: "1km", ModelRun: oldRunAt, ValidInstant: oldRunAt.Add(time.Hour),
		Variable: forecast.VariableAirTemperature, Unit: forecast.UnitDegreesCelsius, Value: 17,
		EffectivePoint: cell.Center, Provenance: forecast.Provenance{SourceField: "temperature", SourceVersion: "fixture-v1"},
	}
	if _, err := forecastpostgres.NewValueStore(pool).StoreValue(ctx, revision, value); err != nil {
		t.Fatalf("seed monitored normalized value: %v", err)
	}
	permanentBefore := permanentForecastInventory(t, pool)

	pruner := &prune.Pruner{Store: forecastpostgres.NewPruneStore(pool), Clock: func() time.Time { return now }}
	first, err := pruner.Run(ctx)
	if err != nil || first.RawResponses != 1 || first.PointGenerations != 1 {
		t.Fatalf("first prune = %+v, err=%v; want one raw response and one point generation", first, err)
	}
	assertPointGenerationCounts(t, pool, oldRun, cell, 0, 0, 0, 0, 0, 0)
	assertPointGenerationCounts(t, pool, otherRun, otherCell, 1, 1, 1, 1, 1, 2)
	var rawRemaining int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM forecast_raw_responses WHERE model = $1`, model).Scan(&rawRemaining); err != nil || rawRemaining != 2 {
		t.Fatalf("raw responses remaining = %d, err=%v; want exact-cutoff and newer rows", rawRemaining, err)
	}
	if after := permanentForecastInventory(t, pool); !maps.Equal(after, permanentBefore) {
		t.Fatalf("prune changed permanent forecast inventory: before=%v after=%v", permanentBefore, after)
	}

	second, err := pruner.Run(ctx)
	if err != nil || second.RawResponses != 0 || second.PointGenerations != 0 {
		t.Fatalf("second prune = %+v, err=%v; want successful no-op", second, err)
	}
	var jobs int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM forecast_prune_jobs WHERE outcome = 'complete'`).Scan(&jobs); err != nil || jobs < 2 {
		t.Fatalf("completed prune jobs = %d, err=%v; want both invocations recorded", jobs, err)
	}
	stdout, stderr, status := runForecastAdmin("status")
	if status != 0 || stderr != "" || !strings.Contains(stdout, "last_prune: job=") || !strings.Contains(stdout, "last_successful_prune: job=") {
		t.Fatalf("admin status omitted prune summaries: status=%d stderr=%q stdout=%q", status, stderr, stdout)
	}
	if strings.Contains(stdout, fmt.Sprintf("observed=%d ", oldRun)) || strings.Contains(stdout, fmt.Sprintf("promoted=%d ", oldRun)) {
		t.Fatalf("admin status exposed prune target/run detail: %s", stdout)
	}

	concurrentRawModel := model + "-concurrent"
	if _, err := pool.Exec(ctx, `INSERT INTO forecast_raw_responses (model, grid, model_run, retrieved_at, compressed_response)
		VALUES ($1, '1km', $2, $3, $4)`, concurrentRawModel, now, cutoff.Add(-time.Microsecond), []byte("fixture")); err != nil {
		t.Fatalf("seed concurrent prune response: %v", err)
	}
	t.Cleanup(func() {
		if _, err := pool.Exec(context.Background(), `DELETE FROM forecast_raw_responses WHERE model = $1`, concurrentRawModel); err != nil {
			t.Errorf("delete concurrent prune fixture: %v", err)
		}
	})
	type pruneRun struct {
		result prune.Result
		err    error
	}
	concurrentRuns := make(chan pruneRun, 2)
	for range 2 {
		go func() {
			result, err := pruner.Run(ctx)
			concurrentRuns <- pruneRun{result: result, err: err}
		}()
	}
	var concurrentDeleted int64
	for range 2 {
		run := <-concurrentRuns
		if run.err != nil {
			t.Fatalf("concurrent prune failed: %v", run.err)
		}
		concurrentDeleted += run.result.RawResponses
	}
	if concurrentDeleted != 1 {
		t.Fatalf("concurrent prunes deleted %d raw responses, want exactly one", concurrentDeleted)
	}
}

func permanentForecastInventory(t *testing.T, pool *pgxpool.Pool) map[string]int64 {
	t.Helper()
	tables := []string{
		"forecast_values", "forecast_value_absences",
		"forecast_solar_days", "forecast_solar_absences", "forecast_archive_gaps",
		"forecast_sync_jobs", "forecast_runs", "forecast_sync_passes", "forecast_sync_pass_targets",
		"forecast_target_revisions",
	}
	inventory := make(map[string]int64, len(tables))
	for _, table := range tables {
		var count int64
		if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM `+table).Scan(&count); err != nil {
			t.Fatalf("inventory %s: %v", table, err)
		}
		inventory[table] = count
	}
	return inventory
}
