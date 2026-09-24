package workerapp

import (
	"context"
	"fmt"
	"io"
	"log/slog"

	"github.com/DeJordev/saefora/internal/forecast/config"
	"github.com/DeJordev/saefora/internal/forecast/prune"
)

type loadPruneDatabase func() (config.Database, error)
type executePrune func(context.Context, config.Database) (prune.Summary, error)

func runPrune(ctx context.Context, args []string, stdout, stderr io.Writer, load loadPruneDatabase, execute executePrune) int {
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
		reportConfigurationError(stderr, err)
		return 2
	}

	summary, err := execute(ctx, cfg)
	logPruneOutcome(stderr, safePruneSummary(ctx, summary, err))
	if err != nil {
		return 1
	}
	return 0
}

// safePruneSummary returns the summary to log. An error never logs a
// complete outcome or its deletion counts, and a missing outcome is logged
// as a persistence failure.
func safePruneSummary(ctx context.Context, summary prune.Summary, err error) prune.Summary {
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
	return summary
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
