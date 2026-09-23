package adminapp

import (
	"context"
	"flag"
	"fmt"
	"io"
	"strconv"
	"time"

	"github.com/DeJordev/saefora/internal/forecast"
	"github.com/DeJordev/saefora/internal/forecast/operations"
)

// statusReadTimeout bounds the status read so an unreachable database fails
// the command instead of hanging it.
const statusReadTimeout = 10 * time.Second

// connectStatusFunc opens the status reader and returns a function that
// releases it, or a safe configuration error.
type connectStatusFunc func() (operations.StatusReader, func(), error)

// runStatus prints the persisted operational status. A read failure is
// reported with a fixed message because the driver error may carry
// connection detail.
func runStatus(parent context.Context, args []string, stdout, stderr io.Writer, connect connectStatusFunc) int {
	fs := flag.NewFlagSet("forecast status", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	if status, handled := parseFlags(fs, args, stdout, stderr, printStatusHelp); handled {
		return status
	}

	reader, closeReader, err := connect()
	if err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return exitUsage
	}
	defer closeReader()

	ctx, cancel := context.WithTimeout(parent, statusReadTimeout)
	defer cancel()
	status, err := reader.ReadStatus(ctx)
	if err != nil {
		fmt.Fprintln(stderr, "error: read forecast status failed: check that PostgreSQL is reachable and migrated")
		return exitFailure
	}
	writeStatus(stdout, status)
	return exitSuccess
}

// writeStatus renders status as stable "key: value" lines. Every field is a
// closed category, identifier, count or UTC timestamp; none is a coordinate,
// credential or free-form error.
func writeStatus(w io.Writer, status operations.OperationalStatus) {
	if len(status.Runs) == 0 {
		fmt.Fprintln(w, "run: none")
	}
	for _, run := range status.Runs {
		fmt.Fprintf(w, "run: %s/%s observed=%s promoted=%s\n", run.Model, run.Grid, formatRunPointer(run.Observed), formatRunPointer(run.Promoted))
	}
	fmt.Fprintf(w, "last_completed: %s\n", formatCompletedJob(status.LastCompleted))
	fmt.Fprintf(w, "last_successful: %s\n", formatCompletedJob(status.LastSuccessful))
	if job := status.Unfinished; job != nil {
		fmt.Fprintf(w, "unfinished: job=%d started_at=%s run=%s outcome not recorded (still running or interrupted)\n",
			job.ID, formatInstant(job.StartedAt), formatRunID(job.RunID))
	}
	fmt.Fprintf(w, "archive_gaps: total=%d", status.GapCount)
	if gap := status.LatestGap; gap != nil {
		fmt.Fprintf(w, " latest=%s/%s %s..%s", gap.Model, gap.Grid, formatInstant(gap.StartsAt), formatInstant(gap.EndsAt))
	}
	fmt.Fprintln(w)
	if status.LastPrune == nil {
		fmt.Fprintln(w, "prune: never")
	} else {
		fmt.Fprintf(w, "last_prune: %s\n", formatPruneJob(status.LastPrune))
		if status.LastSuccessfulPrune != nil && status.LastSuccessfulPrune.ID != status.LastPrune.ID {
			fmt.Fprintf(w, "last_successful_prune: %s\n", formatPruneJob(status.LastSuccessfulPrune))
		}
	}
	if status.Empty() {
		fmt.Fprintln(w, `hint: no forecast sync has run; run "worker forecast sync"`)
	}
}

func formatPruneJob(job *operations.CompletedPruneJob) string {
	failure := "-"
	if job.Summary.FailureCategory != nil {
		failure = string(*job.Summary.FailureCategory)
	}
	duration := job.Summary.FinishedAt.Sub(job.Summary.StartedAt)
	return fmt.Sprintf("job=%d outcome=%s failure=%s finished_at=%s raw_responses=%d point_generations=%d duration=%s",
		job.ID, job.Summary.Outcome, failure, formatInstant(job.Summary.FinishedAt),
		job.Summary.RawResponses, job.Summary.PointGenerations, duration)
}

func formatCompletedJob(job *operations.CompletedSyncJob) string {
	if job == nil {
		return "none"
	}
	summary := job.Summary
	failure := "-"
	if summary.FailureCategory != nil {
		failure = string(*summary.FailureCategory)
	}
	return fmt.Sprintf(
		"job=%d outcome=%s failure=%s run=%s started_at=%s finished_at=%s targets=%d succeeded=%d failed=%d values=%d absences=%d rejected=%d corrections=%d gaps=%d retries=%d",
		job.ID, summary.Outcome, failure, formatRunID(summary.RunID),
		formatInstant(summary.StartedAt), formatInstant(summary.FinishedAt),
		summary.Targets, summary.Succeeded, summary.Failed, summary.Values,
		summary.Absences, summary.Rejected, summary.Corrections, summary.Gaps,
		summary.Retries,
	)
}

func formatRunPointer(pointer *operations.RunPointer) string {
	if pointer == nil {
		return "-"
	}
	return fmt.Sprintf("%d (%s)", pointer.ID, formatInstant(pointer.ModelRun))
}

func formatRunID(run *forecast.RunID) string {
	if run == nil {
		return "-"
	}
	return strconv.FormatInt(int64(*run), 10)
}

func formatInstant(instant time.Time) string {
	return instant.UTC().Format(time.RFC3339)
}
