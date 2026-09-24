package workerapp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"maps"
	"strings"
	"testing"
	"time"

	"github.com/DeJordev/saefora/internal/forecast/config"
	"github.com/DeJordev/saefora/internal/forecast/prune"
)

func TestForecastPruneHelpNeedsNoConfiguration(t *testing.T) {
	for _, args := range [][]string{{"--help"}} {
		var stdout, stderr bytes.Buffer
		status := runPrune(context.Background(), args, &stdout, &stderr,
			func() (config.Database, error) { t.Fatal("help loaded configuration"); return config.Database{}, nil },
			nil)
		if status != 0 || !strings.Contains(stdout.String(), "DATABASE_URL") || stderr.Len() != 0 {
			t.Fatalf("args=%v status=%d stdout=%q stderr=%q", args, status, stdout.String(), stderr.String())
		}
	}
}

func TestForecastPruneRejectsArgumentsBeforeConfiguration(t *testing.T) {
	for _, args := range [][]string{{"extra"}, {"--unknown"}} {
		var stdout, stderr bytes.Buffer
		status := runPrune(context.Background(), args, &stdout, &stderr,
			func() (config.Database, error) {
				t.Fatal("invalid arguments loaded configuration")
				return config.Database{}, nil
			}, nil)
		if status != 2 || stdout.Len() != 0 || !strings.Contains(stderr.String(), "error:") {
			t.Fatalf("args=%v status=%d stdout=%q stderr=%q", args, status, stdout.String(), stderr.String())
		}
	}
}

func TestForecastPruneDatabaseConfigurationErrorExitsTwoSafely(t *testing.T) {
	var stdout, stderr bytes.Buffer
	status := runPrune(context.Background(), nil, &stdout, &stderr,
		func() (config.Database, error) {
			return config.Database{}, config.MissingVariableError{Variable: "DATABASE_URL"}
		}, func(context.Context, config.Database) (prune.Summary, error) {
			t.Fatal("missing database configuration executed prune")
			return prune.Summary{}, nil
		})
	if status != 2 || stdout.Len() != 0 || !strings.Contains(stderr.String(), "DATABASE_URL") || strings.Contains(stderr.String(), "secret") {
		t.Fatalf("status=%d stdout=%q stderr=%q", status, stdout.String(), stderr.String())
	}
}

func TestForecastPruneLogsOnlySafeTerminalSummary(t *testing.T) {
	started := time.Date(2026, 9, 23, 12, 0, 0, 0, time.UTC)
	var stdout, stderr bytes.Buffer
	summary := prune.Summary{StartedAt: started, FinishedAt: started.Add(25 * time.Millisecond), Outcome: prune.OutcomeComplete, RawResponses: 4, PointGenerations: 2}
	status := runPrune(context.Background(), nil, &stdout, &stderr,
		func() (config.Database, error) { return config.Database{URL: "postgres://secret"}, nil },
		func(context.Context, config.Database) (prune.Summary, error) { return summary, nil })
	if status != 0 || stdout.Len() != 0 || strings.Count(stderr.String(), "\n") != 1 {
		t.Fatalf("status=%d stdout=%q stderr=%q", status, stdout.String(), stderr.String())
	}
	for _, field := range []string{`"msg":"forecast prune finished"`, `"outcome":"complete"`, `"raw_responses":4`, `"point_generations":2`, `"duration_ms":25`} {
		if !strings.Contains(stderr.String(), field) {
			t.Errorf("event missing %s: %q", field, stderr.String())
		}
	}
	for _, forbidden := range []string{"database_url", "secret", "failure_category", "job_id", "cutoff"} {
		if strings.Contains(stderr.String(), forbidden) {
			t.Errorf("event contains forbidden %q: %q", forbidden, stderr.String())
		}
	}
	assertEventFields(t, stderr.Bytes(), map[string]any{"outcome": "complete", "raw_responses": float64(4), "point_generations": float64(2), "duration_ms": float64(25)})
}

// assertEventFields checks the single JSON log event carries exactly want
// besides slog's time, level and msg.
func assertEventFields(t *testing.T, log []byte, want map[string]any) {
	t.Helper()
	var event map[string]any
	if err := json.Unmarshal(bytes.TrimSpace(log), &event); err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{"time", "level", "msg"} {
		delete(event, field)
	}
	if !maps.Equal(event, want) {
		t.Fatalf("event fields = %v, want exactly %v", event, want)
	}
}

func TestForecastPruneFailureExitsOneWithSafeCategory(t *testing.T) {
	var stdout, stderr bytes.Buffer
	started := time.Now().UTC()
	summary := prune.Summary{StartedAt: started, FinishedAt: started.Add(time.Millisecond), Outcome: prune.OutcomeFailed, FailureCategory: prune.FailurePersistence}
	status := runPrune(context.Background(), nil, &stdout, &stderr,
		func() (config.Database, error) { return config.Database{}, nil },
		func(context.Context, config.Database) (prune.Summary, error) {
			return summary, errors.New("secret database url")
		})
	if status != 1 || stdout.Len() != 0 || !strings.Contains(stderr.String(), `"failure_category":"persistence"`) || strings.Contains(stderr.String(), "secret database url") {
		t.Fatalf("status=%d stdout=%q stderr=%q", status, stdout.String(), stderr.String())
	}
}

func TestForecastPruneErrorCannotLogSuccessfulSummary(t *testing.T) {
	var stdout, stderr bytes.Buffer
	started := time.Now().UTC()
	summary := prune.Summary{StartedAt: started, FinishedAt: started.Add(time.Millisecond), Outcome: prune.OutcomeComplete, RawResponses: 3, PointGenerations: 2}
	status := runPrune(context.Background(), nil, &stdout, &stderr,
		func() (config.Database, error) { return config.Database{}, nil },
		func(context.Context, config.Database) (prune.Summary, error) {
			return summary, errors.New("finish error")
		})
	if status != 1 || !strings.Contains(stderr.String(), `"outcome":"failed"`) || !strings.Contains(stderr.String(), `"failure_category":"persistence"`) ||
		!strings.Contains(stderr.String(), `"raw_responses":0`) || !strings.Contains(stderr.String(), `"point_generations":0`) {
		t.Fatalf("status=%d stderr=%q; operational error must not report successful deletions", status, stderr.String())
	}
}
