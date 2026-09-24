//go:build integration

package integration_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DeJordev/saefora/internal/forecast"
	forecastconfig "github.com/DeJordev/saefora/internal/forecast/config"
	"github.com/DeJordev/saefora/internal/forecast/meteosix"
	forecastpostgres "github.com/DeJordev/saefora/internal/forecast/postgres"
	forecastsync "github.com/DeJordev/saefora/internal/forecast/sync"
)

// syncFixtureModelRun is numeric-valid.json's confirmed run identity, reused
// by every test in this file so each stays scoped to the same real
// forecast_runs row this file owns and cleans up.
var syncFixtureModelRun = time.Date(2026, 9, 20, 0, 0, 0, 0, time.UTC)

// syncFixtureClock is the coordinator clock for this file. It also identifies
// sync jobs that failed before a run was attached, which carry no run_id.
var syncFixtureClock = time.Date(2040, 9, 22, 12, 0, 0, 0, time.UTC)

// syncFixtureServer serves numeric-valid.json for numeric requests and an
// empty (harmless) solar response, matching forecast_ingestion_test.go's own
// fixture-backed pattern.
func syncFixtureServer(t *testing.T) *httptest.Server {
	t.Helper()
	fixture, err := os.ReadFile("../../internal/forecast/meteosix/testdata/numeric-valid.json")
	if err != nil {
		t.Fatalf("read numeric fixture: %v", err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		if request.URL.Path == solarInfoPath {
			_, _ = writer.Write([]byte(emptySolarResponse))
			return
		}
		_, _ = writer.Write(fixture)
	}))
	t.Cleanup(server.Close)
	return server
}

// failingNumericServer always fails the numeric endpoint (solar is never
// reached, since IngestTarget returns before fetching solar when the
// numeric fetch itself errors), simulating every active target failing.
func failingNumericServer(t *testing.T) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.URL.Path == solarInfoPath {
			writer.Header().Set("Content-Type", "application/json")
			_, _ = writer.Write([]byte(emptySolarResponse))
			return
		}
		writer.WriteHeader(http.StatusInternalServerError)
	}))
	t.Cleanup(server.Close)
	return server
}

func syncCoordinator(pool *pgxpool.Pool, server *httptest.Server) *forecastsync.SyncCoordinator {
	client := &meteosixClientBuilder{}
	return &forecastsync.SyncCoordinator{
		Targets:    forecastpostgres.NewTargetRegistry(pool),
		Provider:   meteosix.NewNumericProvider(client.build(server)),
		Solar:      meteosix.NewSolarProvider(client.build(server)),
		RawStore:   forecastpostgres.NewRawResponseStore(pool),
		Values:     forecastpostgres.NewValueStore(pool),
		Runs:       forecastpostgres.NewRunStore(pool),
		Operations: forecastpostgres.NewOperationalStore(pool),
		Clock:      func() time.Time { return syncFixtureClock },
	}
}

// meteosixClientBuilder exists only so syncCoordinator can build a fresh
// client per call without repeating NewClient's argument list.
type meteosixClientBuilder struct{}

func (meteosixClientBuilder) build(server *httptest.Server) *meteosix.Client {
	client, err := meteosix.NewClient(
		server.URL+"/apiv5/getNumericForecastInfo",
		server.URL+"/apiv5/getSolarInfo",
		&http.Client{Transport: server.Client().Transport, Timeout: time.Second},
		forecastconfig.APIKey(strings.Join([]string{"example", "meteosix", "key"}, "-")),
	)
	if err != nil {
		panic(err)
	}
	return client
}

// registerSyncTarget registers a fresh target for this file's tests and
// schedules its own and its archived rows' cleanup.
func registerSyncTarget(t *testing.T, pool *pgxpool.Pool, reference string, point forecast.Point) forecast.TargetReference {
	t.Helper()
	ctx := context.Background()
	registry := forecastpostgres.NewTargetRegistry(pool)
	target, err := registry.Register(ctx, "forecast-sync-test", reference, point)
	if err != nil {
		t.Fatalf("register target %s: %v", reference, err)
	}
	t.Cleanup(func() {
		mustExec(t, pool, `DELETE FROM forecast_values WHERE target_revision_id = $1`, int64(target.Revision))
		mustExec(t, pool, `DELETE FROM forecast_sky_conditions WHERE target_revision_id = $1`, int64(target.Revision))
		mustExec(t, pool, `DELETE FROM forecast_solar_days WHERE target_revision_id = $1`, int64(target.Revision))
		mustExec(t, pool, `DELETE FROM forecast_target_references WHERE source_capability = $1 AND source_reference = $2`, "forecast-sync-test", reference)
		mustExec(t, pool, `DELETE FROM forecast_target_revisions WHERE id = $1`, int64(target.Revision))
	})
	return target
}

// cleanupSyncRunState removes every forecast_runs/pass row this file's WRF
// 1 km fixture run may have created, run after the test's own target
// cleanup (t.Cleanup runs LIFO) so the target-revision foreign keys used by
// forecast_sync_pass_targets are still satisfied at deletion time.
func cleanupSyncRunState(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	t.Cleanup(func() {
		mustExec(t, pool, `DELETE FROM forecast_sync_jobs WHERE run_id IN (
			SELECT id FROM forecast_runs WHERE model = 'WRF' AND grid = '1km' AND model_run = $1)`, syncFixtureModelRun)
		mustExec(t, pool, `DELETE FROM forecast_sync_jobs WHERE run_id IS NULL AND started_at = $1`, syncFixtureClock)
		mustExec(t, pool, `DELETE FROM forecast_archive_gaps WHERE model = 'WRF' AND grid = '1km'`)
		mustExec(t, pool, `DELETE FROM forecast_sync_pass_targets WHERE pass_id IN (
			SELECT sp.id FROM forecast_sync_passes sp JOIN forecast_runs r ON r.id = sp.run_id
			WHERE r.model = 'WRF' AND r.grid = '1km' AND r.model_run = $1)`, syncFixtureModelRun)
		mustExec(t, pool, `DELETE FROM forecast_sync_passes WHERE run_id IN (
			SELECT id FROM forecast_runs WHERE model = 'WRF' AND grid = '1km' AND model_run = $1)`, syncFixtureModelRun)
		mustExec(t, pool, `DELETE FROM forecast_observed_runs WHERE model = 'WRF' AND grid = '1km'`)
		mustExec(t, pool, `DELETE FROM forecast_promoted_runs WHERE model = 'WRF' AND grid = '1km'`)
		mustExec(t, pool, `DELETE FROM forecast_runs WHERE model = 'WRF' AND grid = '1km' AND model_run = $1`, syncFixtureModelRun)
		mustExec(t, pool, `DELETE FROM forecast_raw_responses WHERE model_run = $1`, syncFixtureModelRun)
	})
}

func syncPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatalf("configure database pool: %v", err)
	}
	t.Cleanup(pool.Close)
	return pool
}

// TestForecastSyncCoordinatorPromotesRealPass proves the coordinator's core
// path against real PostgreSQL: two active targets both ingest successfully and
// the pass promotes, with the promoted pointer and per-target archive rows
// all reachable afterwards.
func TestForecastSyncCoordinatorPromotesRealPass(t *testing.T) {
	pool := syncPool(t)
	first := registerSyncTarget(t, pool, "sync-full-pass-1", forecast.Point{Longitude: -8.71, Latitude: 43.41})
	second := registerSyncTarget(t, pool, "sync-full-pass-2", forecast.Point{Longitude: -8.72, Latitude: 43.42})
	cleanupSyncRunState(t, pool)

	coordinator := syncCoordinator(pool, syncFixtureServer(t))
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	result, err := coordinator.Run(ctx)
	if err != nil {
		t.Fatalf("run coordinator: %v", err)
	}
	if !result.Promoted {
		t.Fatalf("expected the pass to promote, got %+v", result)
	}
	if result.Succeeded() != 2 || result.Failed() != 0 {
		t.Fatalf("expected both targets to succeed, got %+v", result)
	}

	assertFixtureRunPromoted(ctx, t, pool)
	assertPassTargetsSucceeded(ctx, t, pool, result.PassID, 2)

	var valueCount int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM forecast_values WHERE target_revision_id IN ($1, $2)`, int64(first.Revision), int64(second.Revision)).Scan(&valueCount); err != nil {
		t.Fatalf("count archived values: %v", err)
	}
	if valueCount != 18 { // 9 values per target
		t.Fatalf("expected 18 archived values across both targets, got %d", valueCount)
	}
}

// assertFixtureRunPromoted requires WRF 1 km's promoted run to be the sync
// fixture's model run.
func assertFixtureRunPromoted(ctx context.Context, t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	var promotedModelRun time.Time
	err := pool.QueryRow(ctx, `
		SELECT r.model_run FROM forecast_promoted_runs p
		JOIN forecast_runs r ON r.id = p.current_run_id
		WHERE p.model = 'WRF' AND p.grid = '1km'`).Scan(&promotedModelRun)
	if err != nil {
		t.Fatalf("read promoted run: %v", err)
	}
	if !promotedModelRun.Equal(syncFixtureModelRun) {
		t.Fatalf("expected the promoted run to match the fixture's model run, got %v", promotedModelRun)
	}
}

// assertPassTargetsSucceeded requires pass to hold want targets, each with a
// terminal successful attempt.
func assertPassTargetsSucceeded(ctx context.Context, t *testing.T, pool *pgxpool.Pool, pass forecast.PassID, want int) {
	t.Helper()
	var attemptedCount, terminalCount int
	err := pool.QueryRow(ctx, `SELECT count(*), count(*) FILTER (WHERE attempted_at IS NOT NULL AND succeeded)
		FROM forecast_sync_pass_targets WHERE pass_id = $1`, int64(pass)).Scan(&attemptedCount, &terminalCount)
	if err != nil {
		t.Fatalf("read pass targets: %v", err)
	}
	if attemptedCount != want || terminalCount != want {
		t.Fatalf("expected %d terminal successful attempts, got attempted=%d terminal=%d", want, attemptedCount, terminalCount)
	}
}

// TestForecastSyncCoordinatorGlobalFailureLeavesPriorPromotedRunCurrent
// proves that a global failure (every active
// target failing before any run identity is confirmed) never disturbs the
// already-promoted run.
func TestForecastSyncCoordinatorGlobalFailureLeavesPriorPromotedRunCurrent(t *testing.T) {
	pool := syncPool(t)
	registerSyncTarget(t, pool, "sync-global-failure-1", forecast.Point{Longitude: -8.73, Latitude: 43.43})
	registerSyncTarget(t, pool, "sync-global-failure-2", forecast.Point{Longitude: -8.74, Latitude: 43.44})
	cleanupSyncRunState(t, pool)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	firstResult, err := syncCoordinator(pool, syncFixtureServer(t)).Run(ctx)
	if err != nil {
		t.Fatalf("prior pass: %v", err)
	}
	if !firstResult.Promoted {
		t.Fatalf("expected the prior pass to promote, got %+v", firstResult)
	}

	_, err = syncCoordinator(pool, failingNumericServer(t)).Run(ctx)
	if !errors.Is(err, forecastsync.ErrNoRunIdentityConfirmed) {
		t.Fatalf("expected ErrNoRunIdentityConfirmed, got %v", err)
	}

	var promotedRunID int64
	if err := pool.QueryRow(ctx, `SELECT current_run_id FROM forecast_promoted_runs WHERE model = 'WRF' AND grid = '1km'`).Scan(&promotedRunID); err != nil {
		t.Fatalf("read promoted run: %v", err)
	}
	if promotedRunID != int64(firstResult.RunID) {
		t.Fatalf("expected the promoted run to stay at %d, got %d", firstResult.RunID, promotedRunID)
	}
}

// TestForecastSyncCoordinatorOverlapNeverMixesPromotedRun proves that
// overlapping coordinator invocations never leave
// readers observing a mixed promoted pointer: two coordinators race against
// the same active targets and candidate run, and the promoted pointer ends
// up at exactly one coherent run.
func TestForecastSyncCoordinatorOverlapNeverMixesPromotedRun(t *testing.T) {
	pool := syncPool(t)
	registerSyncTarget(t, pool, "sync-overlap-1", forecast.Point{Longitude: -8.75, Latitude: 43.45})
	registerSyncTarget(t, pool, "sync-overlap-2", forecast.Point{Longitude: -8.76, Latitude: 43.46})
	cleanupSyncRunState(t, pool)

	server := syncFixtureServer(t)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	var wg sync.WaitGroup
	errs := make([]error, 2)
	results := make([]forecastsync.SyncPassResult, 2)
	for i := range 2 {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			results[i], errs[i] = syncCoordinator(pool, server).Run(ctx)
		}(i)
	}
	wg.Wait()

	for i, err := range errs {
		if err != nil {
			t.Fatalf("coordinator %d: %v", i, err)
		}
	}
	if !results[0].Promoted && !results[1].Promoted {
		t.Fatalf("expected at least one overlapping pass to promote, got %+v %+v", results[0], results[1])
	}

	var runCount int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM forecast_runs WHERE model = 'WRF' AND grid = '1km' AND model_run = $1`, syncFixtureModelRun).Scan(&runCount); err != nil {
		t.Fatalf("count run rows: %v", err)
	}
	if runCount != 1 {
		t.Fatalf("expected get-or-create to leave exactly one run row, got %d", runCount)
	}

	var promotedModelRun time.Time
	err := pool.QueryRow(ctx, `
		SELECT r.model_run FROM forecast_promoted_runs p
		JOIN forecast_runs r ON r.id = p.current_run_id
		WHERE p.model = 'WRF' AND p.grid = '1km'`).Scan(&promotedModelRun)
	if err != nil {
		t.Fatalf("read promoted run: %v", err)
	}
	if !promotedModelRun.Equal(syncFixtureModelRun) {
		t.Fatalf("expected a coherent single promoted run, got %v", promotedModelRun)
	}
}
