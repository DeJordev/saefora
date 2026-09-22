package workerapp

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/DeJordev/saefora/internal/forecast"
	"github.com/DeJordev/saefora/internal/forecast/config"
	"github.com/DeJordev/saefora/internal/forecast/operations"
	forecastsync "github.com/DeJordev/saefora/internal/forecast/sync"
)

func TestForecastSyncHelpNeedsNoConfiguration(t *testing.T) {
	for _, args := range [][]string{{}, {"--help"}, {"sync", "--help"}} {
		var stdout, stderr bytes.Buffer
		status := run(context.Background(), args, &stdout, &stderr,
			func() (config.Provider, error) { t.Fatal("help loaded configuration"); return config.Provider{}, nil },
			func(context.Context, config.Provider) (forecastsync.SyncPassResult, error) {
				t.Fatal("help executed sync")
				return forecastsync.SyncPassResult{}, nil
			})
		if status != 0 || !strings.Contains(stdout.String(), "sync") || stderr.Len() != 0 {
			t.Fatalf("args=%v status=%d stdout=%q stderr=%q", args, status, stdout.String(), stderr.String())
		}
	}
}

func TestForecastSyncRejectsArgumentsBeforeConfiguration(t *testing.T) {
	for _, args := range [][]string{{"unknown"}, {"sync", "extra"}, {"sync", "--unknown"}} {
		var stdout, stderr bytes.Buffer
		status := run(context.Background(), args, &stdout, &stderr,
			func() (config.Provider, error) {
				t.Fatal("invalid arguments loaded configuration")
				return config.Provider{}, nil
			}, nil)
		if status != 2 || stdout.Len() != 0 || !strings.Contains(stderr.String(), "error:") {
			t.Fatalf("args=%v status=%d stdout=%q stderr=%q", args, status, stdout.String(), stderr.String())
		}
	}
}

func TestForecastSyncReportsMissingConfigurationWithoutExecuting(t *testing.T) {
	var stdout, stderr bytes.Buffer
	status := run(context.Background(), []string{"sync"}, &stdout, &stderr,
		func() (config.Provider, error) {
			return config.Provider{}, config.MissingVariableError{Variable: "METEOSIX_API_KEY"}
		},
		func(context.Context, config.Provider) (forecastsync.SyncPassResult, error) {
			t.Fatal("missing configuration executed sync")
			return forecastsync.SyncPassResult{}, nil
		})
	if status != 2 || stdout.Len() != 0 || !strings.Contains(stderr.String(), "METEOSIX_API_KEY") {
		t.Fatalf("status=%d stdout=%q stderr=%q", status, stdout.String(), stderr.String())
	}
}

func TestForecastSyncCompletedPartialPassExitsZeroWithSafeLog(t *testing.T) {
	var stdout, stderr bytes.Buffer
	result := forecastsync.SyncPassResult{
		RunID: 3, ObservedRunID: 5, Promoted: true, Retries: 2,
		Attempts: []forecastsync.SyncTargetAttempt{
			{Result: forecast.IngestTargetResult{NumericValues: 2, Absences: 1}},
			{Err: errors.New("secret-provider-detail")},
		},
	}
	status := run(context.Background(), []string{"sync"}, &stdout, &stderr,
		func() (config.Provider, error) { return config.Provider{}, nil },
		func(context.Context, config.Provider) (forecastsync.SyncPassResult, error) { return result, nil })
	if status != 0 || stdout.Len() != 0 || strings.Count(stderr.String(), "\n") != 1 {
		t.Fatalf("status=%d stdout=%q stderr=%q", status, stdout.String(), stderr.String())
	}
	for _, want := range []string{`"outcome":"partial"`, `"observed_run":5`, `"promoted_run":3`, `"targets":2`, `"values":2`, `"absences":1`, `"retries":2`} {
		if !strings.Contains(stderr.String(), want) {
			t.Errorf("missing %s in %q", want, stderr.String())
		}
	}
	if strings.Contains(stderr.String(), "secret-provider-detail") {
		t.Fatalf("log leaked provider detail: %q", stderr.String())
	}
}

func TestForecastSyncOperationalFailureExitsOneWithoutRawError(t *testing.T) {
	var stdout, stderr bytes.Buffer
	status := run(context.Background(), []string{"sync"}, &stdout, &stderr,
		func() (config.Provider, error) { return config.Provider{}, nil },
		func(context.Context, config.Provider) (forecastsync.SyncPassResult, error) {
			return forecastsync.SyncPassResult{Retries: 6}, errors.New("secret-database-url")
		})
	if status != 1 || stdout.Len() != 0 || strings.Count(stderr.String(), "\n") != 1 || strings.Contains(stderr.String(), "secret-database-url") {
		t.Fatalf("status=%d stdout=%q stderr=%q", status, stdout.String(), stderr.String())
	}
	if !strings.Contains(stderr.String(), `"retries":6`) {
		t.Fatalf("expected a failed job to log its retries, got %q", stderr.String())
	}
}

func TestForecastSyncNoTargetsExitsZeroWithoutRunIdentity(t *testing.T) {
	var stdout, stderr bytes.Buffer
	status := run(context.Background(), []string{"sync"}, &stdout, &stderr,
		func() (config.Provider, error) { return config.Provider{}, nil },
		func(context.Context, config.Provider) (forecastsync.SyncPassResult, error) {
			return forecastsync.SyncPassResult{}, nil
		})
	if status != 0 || stdout.Len() != 0 || !strings.Contains(stderr.String(), `"outcome":"no_targets"`) {
		t.Fatalf("status=%d stdout=%q stderr=%q", status, stdout.String(), stderr.String())
	}
	if strings.Contains(stderr.String(), "observed_run") || strings.Contains(stderr.String(), "promoted_run") {
		t.Fatalf("no-target event exposed a run identity: %q", stderr.String())
	}
}

func TestForecastSyncSummaryFailureExitsOneAfterPromotion(t *testing.T) {
	var stdout, stderr bytes.Buffer
	result := forecastsync.SyncPassResult{RunID: 3, ObservedRunID: 3, Promoted: true}
	status := run(context.Background(), []string{"sync"}, &stdout, &stderr,
		func() (config.Provider, error) { return config.Provider{}, nil },
		func(context.Context, config.Provider) (forecastsync.SyncPassResult, error) {
			return result, fmt.Errorf("finish job: %w: %w", operations.ErrPersistence, errors.New("secret-summary-write-failure"))
		})
	if status != 1 || stdout.Len() != 0 || !strings.Contains(stderr.String(), `"outcome":"failed"`) ||
		!strings.Contains(stderr.String(), `"failure_category":"persistence"`) || strings.Contains(stderr.String(), "secret-summary-write-failure") {
		t.Fatalf("status=%d stdout=%q stderr=%q", status, stdout.String(), stderr.String())
	}
}

func TestForecastSyncFailureReportsPersistedCategory(t *testing.T) {
	cases := []struct {
		name         string
		err          error
		wantOutcome  string
		wantCategory string
	}{
		{"run identity", fmt.Errorf("sync: %w", forecastsync.ErrNoRunIdentityConfirmed), "failed", "run_identity"},
		{"persistence", fmt.Errorf("sync: %w: db", operations.ErrPersistence), "failed", "persistence"},
		{"provider", errors.New("transport failed"), "failed", "provider"},
		{"canceled", fmt.Errorf("sync: %w", context.Canceled), "canceled", "canceled"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			status := run(context.Background(), []string{"sync"}, &stdout, &stderr,
				func() (config.Provider, error) { return config.Provider{}, nil },
				func(context.Context, config.Provider) (forecastsync.SyncPassResult, error) {
					return forecastsync.SyncPassResult{}, tc.err
				})
			want := fmt.Sprintf(`"outcome":%q`, tc.wantOutcome)
			wantCategory := fmt.Sprintf(`"failure_category":%q`, tc.wantCategory)
			if status != 1 || !strings.Contains(stderr.String(), want) || !strings.Contains(stderr.String(), wantCategory) {
				t.Fatalf("status=%d stderr=%q, want %s and %s", status, stderr.String(), want, wantCategory)
			}
		})
	}
}

func TestForecastSyncDatabaseSetupFailureIsPersistence(t *testing.T) {
	key := config.APIKey(strings.Join([]string{"test", "placeholder"}, "-"))
	cfg := config.Provider{Database: config.Database{URL: "://not-a-database-url"}, APIKey: key}
	endpoints := ProviderEndpoints{Numeric: "http://127.0.0.1/apiv5/getNumericForecastInfo", Solar: "http://127.0.0.1/apiv5/getSolarInfo"}

	_, err := executeSyncAt(context.Background(), cfg, endpoints, &http.Client{Timeout: time.Second})
	if !errors.Is(err, operations.ErrPersistence) || strings.Contains(err.Error(), "not-a-database-url") {
		t.Fatalf("expected safe persistence failure, got %v", err)
	}
}
