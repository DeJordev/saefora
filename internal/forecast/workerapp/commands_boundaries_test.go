package workerapp

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/DeJordev/saefora/internal/forecast/config"
	"github.com/DeJordev/saefora/internal/forecast/prune"
	forecastsync "github.com/DeJordev/saefora/internal/forecast/sync"
)

// TestForecastCommandsHideInvalidConfigurationDetail covers a configuration
// error that is not a missing variable: both commands exit 2 with a generic
// message and never echo the cause.
func TestForecastCommandsHideInvalidConfigurationDetail(t *testing.T) {
	invalid := errors.New("postgres://secret is malformed")
	commands := map[string]func(stdout, stderr *bytes.Buffer) int{
		"sync": func(stdout, stderr *bytes.Buffer) int {
			return run(context.Background(), []string{"sync"}, stdout, stderr,
				func() (config.Provider, error) { return config.Provider{}, invalid },
				func(context.Context, config.Provider) (forecastsync.SyncPassResult, error) {
					t.Fatal("invalid configuration executed sync")
					return forecastsync.SyncPassResult{}, nil
				})
		},
		"prune": func(stdout, stderr *bytes.Buffer) int {
			return runPrune(context.Background(), nil, stdout, stderr,
				func() (config.Database, error) { return config.Database{}, invalid },
				func(context.Context, config.Database) (prune.Summary, error) {
					t.Fatal("invalid configuration executed prune")
					return prune.Summary{}, nil
				})
		},
	}
	for name, command := range commands {
		t.Run(name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			status := command(&stdout, &stderr)
			if status != 2 || stdout.Len() != 0 || stderr.String() != "error: invalid forecast configuration\n" {
				t.Fatalf("status=%d stdout=%q stderr=%q", status, stdout.String(), stderr.String())
			}
		})
	}
}

func TestForecastSyncClassifiesAnInterruptedFailureAsCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	var stdout, stderr bytes.Buffer
	status := run(ctx, []string{"sync"}, &stdout, &stderr,
		func() (config.Provider, error) { return config.Provider{}, nil },
		func(context.Context, config.Provider) (forecastsync.SyncPassResult, error) {
			cancel()
			return forecastsync.SyncPassResult{}, errors.New("connection closed")
		})
	if status != 1 || !strings.Contains(stderr.String(), `"outcome":"canceled"`) || !strings.Contains(stderr.String(), `"failure_category":"canceled"`) {
		t.Fatalf("status=%d stderr=%q", status, stderr.String())
	}
}

func TestForecastPruneNeverLogsAnUnsafeSummary(t *testing.T) {
	started := time.Date(2026, 9, 23, 12, 0, 0, 0, time.UTC)
	complete := prune.Summary{StartedAt: started, FinishedAt: started.Add(time.Millisecond), Outcome: prune.OutcomeComplete, RawResponses: 3, PointGenerations: 2}
	cases := []struct {
		name     string
		canceled bool
		summary  prune.Summary
		want     []string
	}{
		{"interrupted after a complete summary", true, complete, []string{`"outcome":"canceled"`, `"failure_category":"canceled"`, `"raw_responses":0`, `"point_generations":0`}},
		{"error without a summary", false, prune.Summary{}, []string{`"outcome":"failed"`, `"failure_category":"persistence"`}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			var stdout, stderr bytes.Buffer
			status := runPrune(ctx, nil, &stdout, &stderr,
				func() (config.Database, error) { return config.Database{}, nil },
				func(context.Context, config.Database) (prune.Summary, error) {
					if tc.canceled {
						cancel()
					}
					return tc.summary, errors.New("finish error")
				})
			if status != 1 {
				t.Fatalf("status=%d, want 1", status)
			}
			for _, field := range tc.want {
				if !strings.Contains(stderr.String(), field) {
					t.Fatalf("event missing %s: %q", field, stderr.String())
				}
			}
		})
	}
}
