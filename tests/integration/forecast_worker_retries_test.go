//go:build integration

package integration_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DeJordev/saefora/internal/forecast"
)

// TestForecastWorkerSyncPersistsRetriesMatchingLog proves the retry reporting
// path end to end:
// a numeric request retried once after a 503 is counted by the real client,
// logged by the worker, persisted on the same job and shown by admin status.
func TestForecastWorkerSyncPersistsRetriesMatchingLog(t *testing.T) {
	pool := syncPool(t)
	registerSyncTarget(t, pool, "worker-retry", forecast.Point{Longitude: -8.71, Latitude: 43.41})
	cleanupSyncRunState(t, pool)
	latestJobID := latestSyncJobID(t, pool)
	server := retryingNumericServer(t, 1)

	output := runWorkerHelper(t, server.URL)

	if !strings.Contains(output, `"outcome":"complete"`) || !strings.Contains(output, `"retries":1`) {
		t.Fatalf("expected a complete job logging one retry, got %q", output)
	}
	assertPersistedRetries(t, pool, latestJobID, "complete", 1)

	stdout, stderr, status := runForecastAdmin("status")
	if status != 0 || stderr != "" || !strings.Contains(stdout, " gaps=0 retries=1\nlast_successful:") {
		t.Fatalf("expected the completed job line to end with retries=1, status=%d stderr=%q stdout:\n%s", status, stderr, stdout)
	}
}

// TestForecastWorkerSyncKeepsRetriesOfFailedJob proves that a provider outage
// is visible: the failed job's other counts stay zero but its retries persist
// and match the worker log.
func TestForecastWorkerSyncKeepsRetriesOfFailedJob(t *testing.T) {
	pool := syncPool(t)
	registerSyncTarget(t, pool, "worker-outage", forecast.Point{Longitude: -8.71, Latitude: 43.41})
	latestJobID := latestSyncJobID(t, pool)
	t.Cleanup(func() {
		mustExec(t, pool, `DELETE FROM forecast_sync_jobs WHERE id > $1 AND run_id IS NULL`, latestJobID)
	})
	server := retryingNumericServer(t, 3)

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	output, err := workerHelperCommand(ctx, server.URL).CombinedOutput()
	if err == nil || !strings.Contains(string(output), `"outcome":"failed"`) || !strings.Contains(string(output), `"retries":2`) {
		t.Fatalf("expected a failed job logging two retries, err=%v output=%q", err, output)
	}
	assertPersistedRetries(t, pool, latestJobID, "failed", 2)
}

// retryingNumericServer answers the first failures numeric requests with a
// 503 and Retry-After: 0, so the real client retries without waiting on the
// wall clock, then serves the numeric fixture. Solar is always empty.
func retryingNumericServer(t *testing.T, failures int32) *httptest.Server {
	t.Helper()
	fixture, err := os.ReadFile("../../internal/forecast/meteosix/testdata/numeric-valid.json")
	if err != nil {
		t.Fatalf("read numeric fixture: %v", err)
	}
	var numericRequests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		if request.URL.Path == solarInfoPath {
			_, _ = writer.Write([]byte(emptySolarResponse))
			return
		}
		if numericRequests.Add(1) <= failures {
			writer.Header().Set("Retry-After", "0")
			writer.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		_, _ = writer.Write(fixture)
	}))
	t.Cleanup(server.Close)
	return server
}

func latestSyncJobID(t *testing.T, pool *pgxpool.Pool) int64 {
	t.Helper()
	var id int64
	if err := pool.QueryRow(context.Background(), `SELECT COALESCE(MAX(id), 0) FROM forecast_sync_jobs`).Scan(&id); err != nil {
		t.Fatalf("read latest job id: %v", err)
	}
	return id
}

type persistedJob struct {
	outcome string
	retries int
}

func assertPersistedRetries(t *testing.T, pool *pgxpool.Pool, after int64, outcome string, retries int) {
	t.Helper()
	var got []persistedJob
	rows, err := pool.Query(context.Background(), `SELECT outcome, retry_count FROM forecast_sync_jobs WHERE id > $1 ORDER BY id`, after)
	if err != nil {
		t.Fatalf("read new jobs: %v", err)
	}
	defer rows.Close()
	for rows.Next() {
		var job persistedJob
		if err := rows.Scan(&job.outcome, &job.retries); err != nil {
			t.Fatalf("scan job: %v", err)
		}
		got = append(got, job)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("iterate jobs: %v", err)
	}
	if want := (persistedJob{outcome: outcome, retries: retries}); len(got) != 1 || got[0] != want {
		t.Fatalf("expected one job %+v, got %+v", want, got)
	}
}
