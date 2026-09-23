//go:build integration

package integration_test

import (
	"context"
	"fmt"
	"maps"
	"strings"
	"testing"
	"time"

	"github.com/DeJordev/saefora/internal/forecast"
	forecastpostgres "github.com/DeJordev/saefora/internal/forecast/postgres"
	"github.com/DeJordev/saefora/internal/forecast/prune"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Prune deletes globally, while other integration packages share the database
// in parallel. These tests therefore assert only on rows their own fixture
// owns and treat the pruner's global counts as lower bounds.

type pruneFixture struct {
	now        time.Time
	model      string
	otherModel string
	oldRun     forecast.RunID
	oldCell    forecast.PointGridCell
	otherRun   forecast.RunID
	otherCell  forecast.PointGridCell
	revision   forecast.TargetRevisionID
	reference  string
}

type pruneJobRow struct {
	outcome          string
	failureCategory  *string
	rawResponses     int64
	pointGenerations int64
	finished         bool
}

func TestForecastPruneRetentionInventoryAndIdempotency(t *testing.T) {
	ctx := context.Background()
	pool := syncPool(t)
	fixture := seedPruneFixture(t, pool)
	permanentBefore := pruneFixturePermanentRows(t, pool, fixture)
	pruner := &prune.Pruner{Store: forecastpostgres.NewPruneStore(pool), Clock: func() time.Time { return fixture.now }}

	first, err := pruner.Run(ctx)
	if err != nil || first.RawResponses < 1 || first.PointGenerations < 1 {
		t.Fatalf("first prune = %+v, err=%v; want at least the fixture's raw response and point generation", first, err)
	}
	assertPointGenerationCounts(t, pool, fixture.oldRun, fixture.oldCell, 0, 0, 0, 0, 0, 0)
	assertPointGenerationCounts(t, pool, fixture.otherRun, fixture.otherCell, 1, 1, 1, 1, 1, 2)
	cutoff := fixture.now.Add(-90 * 24 * time.Hour)
	assertPruneRawRetrievals(t, pool, fixture.model, []time.Time{cutoff, cutoff.Add(time.Microsecond)})
	if after := pruneFixturePermanentRows(t, pool, fixture); !maps.Equal(after, permanentBefore) {
		t.Fatalf("prune changed permanent forecast rows:\nbefore=%v\nafter=%v", permanentBefore, after)
	}

	second, err := pruner.Run(ctx)
	if err != nil {
		t.Fatalf("second prune failed: %v", err)
	}
	assertPruneRawRetrievals(t, pool, fixture.model, []time.Time{cutoff, cutoff.Add(time.Microsecond)})
	jobs := pruneJobsStartedAt(t, pool, fixture.now)
	if len(jobs) != 2 {
		t.Fatalf("recorded prune jobs = %d, want one per invocation", len(jobs))
	}
	for i, result := range []prune.Summary{first, second} {
		want := pruneJobRow{outcome: "complete", rawResponses: result.RawResponses, pointGenerations: result.PointGenerations, finished: true}
		if got := jobs[i]; got != want {
			t.Fatalf("prune job %d = %+v, want %+v", i, got, want)
		}
	}
	assertPruneStatus(t, fixture, second)
}

func TestForecastPruneConcurrentInvocationsEachRecordAJob(t *testing.T) {
	ctx := context.Background()
	pool := syncPool(t)
	now := time.Now().UTC().Truncate(time.Microsecond)
	model := "prune-" + strings.ReplaceAll(t.Name(), "/", "-")
	t.Cleanup(func() {
		mustExec(t, pool, `DELETE FROM forecast_raw_responses WHERE model = $1`, model)
		mustExec(t, pool, `DELETE FROM forecast_prune_jobs WHERE started_at = $1`, now)
	})
	seedPruneRawResponse(t, pool, model, now, now.Add(-90*24*time.Hour-time.Microsecond))

	pruner := &prune.Pruner{Store: forecastpostgres.NewPruneStore(pool), Clock: func() time.Time { return now }}
	errs := make(chan error, 2)
	for range 2 {
		go func() {
			_, err := pruner.Run(ctx)
			errs <- err
		}()
	}
	for range 2 {
		if err := <-errs; err != nil {
			t.Fatalf("concurrent prune failed: %v", err)
		}
	}
	assertPruneRawRetrievals(t, pool, model, nil)
	jobs := pruneJobsStartedAt(t, pool, now)
	if len(jobs) != 2 || jobs[0].outcome != "complete" || jobs[1].outcome != "complete" {
		t.Fatalf("concurrent prune jobs = %+v, want two complete jobs", jobs)
	}
}

func seedPruneFixture(t *testing.T, pool *pgxpool.Pool) pruneFixture {
	t.Helper()
	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Microsecond)
	model := "prune-" + strings.ReplaceAll(t.Name(), "/", "-")
	fixture := pruneFixture{
		now: now, model: model, otherModel: model + "-other", reference: model + "-archive",
		oldCell:   forecast.PointGridCell{EastingIndex: 10, NorthingIndex: 20, Center: forecast.Point{Longitude: -8.4, Latitude: 42.6}},
		otherCell: forecast.PointGridCell{EastingIndex: 11, NorthingIndex: 21, Center: forecast.Point{Longitude: -8.39, Latitude: 42.61}},
	}
	t.Cleanup(func() { cleanupPointCacheRun(t, pool, fixture.model) })
	t.Cleanup(func() { cleanupPointCacheRun(t, pool, fixture.otherModel) })
	t.Cleanup(func() {
		mustExec(t, pool, `DELETE FROM forecast_raw_responses WHERE model = $1`, model)
		mustExec(t, pool, `DELETE FROM forecast_prune_jobs WHERE started_at = $1`, now)
	})

	cutoff := now.Add(-90 * 24 * time.Hour)
	for _, retrieved := range []time.Time{cutoff.Add(-time.Microsecond), cutoff, cutoff.Add(time.Microsecond)} {
		seedPruneRawResponse(t, pool, model, now, retrieved)
	}

	runs := forecastpostgres.NewRunStore(pool)
	cache := forecastpostgres.NewPointCacheStore(pool)
	oldRunAt := now.Add(-48 * time.Hour)
	oldRun, advanced, err := runs.ObserveRun(ctx, model, "1km", oldRunAt)
	if err != nil || !advanced {
		t.Fatalf("observe old cache run: advanced=%v err=%v", advanced, err)
	}
	fixture.oldRun = oldRun
	if _, err := cache.Fill(ctx, completePointGeneration(model, oldRun, oldRunAt, fixture.oldCell)); err != nil {
		t.Fatalf("fill obsolete cache generation: %v", err)
	}
	var currentRun int64
	if err := pool.QueryRow(ctx, `INSERT INTO forecast_runs (model, grid, model_run) VALUES ($1, '1km', $2) RETURNING id`, model, now.Add(-24*time.Hour)).Scan(&currentRun); err != nil {
		t.Fatalf("seed newer run: %v", err)
	}
	// Advance the pointer without the observation's own invalidation, so only
	// prune can remove the now-obsolete generation.
	mustExec(t, pool, `UPDATE forecast_observed_runs SET current_run_id = $2 WHERE model = $1 AND grid = '1km'`, model, currentRun)

	otherRunAt := now.Add(-72 * time.Hour)
	otherRun, advanced, err := runs.ObserveRun(ctx, fixture.otherModel, "4km", otherRunAt)
	if err != nil || !advanced {
		t.Fatalf("observe independent current run: advanced=%v err=%v", advanced, err)
	}
	fixture.otherRun = otherRun
	otherGeneration := completePointGeneration(fixture.otherModel, otherRun, otherRunAt, fixture.otherCell)
	otherGeneration.Values[0].Grid = "4km"
	if _, err := cache.Fill(ctx, otherGeneration); err != nil {
		t.Fatalf("fill current cache generation: %v", err)
	}

	fixture.revision = archiveTargetRevision(t, forecastpostgres.NewTargetRegistry(pool), pool, fixture.reference, fixture.oldCell.Center)
	value := forecast.NumericValue{
		Model: model, Grid: "1km", ModelRun: oldRunAt, ValidInstant: oldRunAt.Add(time.Hour),
		Variable: forecast.VariableAirTemperature, Unit: forecast.UnitDegreesCelsius, Value: 17,
		EffectivePoint: fixture.oldCell.Center, Provenance: forecast.Provenance{SourceField: "temperature", SourceVersion: "fixture-v1"},
	}
	if _, err := forecastpostgres.NewValueStore(pool).StoreValue(ctx, fixture.revision, value); err != nil {
		t.Fatalf("seed monitored normalized value: %v", err)
	}
	return fixture
}

func seedPruneRawResponse(t *testing.T, pool *pgxpool.Pool, model string, modelRun, retrieved time.Time) {
	t.Helper()
	mustExec(t, pool, `INSERT INTO forecast_raw_responses (model, grid, model_run, retrieved_at, compressed_response)
		VALUES ($1, '1km', $2, $3, $4)`, model, modelRun, retrieved, []byte("fixture"))
}

// pruneFixturePermanentRows renders every permanent row the fixture owns, so
// equality proves prune left them byte-for-byte unchanged. Earlier prune jobs
// are included because they are permanent summaries too.
func pruneFixturePermanentRows(t *testing.T, pool *pgxpool.Pool, fixture pruneFixture) map[string]string {
	t.Helper()
	models := []string{fixture.model, fixture.otherModel}
	queries := []struct {
		table string
		where string
		arg   any
	}{
		{"forecast_values", "target_revision_id = $1", int64(fixture.revision)},
		{"forecast_target_revisions", "id = $1", int64(fixture.revision)},
		{"forecast_target_references", "source_reference = $1", fixture.reference},
		{"forecast_runs", "model = ANY($1)", models},
		{"forecast_observed_runs", "model = ANY($1)", models},
		{"forecast_prune_jobs", "started_at <> $1 AND finished_at IS NOT NULL", fixture.now},
	}
	rows := make(map[string]string, len(queries))
	for _, query := range queries {
		var rendered string
		sql := fmt.Sprintf(`SELECT coalesce(string_agg(t::text, E'\n' ORDER BY t::text), '') FROM %s t WHERE %s`, query.table, query.where)
		if err := pool.QueryRow(context.Background(), sql, query.arg).Scan(&rendered); err != nil {
			t.Fatalf("render %s fixture rows: %v", query.table, err)
		}
		rows[query.table] = rendered
	}
	if rows["forecast_values"] == "" || rows["forecast_runs"] == "" {
		t.Fatalf("permanent fixture rows are missing: %v", rows)
	}
	return rows
}

func assertPruneRawRetrievals(t *testing.T, pool *pgxpool.Pool, model string, want []time.Time) {
	t.Helper()
	rows, err := pool.Query(context.Background(), `SELECT retrieved_at FROM forecast_raw_responses WHERE model = $1 ORDER BY retrieved_at`, model)
	if err != nil {
		t.Fatalf("list remaining raw responses: %v", err)
	}
	defer rows.Close()
	var got []time.Time
	for rows.Next() {
		var retrieved time.Time
		if err := rows.Scan(&retrieved); err != nil {
			t.Fatalf("scan remaining raw response: %v", err)
		}
		got = append(got, retrieved.UTC())
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("iterate remaining raw responses: %v", err)
	}
	if len(got) != len(want) {
		t.Fatalf("remaining raw responses = %v, want %v", got, want)
	}
	for i := range want {
		if !got[i].Equal(want[i]) {
			t.Fatalf("remaining raw responses = %v, want %v", got, want)
		}
	}
}

func pruneJobsStartedAt(t *testing.T, pool *pgxpool.Pool, startedAt time.Time) []pruneJobRow {
	t.Helper()
	rows, err := pool.Query(context.Background(), `SELECT coalesce(outcome, ''), failure_category, raw_response_count, point_generation_count, finished_at IS NOT NULL
		FROM forecast_prune_jobs WHERE started_at = $1 ORDER BY id`, startedAt)
	if err != nil {
		t.Fatalf("list prune jobs: %v", err)
	}
	defer rows.Close()
	var jobs []pruneJobRow
	for rows.Next() {
		var job pruneJobRow
		if err := rows.Scan(&job.outcome, &job.failureCategory, &job.rawResponses, &job.pointGenerations, &job.finished); err != nil {
			t.Fatalf("scan prune job: %v", err)
		}
		jobs = append(jobs, job)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("iterate prune jobs: %v", err)
	}
	return jobs
}

func assertPruneStatus(t *testing.T, fixture pruneFixture, latest prune.Summary) {
	t.Helper()
	stdout, stderr, status := runForecastAdmin("status")
	want := fmt.Sprintf("outcome=complete failure=- finished_at=%s raw_responses=%d point_generations=%d",
		fixture.now.Format(time.RFC3339), latest.RawResponses, latest.PointGenerations)
	if status != 0 || stderr != "" || !strings.Contains(stdout, "last_prune: job=") || !strings.Contains(stdout, want) {
		t.Fatalf("admin status omitted the latest prune %q: status=%d stderr=%q stdout=%q", want, status, stderr, stdout)
	}
	if strings.Contains(stdout, "last_successful_prune:") {
		t.Fatalf("admin status repeated a successful latest prune: %s", stdout)
	}
	if strings.Contains(stdout, fmt.Sprintf("observed=%d ", fixture.oldRun)) || strings.Contains(stdout, fmt.Sprintf("%.2f", fixture.oldCell.Center.Latitude)) {
		t.Fatalf("admin status exposed a deleted generation's run or cell: %s", stdout)
	}
}
