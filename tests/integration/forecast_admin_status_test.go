//go:build integration

package integration_test

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/DeJordev/saefora/internal/forecast"
)

// TestForecastStatusAfterWorkerSync proves Checkpoint E.2 end to end: a real
// worker process syncs fixture-backed data, then "admin forecast status"
// reports the promoted run and that completed job without exposing the
// target coordinate or connection detail.
func TestForecastStatusAfterWorkerSync(t *testing.T) {
	pool := syncPool(t)
	registerSyncTarget(t, pool, "admin-status", forecast.Point{Longitude: -8.71, Latitude: 43.41})
	cleanupSyncRunState(t, pool)
	server := syncFixtureServer(t)

	runWorkerHelper(t, server.URL)

	var runID, jobID int64
	if err := pool.QueryRow(context.Background(), `SELECT r.id, j.id FROM forecast_sync_jobs j
		JOIN forecast_runs r ON r.id = j.run_id
		WHERE r.model = 'WRF' AND r.grid = '1km' AND r.model_run = $1`, syncFixtureModelRun).Scan(&runID, &jobID); err != nil {
		t.Fatalf("read synced job: %v", err)
	}

	stdout, stderr, status := runForecastAdmin("status")

	if status != 0 || stderr != "" {
		t.Fatalf("expected status 0 without diagnostics, got %d; stderr=%q", status, stderr)
	}
	modelRun := syncFixtureModelRun.Format("2006-01-02T15:04:05Z")
	for _, want := range []string{
		fmt.Sprintf("run: WRF/1km observed=%d (%s) promoted=%d (%s)\n", runID, modelRun, runID, modelRun),
		fmt.Sprintf("last_completed: job=%d outcome=complete failure=- run=%d ", jobID, runID),
		fmt.Sprintf("last_successful: job=%d outcome=complete ", jobID),
		"targets=1 succeeded=1 failed=0 ",
	} {
		if !strings.Contains(stdout, want) {
			t.Fatalf("expected status to contain %q, got:\n%s", want, stdout)
		}
	}
	if strings.Contains(stdout, "unfinished:") || strings.Contains(stdout, "-8.71") || strings.Contains(stdout, "43.41") {
		t.Fatalf("status reported an unfinished job or a coordinate:\n%s", stdout)
	}
}

// TestForecastStatusReportsUnreachableDatabaseSafely proves the database
// failure path exits 1 with the fixed message and no connection detail.
func TestForecastStatusReportsUnreachableDatabaseSafely(t *testing.T) {
	unreachable := "postgres://status-user:status-secret@127.0.0.1:1/saefora?sslmode=disable&connect_timeout=2"
	t.Setenv("DATABASE_URL", unreachable)

	stdout, stderr, status := runForecastAdmin("status")

	if status != 1 || stdout != "" {
		t.Fatalf("expected status 1 without output, got %d; stdout=%q", status, stdout)
	}
	if stderr != "error: read forecast status failed: check that PostgreSQL is reachable and migrated\n" {
		t.Fatalf("expected the fixed safe message, got %q", stderr)
	}
}
