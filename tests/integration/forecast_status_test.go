//go:build integration

package integration_test

import (
	"context"
	"testing"
	"time"

	"github.com/DeJordev/saefora/internal/forecast"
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

	job, err := store.StartJob(ctx, base)
	if err != nil {
		t.Fatalf("start job: %v", err)
	}
	if err := store.AttachJobRun(ctx, job, second); err != nil {
		t.Fatalf("attach job run: %v", err)
	}
	if err := store.FinishJob(ctx, job, forecast.SyncJobSummary{
		RunID:       &second,
		StartedAt:   base,
		FinishedAt:  base.Add(time.Minute),
		Outcome:     forecast.SyncOutcomePartial,
		Targets:     2,
		Succeeded:   1,
		Failed:      1,
		Values:      9,
		Absences:    2,
		Corrections: 1,
		Gaps:        1,
	}); err != nil {
		t.Fatalf("finish job: %v", err)
	}

	var startsAt, endsAt time.Time
	if err := pool.QueryRow(ctx, `SELECT starts_at, ends_at FROM forecast_archive_gaps WHERE model = $1`, model).Scan(&startsAt, &endsAt); err != nil {
		t.Fatalf("read archive gap: %v", err)
	}
	if !startsAt.Equal(base.Add(24*time.Hour)) || !endsAt.Equal(base.Add(25*time.Hour)) {
		t.Fatalf("expected [%v, %v), got [%v, %v)", base.Add(24*time.Hour), base.Add(25*time.Hour), startsAt, endsAt)
	}

	var runID int64
	var outcome string
	var corrections, gaps int
	if err := pool.QueryRow(ctx, `SELECT run_id, outcome, correction_count, gap_count FROM forecast_sync_jobs WHERE id = $1`, int64(job)).Scan(&runID, &outcome, &corrections, &gaps); err != nil {
		t.Fatalf("read job summary: %v", err)
	}
	if runID != int64(second) || outcome != string(forecast.SyncOutcomePartial) || corrections != 1 || gaps != 1 {
		t.Fatalf("unexpected persisted summary: run=%d outcome=%q corrections=%d gaps=%d", runID, outcome, corrections, gaps)
	}
	if first == second {
		t.Fatal("expected distinct run identities")
	}
}
