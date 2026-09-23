//go:build integration

package integration_test

import (
	"context"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/DeJordev/saefora/internal/forecast"
	forecastpostgres "github.com/DeJordev/saefora/internal/forecast/postgres"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestForecastPointObservationInvalidatesCacheWithoutPromotion(t *testing.T) {
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatalf("configure database pool: %v", err)
	}
	defer pool.Close()
	model := "point-query-observation-" + t.Name()
	cleanupPointQueryRun(t, pool, model)
	defer cleanupPointQueryRun(t, pool, model)

	observer := forecastpostgres.NewOperationalStore(pool)
	runs := forecastpostgres.NewRunStore(pool)
	cache := forecastpostgres.NewPointCacheStore(pool)
	firstRun := time.Date(2026, 9, 18, 0, 0, 0, 0, time.UTC)
	first, err := observer.ObservePointRunAndRecordGap(ctx, model, "1km", firstRun)
	if err != nil || !first.Advanced || first.GapRecorded || first.CandidateRunID != first.ObservedRunID {
		t.Fatalf("observe first point run: observation=%+v err=%v", first, err)
	}
	pass, promotedRun, err := runs.BeginPass(ctx, model, "1km", firstRun, nil)
	if err != nil {
		t.Fatalf("begin promotion pass: %v", err)
	}
	if promoted, err := runs.PromotePass(ctx, pass); err != nil || !promoted {
		t.Fatalf("promote initial run: promoted=%v err=%v", promoted, err)
	}
	cell := forecast.PointGridCell{EastingIndex: 1234, NorthingIndex: 5678, Center: forecast.Point{Longitude: -8.5, Latitude: 42.5}}
	if _, err := cache.Fill(ctx, completePointGeneration(model, promotedRun, firstRun, cell)); err != nil {
		t.Fatalf("fill old point generation: %v", err)
	}

	secondRun := firstRun.Add(48 * time.Hour)
	second, err := observer.ObservePointRunAndRecordGap(ctx, model, "1km", secondRun)
	if err != nil || !second.Advanced || !second.GapRecorded || second.CandidateRunID != second.ObservedRunID {
		t.Fatalf("observe newer point run: observation=%+v err=%v", second, err)
	}
	assertPointGenerationCounts(t, pool, promotedRun, cell, 0, 0, 0, 0, 0, 0)
	var promotedID int64
	if err := pool.QueryRow(ctx, `SELECT current_run_id FROM forecast_promoted_runs WHERE model = $1 AND grid = $2`, model, "1km").Scan(&promotedID); err != nil {
		t.Fatalf("read promoted pointer: %v", err)
	}
	if promotedID != int64(promotedRun) {
		t.Fatalf("point observation changed promoted run from %d to %d", promotedRun, promotedID)
	}

	thirdRun := secondRun.Add(48 * time.Hour)
	const concurrent = 8
	start := make(chan struct{})
	type observationResult struct {
		value forecast.PointRunObservation
		err   error
	}
	results := make(chan observationResult, concurrent)
	var group sync.WaitGroup
	for range concurrent {
		group.Add(1)
		go func() {
			defer group.Done()
			<-start
			value, err := observer.ObservePointRunAndRecordGap(ctx, model, "1km", thirdRun)
			results <- observationResult{value: value, err: err}
		}()
	}
	close(start)
	group.Wait()
	close(results)
	var advances, gaps int
	var thirdID forecast.RunID
	for result := range results {
		if result.err != nil {
			t.Fatalf("concurrent point-run observation: %v", result.err)
		}
		if result.value.CandidateRunID != result.value.ObservedRunID {
			t.Fatalf("concurrent observer returned inconsistent run identities: %+v", result.value)
		}
		if thirdID == 0 {
			thirdID = result.value.CandidateRunID
		} else if result.value.CandidateRunID != thirdID {
			t.Fatalf("concurrent observers disagreed on candidate run id: %+v", result.value)
		}
		if result.value.Advanced {
			advances++
		}
		if result.value.GapRecorded {
			gaps++
		}
	}
	if advances != 1 || gaps != 1 {
		t.Fatalf("concurrent observation advanced %d times and recorded %d gaps", advances, gaps)
	}
	identity, found, err := cache.CurrentObservedRun(ctx, model, "1km")
	if err != nil || !found || identity.ID != thirdID || !identity.ModelRun.Equal(thirdRun) {
		t.Fatalf("read current observed point run: identity=%+v found=%v err=%v", identity, found, err)
	}
}

func cleanupPointQueryRun(t *testing.T, pool *pgxpool.Pool, model string) {
	t.Helper()
	ctx := context.Background()
	if _, err := pool.Exec(ctx, `DELETE FROM forecast_sync_pass_targets WHERE pass_id IN (SELECT p.id FROM forecast_sync_passes p JOIN forecast_runs r ON r.id = p.run_id WHERE r.model = $1)`, model); err != nil {
		t.Errorf("delete point-query pass targets: %v", err)
	}
	if _, err := pool.Exec(ctx, `DELETE FROM forecast_sync_passes WHERE run_id IN (SELECT id FROM forecast_runs WHERE model = $1)`, model); err != nil {
		t.Errorf("delete point-query passes: %v", err)
	}
	cleanupPointCacheRun(t, pool, model)
}
