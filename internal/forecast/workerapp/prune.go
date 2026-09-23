package workerapp

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"

	"github.com/DeJordev/saefora/internal/forecast/config"
	"github.com/DeJordev/saefora/internal/forecast/prune"
)

type loadPruneDatabase func() (config.Database, error)
type executePrune func(context.Context, config.Database) (prune.Summary, error)

func runPrune(ctx context.Context, args []string, stdout, stderr io.Writer, load loadPruneDatabase, execute executePrune) int {
	if len(args) > 0 && args[0] == "prune" {
		args = args[1:]
	}
	if len(args) == 1 && args[0] == "--help" {
		printPruneHelp(stdout)
		return 0
	}
	if len(args) != 0 || load == nil || execute == nil {
		fmt.Fprintln(stderr, "error: unsupported forecast prune command or argument")
		printPruneHelp(stderr)
		return 2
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

	summary, err := execute(ctx, cfg)
	if err != nil && summary.Outcome == prune.OutcomeComplete {
		summary.Outcome, summary.FailureCategory = prune.OutcomeFailed, prune.FailurePersistence
		if ctx.Err() != nil {
			summary.Outcome, summary.FailureCategory = prune.OutcomeCanceled, prune.FailureCanceled
		}
		summary.RawResponses, summary.PointGenerations = 0, 0
	}
	if summary.Outcome == "" {
		summary.Outcome, summary.FailureCategory = prune.OutcomeFailed, prune.FailurePersistence
	}
	logPruneOutcome(stderr, summary)
	if err != nil {
		return 1
	}
	return 0
}

func logPruneOutcome(writer io.Writer, summary prune.Summary) {
	attrs := []any{
		"outcome", summary.Outcome,
		"raw_responses", summary.RawResponses,
		"point_generations", summary.PointGenerations,
		"duration_ms", summary.FinishedAt.Sub(summary.StartedAt).Milliseconds(),
	}
	if summary.Outcome != prune.OutcomeComplete {
		attrs = append(attrs, "failure_category", summary.FailureCategory)
	}
	slog.New(slog.NewJSONHandler(writer, nil)).Info("forecast prune finished", attrs...)
}

func printPruneHelp(writer io.Writer) {
	fmt.Fprint(writer, "Usage: worker forecast prune [--help]\n\nRequires DATABASE_URL only. Removes expired monitored raw responses and obsolete point-cache generations.\n")
}
