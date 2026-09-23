package adminapp

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/DeJordev/saefora/internal/forecast"
	"github.com/DeJordev/saefora/internal/forecast/operations"
)

type fakeStatusReader struct {
	status   operations.OperationalStatus
	err      error
	deadline bool
}

func (f *fakeStatusReader) ReadStatus(ctx context.Context) (operations.OperationalStatus, error) {
	_, f.deadline = ctx.Deadline()
	return f.status, f.err
}

// statusConnectingTo returns connectors whose status connection hands out
// reader and records its release; any target connection fails the test.
func statusConnectingTo(t *testing.T, reader operations.StatusReader, closed *bool) connectors {
	t.Helper()
	return connectors{
		targets: neverConnect(t).targets,
		status: func() (operations.StatusReader, func(), error) {
			return reader, func() { *closed = true }, nil
		},
	}
}

func runForecastStatus(t *testing.T, args []string, connect connectors) (stdout, stderr string, status int) {
	t.Helper()
	var out, errOut bytes.Buffer
	status = dispatch(append([]string{"status"}, args...), &out, &errOut, connect)
	return out.String(), errOut.String(), status
}

func TestForecastStatusPrintsHelpWithoutConnecting(t *testing.T) {
	stdout, stderr, status := runForecastStatus(t, []string{"--help"}, neverConnect(t))

	if status != 0 || stderr != "" || !strings.Contains(stdout, "Usage: admin forecast status") {
		t.Fatalf("unexpected help result: status=%d stdout=%q stderr=%q", status, stdout, stderr)
	}
}

func TestForecastStatusRejectsFlagsAndArguments(t *testing.T) {
	for _, args := range [][]string{{"--json"}, {"now"}} {
		stdout, stderr, status := runForecastStatus(t, args, neverConnect(t))

		if status != 2 || stdout != "" || !strings.Contains(stderr, "Usage: admin forecast status") {
			t.Fatalf("%v: unexpected result: status=%d stdout=%q stderr=%q", args, status, stdout, stderr)
		}
	}
}

func TestForecastStatusReportsConfigurationErrorAsUsage(t *testing.T) {
	stdout, stderr, status := runForecastStatus(t, nil, failingToConnect(errors.New("DATABASE_URL is required")))

	if status != 2 || stdout != "" || !strings.Contains(stderr, "DATABASE_URL is required") {
		t.Fatalf("unexpected result: status=%d stdout=%q stderr=%q", status, stdout, stderr)
	}
}

func TestForecastStatusReportsReadFailureSafely(t *testing.T) {
	closed := false
	reader := &fakeStatusReader{err: errors.New("dial postgres://saefora:development-only@127.0.0.1:55432/saefora: connection refused")}

	stdout, stderr, status := runForecastStatus(t, nil, statusConnectingTo(t, reader, &closed))

	if status != 1 || stdout != "" {
		t.Fatalf("unexpected result: status=%d stdout=%q", status, stdout)
	}
	if stderr != "error: read forecast status failed: check that PostgreSQL is reachable and migrated\n" {
		t.Fatalf("expected the fixed safe message, got %q", stderr)
	}
	if !closed || !reader.deadline {
		t.Fatalf("expected a bounded read and a released connection: closed=%v deadline=%v", closed, reader.deadline)
	}
}

func TestForecastStatusExplainsEmptyHistory(t *testing.T) {
	closed := false

	stdout, stderr, status := runForecastStatus(t, nil, statusConnectingTo(t, &fakeStatusReader{}, &closed))

	want := "run: none\n" +
		"last_completed: none\n" +
		"last_successful: none\n" +
		"archive_gaps: total=0\n" +
		"prune: never\n" +
		"hint: no forecast sync has run; run \"worker forecast sync\"\n"
	if status != 0 || stderr != "" || stdout != want {
		t.Fatalf("unexpected result: status=%d stderr=%q stdout=\n%s", status, stderr, stdout)
	}
	if !closed {
		t.Fatal("expected the status connection to be released")
	}
}

func TestForecastStatusPrintsLatestAndLastSuccessfulPrune(t *testing.T) {
	started := time.Date(2026, 9, 23, 10, 0, 0, 0, time.UTC)
	failed := operations.PruneFailurePersistence
	status := operations.OperationalStatus{
		LastPrune: &operations.CompletedPruneJob{ID: 8, Summary: operations.PruneJobSummary{
			StartedAt: started, FinishedAt: started.Add(1500 * time.Millisecond), Outcome: operations.PruneOutcomeFailed,
			FailureCategory: &failed,
		}},
		LastSuccessfulPrune: &operations.CompletedPruneJob{ID: 7, Summary: operations.PruneJobSummary{
			StartedAt: started.Add(-time.Hour), FinishedAt: started.Add(-time.Hour + time.Second),
			Outcome: operations.PruneOutcomeComplete, RawResponses: 4, PointGenerations: 2,
		}},
	}
	var out bytes.Buffer
	writeStatus(&out, status)
	if !strings.Contains(out.String(), "last_prune: job=8 outcome=failed failure=persistence finished_at=2026-09-23T10:00:01Z raw_responses=0 point_generations=0 duration=1.5s") ||
		!strings.Contains(out.String(), "last_successful_prune: job=7 outcome=complete failure=- finished_at=2026-09-23T09:00:01Z raw_responses=4 point_generations=2 duration=1s") {
		t.Fatalf("status omitted prune summaries: %s", out.String())
	}
}

func TestForecastStatusPrintsOnePruneLineWhenLatestSucceeded(t *testing.T) {
	started := time.Date(2026, 9, 23, 10, 0, 0, 0, time.UTC)
	job := &operations.CompletedPruneJob{ID: 9, Summary: operations.PruneJobSummary{
		StartedAt: started, FinishedAt: started.Add(time.Second), Outcome: operations.PruneOutcomeComplete, RawResponses: 1,
	}}
	var out bytes.Buffer
	writeStatus(&out, operations.OperationalStatus{LastPrune: job, LastSuccessfulPrune: job})
	if !strings.Contains(out.String(), "last_prune: job=9 outcome=complete failure=- finished_at=2026-09-23T10:00:01Z raw_responses=1 point_generations=0 duration=1s\n") ||
		strings.Contains(out.String(), "last_successful_prune:") {
		t.Fatalf("status should print the successful latest prune once: %s", out.String())
	}
}

func TestForecastStatusPrintsRunsJobsUnfinishedAndGaps(t *testing.T) {
	closed := false
	base := time.Date(2026, 9, 22, 0, 0, 0, 0, time.FixedZone("CEST", 2*60*60))
	observed, promoted := forecast.RunID(42), forecast.RunID(41)
	provider := operations.FailureProvider
	reader := &fakeStatusReader{status: operations.OperationalStatus{
		Runs: []operations.RunState{
			{Model: "WRF", Grid: "1km",
				Observed: &operations.RunPointer{ID: observed, ModelRun: base},
				Promoted: &operations.RunPointer{ID: promoted, ModelRun: base.Add(-12 * time.Hour)}},
			{Model: "WRF", Grid: "4km", Observed: &operations.RunPointer{ID: 7, ModelRun: base}},
		},
		LastCompleted: &operations.CompletedSyncJob{ID: 18, Summary: operations.SyncJobSummary{
			StartedAt: base.Add(time.Hour), FinishedAt: base.Add(time.Hour + time.Minute),
			Outcome: operations.SyncOutcomeFailed, FailureCategory: &provider, Retries: 6,
		}},
		LastSuccessful: &operations.CompletedSyncJob{ID: 17, Summary: operations.SyncJobSummary{
			RunID: &observed, StartedAt: base, FinishedAt: base.Add(2 * time.Minute),
			Outcome: operations.SyncOutcomePartial, Targets: 20, Succeeded: 19, Failed: 1,
			Values: 900, Absences: 3, Rejected: 2, Corrections: 4, Gaps: 1, Retries: 2,
		}},
		Unfinished: &operations.UnfinishedSyncJob{ID: 19, StartedAt: base.Add(2 * time.Hour), RunID: &observed},
		GapCount:   3,
		LatestGap: &operations.ArchiveGap{Model: "WRF", Grid: "1km",
			StartsAt: base.Add(-24 * time.Hour), EndsAt: base.Add(-12 * time.Hour)},
	}}

	stdout, stderr, status := runForecastStatus(t, nil, statusConnectingTo(t, reader, &closed))

	want := "run: WRF/1km observed=42 (2026-09-21T22:00:00Z) promoted=41 (2026-09-21T10:00:00Z)\n" +
		"run: WRF/4km observed=7 (2026-09-21T22:00:00Z) promoted=-\n" +
		"last_completed: job=18 outcome=failed failure=provider run=- started_at=2026-09-21T23:00:00Z finished_at=2026-09-21T23:01:00Z" +
		" targets=0 succeeded=0 failed=0 values=0 absences=0 rejected=0 corrections=0 gaps=0 retries=6\n" +
		"last_successful: job=17 outcome=partial failure=- run=42 started_at=2026-09-21T22:00:00Z finished_at=2026-09-21T22:02:00Z" +
		" targets=20 succeeded=19 failed=1 values=900 absences=3 rejected=2 corrections=4 gaps=1 retries=2\n" +
		"unfinished: job=19 started_at=2026-09-22T00:00:00Z run=42 outcome not recorded (still running or interrupted)\n" +
		"archive_gaps: total=3 latest=WRF/1km 2026-09-20T22:00:00Z..2026-09-21T10:00:00Z\n" +
		"prune: never\n"
	if status != 0 || stderr != "" || stdout != want {
		t.Fatalf("unexpected result: status=%d stderr=%q stdout=\n%s", status, stderr, stdout)
	}
	if !closed {
		t.Fatal("expected the status connection to be released")
	}
}
