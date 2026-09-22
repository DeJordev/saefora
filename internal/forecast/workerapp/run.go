// Package workerapp composes the one-shot forecast worker command.
package workerapp

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"time"

	"github.com/DeJordev/saefora/internal/forecast/config"
	"github.com/DeJordev/saefora/internal/forecast/operations"
	forecastsync "github.com/DeJordev/saefora/internal/forecast/sync"
)

type loadProvider func() (config.Provider, error)
type executeSync func(context.Context, config.Provider) (forecastsync.SyncPassResult, error)

// Run executes one forecast worker command using production configuration and
// adapters. Help and argument validation complete before any provider or
// database resource is opened.
func Run(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	return RunWithProvider(ctx, args, stdout, stderr,
		ProviderEndpoints{Numeric: numericEndpoint, Solar: solarEndpoint},
		&http.Client{Timeout: 30 * time.Second})
}

func run(ctx context.Context, args []string, stdout, stderr io.Writer, load loadProvider, execute executeSync) int {
	if len(args) == 0 || (len(args) == 1 && args[0] == "--help") {
		printForecastHelp(stdout)
		return 0
	}
	if args[0] != "sync" || len(args) > 2 || (len(args) == 2 && args[1] != "--help") {
		fmt.Fprintln(stderr, "error: unsupported forecast worker command or argument")
		printForecastHelp(stderr)
		return 2
	}
	if len(args) == 2 {
		printSyncHelp(stdout)
		return 0
	}

	cfg, err := load()
	if err != nil {
		var missing config.MissingVariableError
		if errors.As(err, &missing) {
			fmt.Fprintf(stderr, "error: %v\n", missing)
		} else {
			fmt.Fprintln(stderr, "error: invalid forecast configuration")
		}
		return 2
	}

	started := time.Now()
	result, err := execute(ctx, cfg)
	if err != nil && ctx.Err() != nil {
		err = errors.Join(err, ctx.Err())
	}
	logOutcome(stderr, result, err, time.Since(started))
	if err != nil {
		return 1
	}
	return 0
}

func logOutcome(writer io.Writer, result forecastsync.SyncPassResult, runErr error, duration time.Duration) {
	counts := summarizeAttempts(result)
	outcome := terminalOutcome(result, runErr, counts.absences)
	attrs := []any{
		"outcome", outcome,
		"promoted", result.Promoted,
		"targets", len(result.Attempts),
		"succeeded", result.Succeeded(),
		"failed", result.Failed(),
		"values", counts.values,
		"absences", counts.absences,
		"rejected", counts.rejected,
		"corrections", counts.corrections,
		"gaps", result.Gaps,
		"duration_ms", duration.Milliseconds(),
	}
	if runErr != nil {
		category := operations.FailureUnknown
		if outcome == operations.SyncOutcomeCanceled {
			category = operations.FailureCanceled
		}
		attrs = append(attrs, "failure_category", category)
	}
	if result.ObservedRunID != 0 {
		attrs = append(attrs, "observed_run", result.ObservedRunID)
	}
	if result.Promoted {
		attrs = append(attrs, "promoted_run", result.RunID)
	}
	slog.New(slog.NewJSONHandler(writer, nil)).Info("forecast sync finished", attrs...)
}

func terminalOutcome(result forecastsync.SyncPassResult, runErr error, absences int) operations.SyncOutcome {
	if runErr != nil {
		if errors.Is(runErr, context.Canceled) || errors.Is(runErr, context.DeadlineExceeded) {
			return operations.SyncOutcomeCanceled
		}
		return operations.SyncOutcomeFailed
	}
	if len(result.Attempts) == 0 {
		return operations.SyncOutcomeNoTargets
	}
	if result.Failed() > 0 || absences > 0 {
		return operations.SyncOutcomePartial
	}
	return operations.SyncOutcomeComplete
}

type attemptCounts struct {
	values, absences, rejected, corrections int
}

func summarizeAttempts(result forecastsync.SyncPassResult) attemptCounts {
	var counts attemptCounts
	for _, attempt := range result.Attempts {
		counts.values += attempt.Result.NumericValues + attempt.Result.SkyConditions
		counts.absences += attempt.Result.Absences
		counts.rejected += attempt.Result.Rejected
		counts.corrections += attempt.Result.Corrections
	}
	return counts
}

func printForecastHelp(writer io.Writer) {
	fmt.Fprint(writer, "Usage: worker forecast <command>\n\nCommands:\n  sync   Ingest one monitored forecast run\n")
}

func printSyncHelp(writer io.Writer) {
	fmt.Fprint(writer, "Usage: worker forecast sync [--help]\n\nRequires DATABASE_URL and METEOSIX_API_KEY.\n")
}
