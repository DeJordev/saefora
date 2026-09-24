//go:build integration

package integration_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DeJordev/saefora/internal/forecast"
	forecastoperations "github.com/DeJordev/saefora/internal/forecast/operations"
	forecastpostgres "github.com/DeJordev/saefora/internal/forecast/postgres"
)

func TestForecastGapAndJobSummaryPersistSafely(t *testing.T) {
	pool := syncPool(t)
	store := forecastpostgres.NewOperationalStore(pool)
	model := "status-test-" + t.Name()
	ctx := context.Background()
	base := time.Date(2026, 9, 20, 0, 0, 0, 0, time.UTC)

	t.Cleanup(func() {
		mustExec(t, pool, `DELETE FROM forecast_sync_jobs WHERE run_id IN (SELECT id FROM forecast_runs WHERE model = $1)`, model)
		mustExec(t, pool, `DELETE FROM forecast_archive_gaps WHERE model = $1`, model)
		mustExec(t, pool, `DELETE FROM forecast_observed_runs WHERE model = $1`, model)
		mustExec(t, pool, `DELETE FROM forecast_runs WHERE model = $1`, model)
	})

	first, gap, err := store.ObserveRunAndRecordGap(ctx, model, "1km", base)
	if err != nil {
		t.Fatalf("observe first run: %v", err)
	}
	if gap {
		t.Fatal("first observation must not create a gap")
	}
	second, gap, err := store.ObserveRunAndRecordGap(ctx, model, "1km", base.Add(25*time.Hour))
	if err != nil {
		t.Fatalf("observe delayed run: %v", err)
	}
	if !gap {
		t.Fatal("expected a gap after more than 24 hours")
	}

	job := finishPartialStatusJob(ctx, t, store, base, second)
	assertArchiveGap(ctx, t, pool, model, base.Add(24*time.Hour), base.Add(25*time.Hour))
	assertPersistedPartialJob(ctx, t, pool, job, second)
	if first == second {
		t.Fatal("expected distinct run identities")
	}
}

// TestForecastGapObservationBoundaryAndReplayAreNoOps proves the rest of
// AC1's closed set: an exact 24-hour step, a replay of the same run, and an
// older candidate all advance the pointer at most once (the first) and never
// record a gap.
func TestForecastGapObservationBoundaryAndReplayAreNoOps(t *testing.T) {
	pool := syncPool(t)
	store := forecastpostgres.NewOperationalStore(pool)
	model := "status-test-" + t.Name()
	ctx := context.Background()
	base := time.Date(2026, 9, 20, 0, 0, 0, 0, time.UTC)

	t.Cleanup(func() {
		mustExec(t, pool, `DELETE FROM forecast_archive_gaps WHERE model = $1`, model)
		mustExec(t, pool, `DELETE FROM forecast_observed_runs WHERE model = $1`, model)
		mustExec(t, pool, `DELETE FROM forecast_runs WHERE model = $1`, model)
	})

	observeWithoutGap(ctx, t, store, "observe first run", model, base)
	exactBoundary := observeWithoutGap(ctx, t, store, "an exactly-24-hour step must not record a gap", model, base.Add(24*time.Hour))
	if replay := observeWithoutGap(ctx, t, store, "replaying the same run must be a no-op", model, base.Add(24*time.Hour)); replay != exactBoundary {
		t.Fatalf("replaying the same run must be a no-op, got run=%d", replay)
	}
	if older := observeWithoutGap(ctx, t, store, "an older candidate must be a no-op", model, base); older != exactBoundary {
		t.Fatalf("an older candidate must be a no-op, got run=%d", older)
	}
	if gapCount := countArchiveGaps(ctx, t, pool, model); gapCount != 0 {
		t.Fatalf("expected no gap rows, got %d", gapCount)
	}
}

// TestForecastGapObservationIsSafeUnderConcurrentAdvancement proves
// ObserveRunAndRecordGap's atomic upsert leaves exactly one coherent
// observed pointer and no duplicate gap when several callers race the same
// newly-confirmed run, mirroring the coordinator overlap guarantee for the
// observed-run pointer.
func TestForecastGapObservationIsSafeUnderConcurrentAdvancement(t *testing.T) {
	pool := syncPool(t)
	store := forecastpostgres.NewOperationalStore(pool)
	model := "status-test-" + t.Name()
	ctx := context.Background()
	base := time.Date(2026, 9, 20, 0, 0, 0, 0, time.UTC)
	candidate := base.Add(48 * time.Hour)

	t.Cleanup(func() {
		mustExec(t, pool, `DELETE FROM forecast_archive_gaps WHERE model = $1`, model)
		mustExec(t, pool, `DELETE FROM forecast_observed_runs WHERE model = $1`, model)
		mustExec(t, pool, `DELETE FROM forecast_runs WHERE model = $1`, model)
	})

	if _, _, err := store.ObserveRunAndRecordGap(ctx, model, "1km", base); err != nil {
		t.Fatalf("observe first run: %v", err)
	}

	const observers = 4
	var wg sync.WaitGroup
	runIDs := make([]forecast.RunID, observers)
	errs := make([]error, observers)
	for i := range observers {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			runIDs[i], _, errs[i] = store.ObserveRunAndRecordGap(ctx, model, "1km", candidate)
		}(i)
	}
	wg.Wait()

	for i, err := range errs {
		if err != nil {
			t.Fatalf("observer %d: %v", i, err)
		}
		if runIDs[i] != runIDs[0] {
			t.Fatalf("expected every observer to agree on the same run, got %+v", runIDs)
		}
	}

	var gapCount int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM forecast_archive_gaps WHERE model = $1`, model).Scan(&gapCount); err != nil {
		t.Fatalf("count gaps: %v", err)
	}
	if gapCount != 1 {
		t.Fatalf("expected exactly one gap row despite the race, got %d", gapCount)
	}

	var pointerRunID int64
	if err := pool.QueryRow(ctx, `SELECT current_run_id FROM forecast_observed_runs WHERE model = $1`, model).Scan(&pointerRunID); err != nil {
		t.Fatalf("read observed pointer: %v", err)
	}
	if pointerRunID != int64(runIDs[0]) {
		t.Fatalf("expected the observed pointer to match the agreed run, got %d vs %d", pointerRunID, runIDs[0])
	}
}

// TestForecastSyncJobSchemaRejectsInvalidOutcomeCombinations proves the
// database's own CHECK constraints, not just Go-level ValidateSyncJobSummary,
// reject outcome/failure_category/count combinations the domain never
// produces.
func TestForecastSyncJobSchemaRejectsInvalidOutcomeCombinations(t *testing.T) {
	pool := syncPool(t)
	ctx := context.Background()

	tests := map[string]string{
		"complete outcome with a failure category": `INSERT INTO forecast_sync_jobs (started_at, finished_at, outcome, failure_category)
			VALUES (now(), now(), 'complete', 'provider')`,
		"no_targets outcome with a nonzero target count": `INSERT INTO forecast_sync_jobs (started_at, finished_at, outcome, target_count)
			VALUES (now(), now(), 'no_targets', 1)`,
		"finished_at without an outcome": `INSERT INTO forecast_sync_jobs (started_at, finished_at)
			VALUES (now(), now())`,
		"no_targets outcome with retries": `INSERT INTO forecast_sync_jobs (started_at, finished_at, outcome, retry_count)
			VALUES (now(), now(), 'no_targets', 1)`,
		"negative retry count": `INSERT INTO forecast_sync_jobs (started_at, finished_at, outcome, failure_category, retry_count)
			VALUES (now(), now(), 'failed', 'provider', -1)`,
	}

	for name, statement := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := pool.Exec(ctx, statement)
			if err == nil {
				t.Fatalf("expected the database to reject: %s", name)
			}
			var pgErr *pgconn.PgError
			if !errors.As(err, &pgErr) || pgErr.Code != "23514" {
				t.Fatalf("expected a check_violation (23514), got %v", err)
			}
		})
	}
}

// TestForecastSyncJobRetryCountDefaultsToZero proves that a row written
// without a retry count, as every row before migration 00009 was, reads as
// zero retries.
func TestForecastSyncJobRetryCountDefaultsToZero(t *testing.T) {
	pool := syncPool(t)
	ctx := context.Background()

	var id int64
	var retries int
	if err := pool.QueryRow(ctx, `INSERT INTO forecast_sync_jobs (started_at, finished_at, outcome, failure_category)
		VALUES (now(), now(), 'failed', 'provider') RETURNING id, retry_count`).Scan(&id, &retries); err != nil {
		t.Fatalf("insert job without retry count: %v", err)
	}
	t.Cleanup(func() { mustExec(t, pool, `DELETE FROM forecast_sync_jobs WHERE id = $1`, id) })

	if retries != 0 {
		t.Fatalf("expected retry count 0, got %d", retries)
	}
}

// TestForecastRecordAttemptFailurePersistsSafeCategory proves
// RecordAttemptFailure's SQL round-trips a safe failure category onto
// exactly the one pending failed pass target it targets, leaves the
// successful sibling untouched, and refuses to overwrite an
// already-categorized target.
func TestForecastRecordAttemptFailurePersistsSafeCategory(t *testing.T) {
	pool := syncPool(t)
	runs := forecastpostgres.NewRunStore(pool)
	registry := forecastpostgres.NewTargetRegistry(pool)
	operations := forecastpostgres.NewOperationalStore(pool)
	model, grid := "status-test-"+t.Name(), "1km"
	ctx := context.Background()
	modelRun := time.Date(2026, 9, 20, 0, 0, 0, 0, time.UTC)

	revA := archiveTargetRevision(t, registry, pool, "record-failure-a", forecast.Point{Latitude: 43.30, Longitude: -8.30})
	revB := archiveTargetRevision(t, registry, pool, "record-failure-b", forecast.Point{Latitude: 43.31, Longitude: -8.31})
	t.Cleanup(func() {
		mustExec(t, pool, `DELETE FROM forecast_sync_pass_targets WHERE pass_id IN (
			SELECT sp.id FROM forecast_sync_passes sp JOIN forecast_runs r ON r.id = sp.run_id WHERE r.model = $1)`, model)
		mustExec(t, pool, `DELETE FROM forecast_sync_passes WHERE run_id IN (SELECT id FROM forecast_runs WHERE model = $1)`, model)
		mustExec(t, pool, `DELETE FROM forecast_runs WHERE model = $1`, model)
	})

	pass, _, err := runs.BeginPass(ctx, model, grid, modelRun, []forecast.TargetRevisionID{revA, revB})
	if err != nil {
		t.Fatalf("begin pass: %v", err)
	}
	recordAttempt(ctx, t, runs, pass, revA, true)
	recordAttempt(ctx, t, runs, pass, revB, false)
	if err := operations.RecordAttemptFailure(ctx, pass, revB, forecastoperations.FailureProvider); err != nil {
		t.Fatalf("record attempt failure: %v", err)
	}

	categories := passTargetFailureCategories(ctx, t, pool, pass)
	if len(categories) != 2 {
		t.Fatalf("expected 2 pass targets, got %d", len(categories))
	}
	if categories[int64(revA)] != nil {
		t.Fatalf("expected the successful target to have no failure category, got %q", *categories[int64(revA)])
	}
	if cat := categories[int64(revB)]; cat == nil || *cat != string(forecastoperations.FailureProvider) {
		t.Fatalf("expected the failed target to carry the provider category, got %+v", cat)
	}

	if err := operations.RecordAttemptFailure(ctx, pass, revB, forecastoperations.FailureCanceled); err == nil {
		t.Fatal("expected a second call for an already-categorized target to fail")
	}
}

// finishPartialStatusJob starts a job at base, attaches run and finishes it
// with a fixed partial summary.
func finishPartialStatusJob(ctx context.Context, t *testing.T, store *forecastpostgres.OperationalStore, base time.Time, run forecast.RunID) forecastoperations.SyncJobID {
	t.Helper()
	job, err := store.StartJob(ctx, base)
	if err != nil {
		t.Fatalf("start job: %v", err)
	}
	if err := store.AttachJobRun(ctx, job, run); err != nil {
		t.Fatalf("attach job run: %v", err)
	}
	if err := store.FinishJob(ctx, job, forecastoperations.SyncJobSummary{
		RunID:       &run,
		StartedAt:   base,
		FinishedAt:  base.Add(time.Minute),
		Outcome:     forecastoperations.SyncOutcomePartial,
		Targets:     2,
		Succeeded:   1,
		Failed:      1,
		Values:      9,
		Absences:    2,
		Corrections: 1,
		Gaps:        1,
		Retries:     3,
	}); err != nil {
		t.Fatalf("finish job: %v", err)
	}
	return job
}

// assertArchiveGap requires model's only archive gap to span
// [startsAt, endsAt).
func assertArchiveGap(ctx context.Context, t *testing.T, pool *pgxpool.Pool, model string, wantStartsAt, wantEndsAt time.Time) {
	t.Helper()
	var startsAt, endsAt time.Time
	if err := pool.QueryRow(ctx, `SELECT starts_at, ends_at FROM forecast_archive_gaps WHERE model = $1`, model).Scan(&startsAt, &endsAt); err != nil {
		t.Fatalf("read archive gap: %v", err)
	}
	if !startsAt.Equal(wantStartsAt) || !endsAt.Equal(wantEndsAt) {
		t.Fatalf("expected [%v, %v), got [%v, %v)", wantStartsAt, wantEndsAt, startsAt, endsAt)
	}
}

// assertPersistedPartialJob requires job's stored row to keep the run,
// outcome and counts finishPartialStatusJob wrote.
func assertPersistedPartialJob(ctx context.Context, t *testing.T, pool *pgxpool.Pool, job forecastoperations.SyncJobID, run forecast.RunID) {
	t.Helper()
	var runID int64
	var outcome string
	var corrections, gaps, retries int
	if err := pool.QueryRow(ctx, `SELECT run_id, outcome, correction_count, gap_count, retry_count FROM forecast_sync_jobs WHERE id = $1`, int64(job)).Scan(&runID, &outcome, &corrections, &gaps, &retries); err != nil {
		t.Fatalf("read job summary: %v", err)
	}
	if runID != int64(run) || outcome != string(forecastoperations.SyncOutcomePartial) || corrections != 1 || gaps != 1 || retries != 3 {
		t.Fatalf("unexpected persisted summary: run=%d outcome=%q corrections=%d gaps=%d retries=%d", runID, outcome, corrections, gaps, retries)
	}
}

// observeWithoutGap observes modelRun, requires no gap, and returns the
// observed run.
func observeWithoutGap(ctx context.Context, t *testing.T, store *forecastpostgres.OperationalStore, step, model string, modelRun time.Time) forecast.RunID {
	t.Helper()
	run, gap, err := store.ObserveRunAndRecordGap(ctx, model, "1km", modelRun)
	if err != nil || gap {
		t.Fatalf("%s: gap=%v err=%v", step, gap, err)
	}
	return run
}

func countArchiveGaps(ctx context.Context, t *testing.T, pool *pgxpool.Pool, model string) int {
	t.Helper()
	var gapCount int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM forecast_archive_gaps WHERE model = $1`, model).Scan(&gapCount); err != nil {
		t.Fatalf("count gaps: %v", err)
	}
	return gapCount
}

func recordAttempt(ctx context.Context, t *testing.T, runs *forecastpostgres.RunStore, pass forecast.PassID, revision forecast.TargetRevisionID, succeeded bool) {
	t.Helper()
	if err := runs.RecordAttempt(ctx, pass, revision, succeeded); err != nil {
		t.Fatalf("record attempt for revision %d: %v", revision, err)
	}
}

// passTargetFailureCategories returns each of pass's target revisions with
// its failure category, nil when it has none.
func passTargetFailureCategories(ctx context.Context, t *testing.T, pool *pgxpool.Pool, pass forecast.PassID) map[int64]*string {
	t.Helper()
	rows, err := pool.Query(ctx, `SELECT target_revision_id, failure_category FROM forecast_sync_pass_targets WHERE pass_id = $1`, int64(pass))
	if err != nil {
		t.Fatalf("read pass targets: %v", err)
	}
	defer rows.Close()

	categories := map[int64]*string{}
	for rows.Next() {
		var revision int64
		var category *string
		if err := rows.Scan(&revision, &category); err != nil {
			t.Fatalf("scan pass target: %v", err)
		}
		categories[revision] = category
	}
	return categories
}
