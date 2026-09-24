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
	"github.com/DeJordev/saefora/internal/forecast/postgres/generated"
)

func runStores(t *testing.T) (*forecastpostgres.RunStore, *forecastpostgres.TargetRegistry, *generated.Queries, *pgxpool.Pool) {
	t.Helper()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	pool, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatalf("configure database pool: %v", err)
	}
	t.Cleanup(pool.Close)

	return forecastpostgres.NewRunStore(pool), forecastpostgres.NewTargetRegistry(pool), generated.New(pool), pool
}

// observeRun observes modelRun through the gap-recording path, the only
// observation path forecast-core exposes, so fixtures record cadence gaps
// exactly as production does. It returns the candidate run and whether the
// observed pointer advanced.
func observeRun(ctx context.Context, db generated.DBTX, model, grid string, modelRun time.Time) (forecast.RunID, bool, error) {
	observation, err := forecastpostgres.NewOperationalStore(db).ObservePointRunAndRecordGap(ctx, model, grid, modelRun)
	return observation.CandidateRunID, observation.Advanced, err
}

// runModel returns a model name unique to the calling test, so distinct
// tests never share a forecast_observed_runs/forecast_promoted_runs pointer
// row and leftover state from one test run cannot affect another.
func runModel(t *testing.T) string {
	t.Helper()
	return "run-test-" + t.Name()
}

func cleanupRunState(t *testing.T, pool *pgxpool.Pool, model string) {
	t.Helper()
	t.Cleanup(func() {
		mustExec(t, pool, `DELETE FROM forecast_sync_pass_targets WHERE pass_id IN (
			SELECT sp.id FROM forecast_sync_passes sp JOIN forecast_runs r ON r.id = sp.run_id WHERE r.model = $1)`, model)
		mustExec(t, pool, `DELETE FROM forecast_sync_passes WHERE run_id IN (SELECT id FROM forecast_runs WHERE model = $1)`, model)
		mustExec(t, pool, `DELETE FROM forecast_observed_runs WHERE model = $1`, model)
		mustExec(t, pool, `DELETE FROM forecast_promoted_runs WHERE model = $1`, model)
		mustExec(t, pool, `DELETE FROM forecast_runs WHERE model = $1`, model)
	})
}

func TestForecastRunObservationIsMonotonic(t *testing.T) {
	_, _, queries, pool := runStores(t)
	model, grid := runModel(t), "1km"
	cleanupRunState(t, pool, model)
	ctx := context.Background()
	base := time.Date(2026, 9, 22, 6, 0, 0, 0, time.UTC)

	firstID, advanced, err := observeRun(ctx, pool, model, grid, base)
	if err != nil {
		t.Fatalf("observe first run: %v", err)
	}
	if !advanced {
		t.Fatal("expected the first observation to advance the pointer")
	}

	olderID, advanced, err := observeRun(ctx, pool, model, grid, base.Add(-time.Hour))
	if err != nil {
		t.Fatalf("observe older run: %v", err)
	}
	if advanced {
		t.Fatal("expected an older run not to advance the pointer")
	}
	if olderID == firstID {
		t.Fatal("expected the older run to get its own registry row")
	}

	newerID, advanced, err := observeRun(ctx, pool, model, grid, base.Add(time.Hour))
	if err != nil {
		t.Fatalf("observe newer run: %v", err)
	}
	if !advanced {
		t.Fatal("expected a newer run to advance the pointer")
	}

	current, err := queries.GetObservedForecastRun(ctx, generated.GetObservedForecastRunParams{Model: model, Grid: grid})
	if err != nil {
		t.Fatalf("get observed run: %v", err)
	}
	if current != int64(newerID) {
		t.Fatalf("expected observed pointer %d, got %d", newerID, current)
	}
}

func TestForecastActiveTargetRevisionsExcludesDeactivated(t *testing.T) {
	_, registry, queries, pool := runStores(t)
	ctx := context.Background()

	activeRev := archiveTargetRevision(t, registry, pool, "active-target-revisions-active", forecast.Point{Latitude: 43.10, Longitude: -8.10})
	inactiveRev := archiveTargetRevision(t, registry, pool, "active-target-revisions-inactive", forecast.Point{Latitude: 43.11, Longitude: -8.11})
	if _, err := registry.Deactivate(ctx, "forecast-archive-test", "active-target-revisions-inactive"); err != nil {
		t.Fatalf("deactivate: %v", err)
	}

	revisions, err := queries.ListActiveForecastTargetRevisions(ctx)
	if err != nil {
		t.Fatalf("list active target revisions: %v", err)
	}

	found, foundInactive := false, false
	for _, id := range revisions {
		if id == int64(activeRev) {
			found = true
		}
		if id == int64(inactiveRev) {
			foundInactive = true
		}
	}
	if !found {
		t.Fatal("expected the active revision to be listed")
	}
	if foundInactive {
		t.Fatal("expected the deactivated revision to be excluded")
	}
}

func TestForecastSyncPassSnapshotsGivenRevisionsDurably(t *testing.T) {
	store, registry, _, pool := runStores(t)
	model, grid := runModel(t), "1km"
	ctx := context.Background()
	modelRun := time.Date(2026, 9, 22, 6, 0, 0, 0, time.UTC)

	revA := archiveTargetRevision(t, registry, pool, "pass-snapshot-a", forecast.Point{Latitude: 43.20, Longitude: -8.20})
	revB := archiveTargetRevision(t, registry, pool, "pass-snapshot-b", forecast.Point{Latitude: 43.21, Longitude: -8.21})
	// Registered after archiveTargetRevision's own cleanups, so it runs
	// first at teardown (t.Cleanup is LIFO) and deletes forecast_sync_pass_
	// targets before archiveTargetRevision tries to delete the target
	// revisions they reference.
	cleanupRunState(t, pool, model)

	pass, _, err := store.BeginPass(ctx, model, grid, modelRun, []forecast.TargetRevisionID{revA, revB})
	if err != nil {
		t.Fatalf("begin pass: %v", err)
	}

	// A fresh pool/store proves the snapshot is durable, not held in memory.
	reopened, _, _, _ := runStores(t)
	promoted, err := reopened.PromotePass(context.Background(), pass)
	if err != nil {
		t.Fatalf("promote pass before any attempt: %v", err)
	}
	if promoted {
		t.Fatal("expected promotion to refuse a pass with pending attempts")
	}
}

func TestForecastBeginPassRollsBackPartialSnapshot(t *testing.T) {
	store, registry, _, pool := runStores(t)
	model, grid := runModel(t), "1km"
	ctx := context.Background()
	modelRun := time.Date(2026, 9, 22, 6, 0, 0, 0, time.UTC)

	revision := archiveTargetRevision(t, registry, pool, "pass-rollback", forecast.Point{Latitude: 43.25, Longitude: -8.25})
	cleanupRunState(t, pool, model)

	var missingRevision int64
	if err := pool.QueryRow(ctx, `
		SELECT COALESCE(MAX(id), 0) + 1 FROM forecast_target_revisions
	`).Scan(&missingRevision); err != nil {
		t.Fatalf("find missing target revision: %v", err)
	}

	if _, _, err := store.BeginPass(ctx, model, grid, modelRun, []forecast.TargetRevisionID{
		revision,
		forecast.TargetRevisionID(missingRevision),
	}); err == nil {
		t.Fatal("expected snapshot of a missing target revision to fail")
	}

	var passCount, snapshotCount int
	if err := pool.QueryRow(ctx, `
		SELECT count(*)
		FROM forecast_sync_passes sp
		JOIN forecast_runs r ON r.id = sp.run_id
		WHERE r.model = $1
	`, model).Scan(&passCount); err != nil {
		t.Fatalf("count failed passes: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		SELECT count(*)
		FROM forecast_sync_pass_targets pt
		JOIN forecast_sync_passes sp ON sp.id = pt.pass_id
		JOIN forecast_runs r ON r.id = sp.run_id
		WHERE r.model = $1
	`, model).Scan(&snapshotCount); err != nil {
		t.Fatalf("count partial snapshots: %v", err)
	}
	if passCount != 0 || snapshotCount != 0 {
		t.Fatalf("expected failed pass to roll back, got %d passes and %d snapshots", passCount, snapshotCount)
	}
}

func TestForecastPromotionRequiresEveryAttempt(t *testing.T) {
	store, registry, _, pool := runStores(t)
	model, grid := runModel(t), "1km"
	ctx := context.Background()
	modelRun := time.Date(2026, 9, 22, 6, 0, 0, 0, time.UTC)

	revA := archiveTargetRevision(t, registry, pool, "promotion-requires-a", forecast.Point{Latitude: 43.30, Longitude: -8.30})
	revB := archiveTargetRevision(t, registry, pool, "promotion-requires-b", forecast.Point{Latitude: 43.31, Longitude: -8.31})
	cleanupRunState(t, pool, model) // must run before archiveTargetRevision's own cleanup; see comment above.

	pass, _, err := store.BeginPass(ctx, model, grid, modelRun, []forecast.TargetRevisionID{revA, revB})
	if err != nil {
		t.Fatalf("begin pass: %v", err)
	}

	if promoted, err := store.PromotePass(ctx, pass); err != nil || promoted {
		t.Fatalf("expected no promotion with zero attempts, got promoted=%v err=%v", promoted, err)
	}

	if err := store.RecordAttempt(ctx, pass, revA, true); err != nil {
		t.Fatalf("record attempt for revA: %v", err)
	}
	if promoted, err := store.PromotePass(ctx, pass); err != nil || promoted {
		t.Fatalf("expected no promotion with one of two attempts, got promoted=%v err=%v", promoted, err)
	}

	// A failed attempt still counts as terminal: promotion requires every
	// target to be attempted, not every target to succeed.
	if err := store.RecordAttempt(ctx, pass, revB, false); err != nil {
		t.Fatalf("record attempt for revB: %v", err)
	}
	promoted, err := store.PromotePass(ctx, pass)
	if err != nil {
		t.Fatalf("promote complete pass: %v", err)
	}
	if !promoted {
		t.Fatal("expected promotion once every snapshot revision has a terminal attempt")
	}
}

func TestForecastPromotionIsMonotonic(t *testing.T) {
	store, _, _, pool := runStores(t)
	model, grid := runModel(t), "1km"
	cleanupRunState(t, pool, model)
	ctx := context.Background()
	newer := time.Date(2026, 9, 22, 12, 0, 0, 0, time.UTC)
	older := newer.Add(-6 * time.Hour)

	newerPass, _, err := store.BeginPass(ctx, model, grid, newer, nil)
	if err != nil {
		t.Fatalf("begin newer pass: %v", err)
	}
	if promoted, err := store.PromotePass(ctx, newerPass); err != nil || !promoted {
		t.Fatalf("expected the newer pass to promote, got promoted=%v err=%v", promoted, err)
	}

	olderPass, _, err := store.BeginPass(ctx, model, grid, older, nil)
	if err != nil {
		t.Fatalf("begin older pass: %v", err)
	}
	promoted, err := store.PromotePass(ctx, olderPass)
	if err != nil {
		t.Fatalf("promote older pass: %v", err)
	}
	if promoted {
		t.Fatal("expected a fully-attempted but older pass never to promote over a newer promoted run")
	}
}

func TestForecastRecordAttemptRejectsUnknownOrDuplicateRevision(t *testing.T) {
	store, registry, _, pool := runStores(t)
	model, grid := runModel(t), "1km"
	ctx := context.Background()
	modelRun := time.Date(2026, 9, 22, 6, 0, 0, 0, time.UTC)

	snapshotted := archiveTargetRevision(t, registry, pool, "record-attempt-snapshotted", forecast.Point{Latitude: 43.40, Longitude: -8.40})
	notSnapshotted := archiveTargetRevision(t, registry, pool, "record-attempt-not-snapshotted", forecast.Point{Latitude: 43.41, Longitude: -8.41})
	cleanupRunState(t, pool, model) // must run before archiveTargetRevision's own cleanup; see comment above.

	pass, _, err := store.BeginPass(ctx, model, grid, modelRun, []forecast.TargetRevisionID{snapshotted})
	if err != nil {
		t.Fatalf("begin pass: %v", err)
	}

	if err := store.RecordAttempt(ctx, pass, notSnapshotted, true); !errors.Is(err, forecast.ErrPassAttemptNotPending) {
		t.Fatalf("expected ErrPassAttemptNotPending for an unsnapshotted revision, got %v", err)
	}

	if err := store.RecordAttempt(ctx, pass, snapshotted, true); err != nil {
		t.Fatalf("first attempt: %v", err)
	}
	if err := store.RecordAttempt(ctx, pass, snapshotted, false); !errors.Is(err, forecast.ErrPassAttemptNotPending) {
		t.Fatalf("expected ErrPassAttemptNotPending for a duplicate attempt, got %v", err)
	}
}

func TestForecastPromotionDoesNotMixConcurrentPasses(t *testing.T) {
	store, _, queries, pool := runStores(t)
	model, grid := runModel(t), "1km"
	cleanupRunState(t, pool, model)
	ctx := context.Background()
	runA := time.Date(2026, 9, 22, 6, 0, 0, 0, time.UTC)
	runB := runA.Add(time.Hour)

	passA, idA, err := store.BeginPass(ctx, model, grid, runA, nil)
	if err != nil {
		t.Fatalf("begin pass A: %v", err)
	}
	passB, idB, err := store.BeginPass(ctx, model, grid, runB, nil)
	if err != nil {
		t.Fatalf("begin pass B: %v", err)
	}

	var wg sync.WaitGroup
	wg.Add(2)
	go func() { defer wg.Done(); _, _ = store.PromotePass(ctx, passA) }()
	go func() { defer wg.Done(); _, _ = store.PromotePass(ctx, passB) }()
	wg.Wait()

	current, err := queries.GetPromotedForecastRun(ctx, generated.GetPromotedForecastRunParams{Model: model, Grid: grid})
	if err != nil {
		t.Fatalf("get promoted run: %v", err)
	}
	if current != int64(idA) && current != int64(idB) {
		t.Fatalf("expected the promoted pointer to be exactly one coherent run, got %d (A=%d, B=%d)", current, idA, idB)
	}
}
