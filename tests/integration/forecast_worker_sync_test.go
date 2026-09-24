//go:build integration

package integration_test

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"os/signal"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/DeJordev/saefora/internal/forecast"
	"github.com/DeJordev/saefora/internal/forecast/workerapp"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestForecastWorkerSyncHelper(t *testing.T) {
	if os.Getenv("SAEFORA_WORKER_TEST_HELPER") != "1" {
		return
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	status := workerapp.RunWithProvider(ctx, []string{"sync"}, os.Stdout, os.Stderr,
		workerapp.ProviderEndpoints{
			Numeric: os.Getenv("SAEFORA_WORKER_TEST_NUMERIC"),
			Solar:   os.Getenv("SAEFORA_WORKER_TEST_SOLAR"),
		}, &http.Client{Timeout: 5 * time.Second})
	stop()
	os.Exit(status)
}

func TestForecastWorkerSyncProcessReplaysIdempotently(t *testing.T) {
	pool := syncPool(t)
	target := registerSyncTarget(t, pool, "worker-process", forecast.Point{Longitude: -8.71, Latitude: 43.41})
	cleanupSyncRunState(t, pool)
	server := syncFixtureServer(t)

	first := runWorkerHelper(t, server.URL)
	second := runWorkerHelper(t, server.URL)
	assertCompleteSyncOutput(t, first)
	assertCompleteSyncOutput(t, second)
	assertPromotionThenReplay(t, first, second)
	assertNoSyncInputInOutput(t, first, server.URL)
	assertNoSyncInputInOutput(t, second, server.URL)

	var values, jobs int
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM forecast_values WHERE target_revision_id = $1`, int64(target.Revision)).Scan(&values); err != nil {
		t.Fatalf("count archived values: %v", err)
	}
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM forecast_sync_jobs WHERE run_id IN (
		SELECT id FROM forecast_runs WHERE model_run = $1) AND outcome = 'complete'`, syncFixtureModelRun).Scan(&jobs); err != nil {
		t.Fatalf("count terminal jobs: %v", err)
	}
	if values != 9 || jobs != 2 {
		t.Fatalf("expected 9 values and 2 terminal jobs, got values=%d jobs=%d", values, jobs)
	}
}

func assertCompleteSyncOutput(t *testing.T, output string) {
	t.Helper()
	if !strings.Contains(output, `"outcome":"complete"`) || strings.Count(output, "forecast sync finished") != 1 {
		t.Fatalf("unexpected worker result: %q", output)
	}
}

// assertPromotionThenReplay requires the first run to promote and report
// both run labels, and its replay to promote nothing and report only the
// observed run.
func assertPromotionThenReplay(t *testing.T, first, second string) {
	t.Helper()
	if !strings.Contains(first, `"promoted":true`) || !strings.Contains(second, `"promoted":false`) {
		t.Fatalf("expected promotion then replay, first=%q second=%q", first, second)
	}
	if !strings.Contains(first, `"observed_run":`) || !strings.Contains(first, `"promoted_run":`) ||
		!strings.Contains(second, `"observed_run":`) || strings.Contains(second, `"promoted_run":`) {
		t.Fatalf("unexpected run labels, first=%q second=%q", first, second)
	}
}

// assertNoSyncInputInOutput requires output to omit the target coordinate,
// the provider key and the provider URL.
func assertNoSyncInputInOutput(t *testing.T, output, providerURL string) {
	t.Helper()
	if strings.Contains(output, "-8.71") || strings.Contains(output, "test-placeholder") || strings.Contains(output, providerURL) {
		t.Fatalf("worker output exposed input or provider detail: %q", output)
	}
}

func TestForecastWorkerSyncProcessCancelsAndCloses(t *testing.T) {
	for _, sig := range []os.Signal{os.Interrupt, syscall.SIGTERM} {
		t.Run(sig.String(), func(t *testing.T) { testWorkerCancellation(t, sig) })
	}
}

func testWorkerCancellation(t *testing.T, sig os.Signal) {
	pool := syncPool(t)
	registerSyncTarget(t, pool, "worker-cancel-"+sig.String(), forecast.Point{Longitude: -8.71, Latitude: 43.41})
	latestJobID := latestSyncJobID(t, pool)
	t.Cleanup(func() {
		mustExec(t, pool, `DELETE FROM forecast_sync_jobs WHERE id > $1 AND run_id IS NULL`, latestJobID)
	})

	requestStarted := make(chan struct{}, 1)
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		requestStarted <- struct{}{}
		<-request.Context().Done()
	}))
	t.Cleanup(server.Close)
	applicationName := "fc21-worker-cancel-" + sig.String()
	setDatabaseApplicationName(t, applicationName)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := workerHelperCommand(ctx, server.URL)
	var output bytes.Buffer
	cmd.Stdout = &output
	cmd.Stderr = &output
	if err := cmd.Start(); err != nil {
		t.Fatalf("start worker: %v", err)
	}
	select {
	case <-requestStarted:
	case <-ctx.Done():
		t.Fatal("worker never requested the numeric fixture")
	}
	if err := cmd.Process.Signal(sig); err != nil {
		t.Fatalf("signal worker: %v", err)
	}
	err := cmd.Wait()
	if cmd.ProcessState.ExitCode() != 1 || !strings.Contains(output.String(), `"outcome":"canceled"`) ||
		!strings.Contains(output.String(), `"failure_category":"canceled"`) {
		t.Fatalf("expected exit 1 with canceled event, err=%v output=%q", err, output.String())
	}
	assertCanceledSyncClosed(t, pool, applicationName, latestJobID)
}

// setDatabaseApplicationName points DATABASE_URL, for the rest of the test,
// at the same database under applicationName.
func setDatabaseApplicationName(t *testing.T, applicationName string) {
	t.Helper()
	databaseURL, err := url.Parse(os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatalf("parse local database URL: %v", err)
	}
	query := databaseURL.Query()
	query.Set("application_name", applicationName)
	databaseURL.RawQuery = query.Encode()
	t.Setenv("DATABASE_URL", databaseURL.String())
}

// assertCanceledSyncClosed requires no open session under applicationName
// and exactly one canceled job after latestJobID.
func assertCanceledSyncClosed(t *testing.T, pool *pgxpool.Pool, applicationName string, latestJobID int64) {
	t.Helper()
	var active, canceledJobs int
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM pg_stat_activity WHERE application_name = $1`, applicationName).Scan(&active); err != nil {
		t.Fatalf("count worker connections: %v", err)
	}
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM forecast_sync_jobs WHERE id > $1 AND outcome = 'canceled'`, latestJobID).Scan(&canceledJobs); err != nil {
		t.Fatalf("count canceled jobs: %v", err)
	}
	if active != 0 || canceledJobs != 1 {
		t.Fatalf("expected closed pool and one canceled summary, active=%d jobs=%d", active, canceledJobs)
	}
}

func runWorkerHelper(t *testing.T, baseURL string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cmd := workerHelperCommand(ctx, baseURL)
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("worker helper: %v; output=%q", err, output)
	}
	return string(output)
}

func workerHelperCommand(ctx context.Context, baseURL string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestForecastWorkerSyncHelper$")
	keyName := "METEOSIX_API_KEY"
	cmd.Env = append(os.Environ(),
		"SAEFORA_WORKER_TEST_HELPER=1",
		"SAEFORA_WORKER_TEST_NUMERIC="+baseURL+"/apiv5/getNumericForecastInfo",
		"SAEFORA_WORKER_TEST_SOLAR="+baseURL+"/apiv5/getSolarInfo",
		keyName+"="+strings.Join([]string{"test", "placeholder"}, "-"),
	)
	return cmd
}
