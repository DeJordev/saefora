//go:build integration

package integration_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/url"
	"os"
	"os/exec"
	"os/signal"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/DeJordev/saefora/internal/forecast/workerapp"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestForecastWorkerPruneHelper(t *testing.T) {
	if os.Getenv("SAEFORA_WORKER_PRUNE_TEST_HELPER") != "1" {
		return
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	status := workerapp.Run(ctx, []string{"prune"}, os.Stdout, os.Stderr)
	stop()
	os.Exit(status)
}

func TestForecastWorkerPruneProcessesRepeatAndClose(t *testing.T) {
	pool := syncPool(t)
	fixture := seedPruneFixture(t, pool)
	permanentBefore := permanentPruneInventory(pruneFixturePermanentRows(t, pool, fixture))
	previousJobID := latestPruneJobID(t, pool)
	t.Cleanup(func() { mustExec(t, pool, `DELETE FROM forecast_prune_jobs WHERE id > $1`, previousJobID) })
	appName := "fc31-prune-repeat"
	first := runPruneWorkerProcess(t, appName)
	second := runPruneWorkerProcess(t, appName)
	assertCompletePruneOutput(t, first)
	assertCompletePruneOutput(t, second)
	assertPruneThenZeroRepeat(t, first, second)
	if after := permanentPruneInventory(pruneFixturePermanentRows(t, pool, fixture)); !maps.Equal(after, permanentBefore) {
		t.Fatalf("worker prune changed permanent forecast rows:\nbefore=%v\nafter=%v", permanentBefore, after)
	}
	var completed int
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM forecast_prune_jobs WHERE id > $1 AND outcome = 'complete'`, previousJobID).Scan(&completed); err != nil || completed != 2 {
		t.Fatalf("worker recorded %d complete prune jobs, err=%v; want 2", completed, err)
	}
	assertNoWorkerConnections(t, pool, appName)
}

func latestPruneJobID(t *testing.T, pool *pgxpool.Pool) int64 {
	t.Helper()
	var id int64
	if err := pool.QueryRow(context.Background(), `SELECT COALESCE(MAX(id), 0) FROM forecast_prune_jobs`).Scan(&id); err != nil {
		t.Fatalf("read existing prune jobs: %v", err)
	}
	return id
}

// assertCompletePruneOutput requires one complete prune event and no
// configuration name or database URL in output.
func assertCompletePruneOutput(t *testing.T, output string) {
	t.Helper()
	if strings.Count(output, "forecast prune finished") != 1 || !strings.Contains(output, `"outcome":"complete"`) ||
		strings.Contains(output, "METEOSIX_API_KEY") || strings.Contains(output, "DATABASE_URL") {
		t.Fatalf("unexpected prune worker output: %q", output)
	}
	assertNoDatabaseURLInOutput(t, output)
}

// assertPruneThenZeroRepeat requires the first event to report deleted raw
// responses and point generations, and the repeat to report none.
func assertPruneThenZeroRepeat(t *testing.T, first, second string) {
	t.Helper()
	var firstEvent map[string]any
	err := json.Unmarshal([]byte(strings.TrimSpace(first)), &firstEvent)
	rawCount, rawOK := firstEvent["raw_responses"].(float64)
	pointCount, pointOK := firstEvent["point_generations"].(float64)
	if err != nil || !rawOK || rawCount < 1 || !pointOK || pointCount < 1 ||
		!strings.Contains(second, `"raw_responses":0`) || !strings.Contains(second, `"point_generations":0`) {
		t.Fatalf("expected first cleanup followed by zero-count repeat, first=%q second=%q", first, second)
	}
}

func TestForecastWorkerPruneProcessCancelsAndCloses(t *testing.T) {
	pool := syncPool(t)
	appName := "fc31-prune-cancel"
	model := appName
	now := time.Now().UTC().Truncate(time.Microsecond)
	seedPruneRawResponse(t, pool, model, now, now.Add(-90*24*time.Hour-time.Microsecond))
	t.Cleanup(func() {
		mustExec(t, pool, `DELETE FROM forecast_raw_responses WHERE model = $1`, model)
		mustExec(t, pool, `DELETE FROM forecast_prune_jobs WHERE started_at >= $1`, now)
	})
	tx, err := pool.Begin(context.Background())
	if err != nil {
		t.Fatalf("begin row lock: %v", err)
	}
	defer tx.Rollback(context.Background())
	var rawID int64
	if err := tx.QueryRow(context.Background(), `SELECT id FROM forecast_raw_responses WHERE model = $1 FOR UPDATE`, model).Scan(&rawID); err != nil {
		t.Fatalf("lock expired raw response: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := pruneWorkerHelperCommand(ctx, appName)
	var output bytes.Buffer
	cmd.Stdout, cmd.Stderr = &output, &output
	if err := cmd.Start(); err != nil {
		t.Fatalf("start prune worker: %v", err)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	waitForPruneLockWait(t, ctx, pool, appName, done, &output)
	if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatalf("send SIGTERM: %v", err)
	}
	assertCanceledPruneExit(t, cmd, <-done, output.String())
	if err := tx.Rollback(context.Background()); err != nil {
		t.Fatalf("release row lock: %v", err)
	}
	assertCanceledPruneKeptState(t, pool, rawID, now)
	assertNoWorkerConnections(t, pool, appName)
}

// assertCanceledPruneExit requires exit status 1 with a safe canceled event.
func assertCanceledPruneExit(t *testing.T, cmd *exec.Cmd, err error, output string) {
	t.Helper()
	if cmd.ProcessState.ExitCode() != 1 || !strings.Contains(output, `"outcome":"canceled"`) ||
		!strings.Contains(output, `"failure_category":"canceled"`) || strings.Contains(output, "DATABASE_URL") {
		t.Fatalf("expected canceled exit 1 with safe event, err=%v output=%q", err, output)
	}
	assertNoDatabaseURLInOutput(t, output)
}

// assertCanceledPruneKeptState requires the locked response to survive and
// no prune job started since since to be left unfinished.
func assertCanceledPruneKeptState(t *testing.T, pool *pgxpool.Pool, rawID int64, since time.Time) {
	t.Helper()
	var remaining int
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM forecast_raw_responses WHERE id = $1`, rawID).Scan(&remaining); err != nil || remaining != 1 {
		t.Fatalf("canceled prune removed locked response: remaining=%d err=%v", remaining, err)
	}
	var unfinished int
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM forecast_prune_jobs WHERE started_at >= $1 AND finished_at IS NULL`, since).Scan(&unfinished); err != nil || unfinished != 0 {
		t.Fatalf("canceled worker left unfinished prune job: count=%d err=%v", unfinished, err)
	}
}

func runPruneWorkerProcess(t *testing.T, appName string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cmd := pruneWorkerHelperCommand(ctx, appName)
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("prune worker: %v; output=%q", err, output)
	}
	return string(output)
}

func pruneWorkerHelperCommand(ctx context.Context, appName string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestForecastWorkerPruneHelper$")
	databaseURL, _ := url.Parse(os.Getenv("DATABASE_URL"))
	query := databaseURL.Query()
	query.Set("application_name", appName)
	databaseURL.RawQuery = query.Encode()
	cmd.Env = replaceEnvironment(os.Environ(), map[string]string{
		"SAEFORA_WORKER_PRUNE_TEST_HELPER": "1",
		"DATABASE_URL":                     databaseURL.String(),
		"METEOSIX_API_KEY":                 "",
	})
	return cmd
}

func waitForPruneLockWait(t *testing.T, ctx context.Context, pool *pgxpool.Pool, appName string, done <-chan error, output *bytes.Buffer) {
	t.Helper()
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	for {
		var waiting int
		err := pool.QueryRow(ctx, `SELECT count(*) FROM pg_stat_activity WHERE application_name = $1 AND wait_event_type = 'Lock'`, appName).Scan(&waiting)
		if err != nil {
			t.Fatalf("inspect prune lock wait: %v", err)
		}
		if waiting > 0 {
			return
		}
		select {
		case err := <-done:
			t.Fatalf("prune worker exited before waiting on locked row: err=%v output=%q", err, output.String())
		case <-ctx.Done():
			var sessions string
			_ = pool.QueryRow(context.Background(), `SELECT COALESCE(string_agg(application_name || ':' || state || ':' || COALESCE(wait_event_type, '') || ':' || left(query, 80), E'\\n'), '') FROM pg_stat_activity WHERE application_name LIKE 'fc31-prune%'`).Scan(&sessions)
			t.Fatalf("prune worker never waited on the locked row (application_name=%q sessions=%q output=%q)", appName, sessions, output.String())
		case <-ticker.C:
		}
	}
}

func permanentPruneInventory(rows map[string]string) map[string]string {
	copy := maps.Clone(rows)
	delete(copy, "forecast_prune_jobs")
	return copy
}

// assertNoDatabaseURLInOutput probes the configured connection string and its
// password, not only the variable name, so a leaked value cannot pass.
func assertNoDatabaseURLInOutput(t *testing.T, output string) {
	t.Helper()
	raw := os.Getenv("DATABASE_URL")
	databaseURL, err := url.Parse(raw)
	if err != nil {
		t.Fatalf("parse DATABASE_URL: invalid test configuration")
	}
	probes := []string{raw, databaseURL.Host}
	if password, ok := databaseURL.User.Password(); ok && password != "" {
		probes = append(probes, password)
	}
	for _, probe := range probes {
		if probe != "" && strings.Contains(output, probe) {
			t.Fatal("prune worker output contains database connection details")
		}
	}
}

// assertNoWorkerConnections waits briefly because a backend leaves
// pg_stat_activity asynchronously after its client has exited.
func assertNoWorkerConnections(t *testing.T, pool *pgxpool.Pool, appName string) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for {
		var active int
		err := pool.QueryRow(context.Background(), `SELECT count(*) FROM pg_stat_activity WHERE application_name = $1`, appName).Scan(&active)
		if err == nil && active == 0 {
			return
		}
		if err != nil || time.Now().After(deadline) {
			t.Fatalf("worker left database sessions: active=%d err=%v", active, err)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func replaceEnvironment(environment []string, values map[string]string) []string {
	result := make([]string, 0, len(environment)+len(values))
	for _, entry := range environment {
		name, _, _ := strings.Cut(entry, "=")
		if _, replaced := values[name]; !replaced {
			result = append(result, entry)
		}
	}
	for name, value := range values {
		result = append(result, fmt.Sprintf("%s=%s", name, value))
	}
	return result
}
