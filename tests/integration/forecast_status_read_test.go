//go:build integration

package integration_test

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DeJordev/saefora/internal/forecast"
	forecastoperations "github.com/DeJordev/saefora/internal/forecast/operations"
	forecastpostgres "github.com/DeJordev/saefora/internal/forecast/postgres"
)

// statusReadBase lies after every other fixture clock so this file's jobs and
// gaps are the latest rows regardless of what other tests leave behind.
var statusReadBase = time.Date(2060, 1, 10, 0, 0, 0, 0, time.UTC)

// TestForecastStatusReadsLatestJobsRunsAndGaps proves the status read contract:
// a job without an outcome is never completed or successful, only an
// unfinished job newer than the last completed one is reported, finish-time
// ties resolve by id, and run pointers and gaps come from the same snapshot.
func TestForecastStatusReadsLatestJobsRunsAndGaps(t *testing.T) {
	pool := syncPool(t)
	ctx := context.Background()
	store := forecastpostgres.NewOperationalStore(pool)
	reader := forecastpostgres.NewStatusReader(pool)
	model := "status-read-" + t.Name()
	cleanupStatusRead(t, pool, model)

	gapsBefore := readStatus(t, reader).GapCount
	observed := observeStatusRun(t, store, model, statusReadBase.Add(25*time.Hour), statusReadBase)
	var promoted forecast.RunID
	if err := pool.QueryRow(ctx, `SELECT id FROM forecast_runs WHERE model = $1 AND model_run = $2`, model, statusReadBase).Scan(&promoted); err != nil {
		t.Fatalf("read first run id: %v", err)
	}
	mustExec(t, pool, `INSERT INTO forecast_promoted_runs (model, grid, current_run_id) VALUES ($1, '1km', $2)`, model, int64(promoted))

	jobs := statusJobSeeder{t: t, pool: pool, store: store, observed: observed}
	jobs.finish(0, time.Minute, forecastoperations.SyncOutcomeComplete, nil)
	successful := jobs.finish(time.Minute, 2*time.Minute, forecastoperations.SyncOutcomePartial, nil)
	jobs.start(30 * time.Second) // unfinished but older than the last completed job
	provider := forecastoperations.FailureProvider
	jobs.finish(2*time.Minute, 3*time.Minute, forecastoperations.SyncOutcomeFailed, &provider)
	tiedLater := jobs.finish(150*time.Second, 3*time.Minute, forecastoperations.SyncOutcomeFailed, &provider)
	unfinished := jobs.start(4 * time.Minute)
	if err := store.AttachJobRun(ctx, unfinished, observed); err != nil {
		t.Fatalf("attach unfinished job run: %v", err)
	}

	status := readStatus(t, reader)

	assertLatestStatusJobs(t, status, statusJobIDs{completed: tiedLater, successful: successful, unfinished: unfinished}, observed)
	assertStatusRunState(t, status.Runs, model, observed, promoted)
	assertLatestStatusGap(t, status, model, gapsBefore+1)
}

// statusJobIDs are the jobs a status read must report as the latest
// completed, latest successful and unfinished ones.
type statusJobIDs struct {
	completed, successful, unfinished forecastoperations.SyncJobID
}

func assertLatestStatusJobs(t *testing.T, status forecastoperations.OperationalStatus, want statusJobIDs, observed forecast.RunID) {
	t.Helper()
	if status.LastCompleted == nil || status.LastCompleted.ID != want.completed {
		t.Fatalf("expected last completed job %d, got %+v", want.completed, status.LastCompleted)
	}
	if retries := status.LastCompleted.Summary.Retries; retries != 6 {
		t.Fatalf("expected the failed job to keep its 6 retries, got %d", retries)
	}
	if status.LastSuccessful == nil || status.LastSuccessful.ID != want.successful {
		t.Fatalf("expected last successful job %d, got %+v", want.successful, status.LastSuccessful)
	}
	assertSeededPartialSummary(t, status.LastSuccessful.Summary, observed)
	if status.Unfinished == nil || status.Unfinished.ID != want.unfinished || status.Unfinished.RunID == nil || *status.Unfinished.RunID != observed {
		t.Fatalf("expected unfinished job %d with run %d, got %+v", want.unfinished, observed, status.Unfinished)
	}
}

// assertSeededPartialSummary requires summary to be the partial job that
// statusJobSeeder.finish writes for observed.
func assertSeededPartialSummary(t *testing.T, summary forecastoperations.SyncJobSummary, observed forecast.RunID) {
	t.Helper()
	if summary.Outcome != forecastoperations.SyncOutcomePartial || summary.RunID == nil || *summary.RunID != observed ||
		summary.Targets != 2 || summary.Failed != 1 || summary.Corrections != 1 || summary.Gaps != 1 || summary.Retries != 2 {
		t.Fatalf("unexpected successful summary: %+v", summary)
	}
}

// assertLatestStatusGap requires wantCount gaps in total, the latest being
// model's 24-25 h cadence gap after statusReadBase.
func assertLatestStatusGap(t *testing.T, status forecastoperations.OperationalStatus, model string, wantCount int) {
	t.Helper()
	if status.GapCount != wantCount {
		t.Fatalf("expected %d gaps, got %d", wantCount, status.GapCount)
	}
	wantGap := forecastoperations.ArchiveGap{Model: model, Grid: "1km", StartsAt: statusReadBase.Add(24 * time.Hour), EndsAt: statusReadBase.Add(25 * time.Hour)}
	if status.LatestGap == nil || status.LatestGap.Model != wantGap.Model || !status.LatestGap.StartsAt.Equal(wantGap.StartsAt) || !status.LatestGap.EndsAt.Equal(wantGap.EndsAt) {
		t.Fatalf("expected latest gap %+v, got %+v", wantGap, status.LatestGap)
	}
}

// TestForecastStatusHidesUnfinishedJobOlderThanLastCompleted proves that a
// NULL-outcome row left behind by an earlier interrupted worker is not
// reported once a later job has completed.
func TestForecastStatusHidesUnfinishedJobOlderThanLastCompleted(t *testing.T) {
	pool := syncPool(t)
	store := forecastpostgres.NewOperationalStore(pool)
	reader := forecastpostgres.NewStatusReader(pool)
	model := "status-read-" + t.Name()
	cleanupStatusRead(t, pool, model)

	jobs := statusJobSeeder{t: t, pool: pool, store: store}
	jobs.start(0)
	completed := jobs.finish(time.Minute, 2*time.Minute, forecastoperations.SyncOutcomeNoTargets, nil)

	status := readStatus(t, reader)
	if status.Unfinished != nil {
		t.Fatalf("expected no unfinished job, got %+v", status.Unfinished)
	}
	if status.LastCompleted == nil || status.LastCompleted.ID != completed {
		t.Fatalf("expected last completed job %d, got %+v", completed, status.LastCompleted)
	}
	if status.LastSuccessful != nil && status.LastSuccessful.ID == completed {
		t.Fatal("a no-targets job must not count as successful")
	}
}

// statusJobSeeder writes sync jobs relative to statusReadBase and schedules
// their removal.
type statusJobSeeder struct {
	t        *testing.T
	pool     *pgxpool.Pool
	store    *forecastpostgres.OperationalStore
	observed forecast.RunID
}

func (s *statusJobSeeder) start(offset time.Duration) forecastoperations.SyncJobID {
	s.t.Helper()
	id, err := s.store.StartJob(context.Background(), statusReadBase.Add(offset))
	if err != nil {
		s.t.Fatalf("start job: %v", err)
	}
	s.t.Cleanup(func() {
		mustExec(s.t, s.pool, `DELETE FROM forecast_sync_jobs WHERE id = $1`, int64(id))
	})
	return id
}

func (s *statusJobSeeder) finish(started, finished time.Duration, outcome forecastoperations.SyncOutcome, category *forecastoperations.FailureCategory) forecastoperations.SyncJobID {
	s.t.Helper()
	id := s.start(started)
	summary := forecastoperations.SyncJobSummary{
		StartedAt:       statusReadBase.Add(started),
		FinishedAt:      statusReadBase.Add(finished),
		Outcome:         outcome,
		FailureCategory: category,
	}
	if outcome == forecastoperations.SyncOutcomeComplete || outcome == forecastoperations.SyncOutcomePartial {
		run := s.observed
		if err := s.store.AttachJobRun(context.Background(), id, run); err != nil {
			s.t.Fatalf("attach job run: %v", err)
		}
		summary.RunID = &run
		summary.Targets, summary.Succeeded = 2, 2
	}
	if outcome == forecastoperations.SyncOutcomePartial {
		summary.Succeeded, summary.Failed, summary.Corrections, summary.Gaps, summary.Retries = 1, 1, 1, 1, 2
	}
	if outcome == forecastoperations.SyncOutcomeFailed {
		summary.Retries = 6
	}
	if err := s.store.FinishJob(context.Background(), id, summary); err != nil {
		s.t.Fatalf("finish job: %v", err)
	}
	return id
}

func observeStatusRun(t *testing.T, store *forecastpostgres.OperationalStore, model string, latest, earlier time.Time) forecast.RunID {
	t.Helper()
	ctx := context.Background()
	if _, _, err := store.ObserveRunAndRecordGap(ctx, model, "1km", earlier); err != nil {
		t.Fatalf("observe earlier run: %v", err)
	}
	run, gap, err := store.ObserveRunAndRecordGap(ctx, model, "1km", latest)
	if err != nil || !gap {
		t.Fatalf("observe latest run: gap=%v err=%v", gap, err)
	}
	return run
}

func readStatus(t *testing.T, reader *forecastpostgres.StatusReader) forecastoperations.OperationalStatus {
	t.Helper()
	status, err := reader.ReadStatus(context.Background())
	if err != nil {
		t.Fatalf("read status: %v", err)
	}
	return status
}

func assertStatusRunState(t *testing.T, runs []forecastoperations.RunState, model string, observed, promoted forecast.RunID) {
	t.Helper()
	for _, run := range runs {
		if run.Model != model {
			continue
		}
		if run.Grid != "1km" || run.Observed == nil || run.Observed.ID != observed || !run.Observed.ModelRun.Equal(statusReadBase.Add(25*time.Hour)) ||
			run.Promoted == nil || run.Promoted.ID != promoted || !run.Promoted.ModelRun.Equal(statusReadBase) {
			t.Fatalf("unexpected run state: %+v", run)
		}
		return
	}
	t.Fatalf("no run state for model %s in %+v", model, runs)
}

// cleanupStatusRead removes this model's run pointers, gaps and runs. It is
// registered first so it runs after the job cleanups (t.Cleanup is LIFO).
func cleanupStatusRead(t *testing.T, pool *pgxpool.Pool, model string) {
	t.Helper()
	t.Cleanup(func() {
		mustExec(t, pool, `DELETE FROM forecast_archive_gaps WHERE model = $1`, model)
		mustExec(t, pool, `DELETE FROM forecast_observed_runs WHERE model = $1`, model)
		mustExec(t, pool, `DELETE FROM forecast_promoted_runs WHERE model = $1`, model)
		mustExec(t, pool, `DELETE FROM forecast_runs WHERE model = $1`, model)
	})
}
