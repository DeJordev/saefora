//go:build integration

package pointquery

import (
	"context"
	"fmt"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/DeJordev/saefora/internal/forecast"
	"github.com/DeJordev/saefora/internal/forecast/postgres"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestPointQueryPostgresMissHitAdvanceStaleAndConcurrentObservation(t *testing.T) {
	scenario := newPointQueryScenario(t)
	scenario.testMissAndRestartHit(t)
	scenario.testAdvanceAndStaleRun(t)
	results := scenario.concurrentQueries(t, 6)
	assertConcurrentPointResults(t, results, 6, scenario.concurrentRun)
	if got := pointQueryArchiveCounts(t, scenario.pool); got != scenario.archiveBefore {
		t.Fatalf("point queries changed monitored archive counts: before=%+v after=%+v", scenario.archiveBefore, got)
	}
}

type pointQueryScenario struct {
	ctx           context.Context
	cancel        context.CancelFunc
	pool          *pgxpool.Pool
	model         string
	gridName      string
	firstRun      time.Time
	secondRun     time.Time
	concurrentRun time.Time
	firstRunID    forecast.RunID
	firstCell     forecast.PointGridCell
	grid          *postgres.PointGridNormalizer
	cache         *postgres.PointCacheStore
	provider      *pointNumericSequence
	solar         *pointSolarRecorder
	service       *Service
	archiveBefore archiveInventory
}

func newPointQueryScenario(t *testing.T) *pointQueryScenario {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	pool, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		cancel()
		t.Fatalf("configure database pool: %v", err)
	}
	firstRun := time.Date(2026, 9, 10, 0, 0, 0, 0, time.UTC)
	scenario := &pointQueryScenario{
		ctx: ctx, cancel: cancel, pool: pool,
		model: "test-point-query-" + t.Name(), gridName: "1km",
		firstRun: firstRun, secondRun: firstRun.Add(48 * time.Hour), concurrentRun: firstRun.Add(96 * time.Hour),
	}
	t.Cleanup(func() {
		cleanupPointQueryDatabase(t, scenario.pool, scenario.model)
		scenario.pool.Close()
		scenario.cancel()
	})
	cleanupPointQueryDatabase(t, scenario.pool, scenario.model)
	scenario.archiveBefore = pointQueryArchiveCounts(t, scenario.pool)
	scenario.promoteInitialRun(t)
	scenario.configure()
	return scenario
}

func (s *pointQueryScenario) promoteInitialRun(t *testing.T) {
	t.Helper()
	pass, runID, err := postgres.NewRunStore(s.pool).BeginPass(s.ctx, s.model, s.gridName, s.firstRun, nil)
	if err != nil {
		t.Fatalf("begin initial promotion pass: %v", err)
	}
	if promoted, err := postgres.NewRunStore(s.pool).PromotePass(s.ctx, pass); err != nil || !promoted {
		t.Fatalf("promote initial run: promoted=%v err=%v", promoted, err)
	}
	s.firstRunID = runID
}

func (s *pointQueryScenario) configure() {
	s.grid = postgres.NewPointGridNormalizer(s.pool)
	s.cache = postgres.NewPointCacheStore(s.pool)
	observer := postgres.NewOperationalStore(s.pool)
	if s.provider == nil {
		s.provider = &pointNumericSequence{model: s.model, grid: s.gridName, runs: []time.Time{s.firstRun, s.secondRun, s.firstRun}}
	}
	if s.solar == nil {
		s.solar = &pointSolarRecorder{}
	}
	s.service = NewService(s.grid, s.provider, s.solar, observer, s.cache, func() time.Time { return s.firstRun.Add(time.Hour) })
	s.service.model, s.service.gridName = s.model, s.gridName
}

func (s *pointQueryScenario) reopenPool(t *testing.T) {
	s.pool.Close()
	pool, err := pgxpool.New(s.ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatalf("reopen database pool: %v", err)
	}
	s.pool = pool
	s.configure()
}

func (s *pointQueryScenario) testMissAndRestartHit(t *testing.T) {
	t.Helper()
	point := forecast.Point{Longitude: -8.5, Latitude: 42.5}
	result, err := s.service.Query(s.ctx, point)
	if err != nil || result.Summary.Outcome != OutcomeCacheFilled || !result.Summary.ObservedRunAdvanced {
		t.Fatalf("initial cache miss: result=%+v err=%v", result.Summary, err)
	}
	s.firstCell, err = s.grid.Normalize(s.ctx, point)
	if err != nil {
		t.Fatalf("normalize initial point: %v", err)
	}
	s.reopenPool(t)
	result, err = s.service.Query(s.ctx, point)
	if err != nil || result.Summary.Outcome != OutcomeCacheHit || s.provider.count() != 1 {
		t.Fatalf("reopened cache hit: result=%+v calls=%d err=%v", result.Summary, s.provider.count(), err)
	}
}

func (s *pointQueryScenario) testAdvanceAndStaleRun(t *testing.T) {
	t.Helper()
	result, err := s.service.Query(s.ctx, forecast.Point{Longitude: -8.5, Latitude: 42.52})
	if err != nil || result.Summary.Outcome != OutcomeCacheFilled || !result.Summary.ObservedRunAdvanced || !result.Summary.GapRecorded || !result.ModelRun.Equal(s.secondRun) {
		t.Fatalf("new-run query: result=%+v err=%v", result.Summary, err)
	}
	assertPointQueryGenerationCount(t, s.pool, s.firstRunID, s.firstCell, 0)
	s.assertPromotedRunUnchanged(t)
	staleSolarCalls := s.solar.calls.Load()
	result, err = s.service.Query(s.ctx, forecast.Point{Longitude: -8.5, Latitude: 42.54})
	if err != nil || result.Summary.Outcome != OutcomeUncachedStaleRun || s.solar.calls.Load() != staleSolarCalls {
		t.Fatalf("stale provider run: result=%+v solar calls=%d err=%v", result.Summary, s.solar.calls.Load(), err)
	}
}

func (s *pointQueryScenario) assertPromotedRunUnchanged(t *testing.T) {
	t.Helper()
	var promotedID int64
	if err := s.pool.QueryRow(s.ctx, `SELECT current_run_id FROM forecast_promoted_runs WHERE model = $1 AND grid = $2`, s.model, s.gridName).Scan(&promotedID); err != nil {
		t.Fatalf("read promoted pointer after point query: %v", err)
	}
	if promotedID != int64(s.firstRunID) {
		t.Fatalf("point query changed promoted run from %d to %d", s.firstRunID, promotedID)
	}
}

func (s *pointQueryScenario) concurrentQueries(t *testing.T, count int) []Result {
	t.Helper()
	s.provider.addRuns(count, s.concurrentRun)
	gate := &pointProviderGate{arrived: make(chan struct{}, count), release: make(chan struct{})}
	s.provider.setGate(gate)
	results := make(chan Result, count)
	errors := make(chan error, count)
	var group sync.WaitGroup
	for range count {
		group.Add(1)
		go func() {
			defer group.Done()
			result, err := s.service.Query(s.ctx, forecast.Point{Longitude: -8.5, Latitude: 42.56})
			if err != nil {
				errors <- err
				return
			}
			results <- result
		}()
	}
	waitForPointProviders(t, s.ctx, gate, count)
	close(gate.release)
	group.Wait()
	close(results)
	close(errors)
	for err := range errors {
		t.Errorf("concurrent point query: %v", err)
	}
	return collectPointResults(results)
}

func waitForPointProviders(t *testing.T, ctx context.Context, gate *pointProviderGate, count int) {
	t.Helper()
	for range count {
		select {
		case <-gate.arrived:
		case <-ctx.Done():
			t.Fatalf("wait for concurrent provider calls: %v", ctx.Err())
		}
	}
}

func collectPointResults(results <-chan Result) []Result {
	var collected []Result
	for result := range results {
		collected = append(collected, result)
	}
	return collected
}

func assertConcurrentPointResults(t *testing.T, results []Result, count int, wantRun time.Time) {
	t.Helper()
	var advances, gaps int
	for _, result := range results {
		if result.Summary.ObservedRunAdvanced {
			advances++
		}
		if result.Summary.GapRecorded {
			gaps++
		}
		if !result.ModelRun.Equal(wantRun) {
			t.Errorf("concurrent query returned run %v, want %v", result.ModelRun, wantRun)
		}
	}
	if len(results) != count || advances != 1 || gaps != 1 {
		t.Fatalf("concurrent results=%d advances=%d gaps=%d", len(results), advances, gaps)
	}
}

type pointProviderGate struct {
	arrived chan struct{}
	release chan struct{}
}

type pointNumericSequence struct {
	mu    sync.Mutex
	model string
	grid  string
	runs  []time.Time
	calls int
	gate  *pointProviderGate
}

func (p *pointNumericSequence) FetchPointNumeric(_ context.Context, point forecast.Point) (forecast.NumericForecast, error) {
	p.mu.Lock()
	if p.calls >= len(p.runs) {
		p.mu.Unlock()
		return forecast.NumericForecast{}, fmt.Errorf("unexpected numeric provider call")
	}
	run := p.runs[p.calls]
	p.calls++
	gate := p.gate
	p.mu.Unlock()
	if gate != nil {
		gate.arrived <- struct{}{}
		<-gate.release
	}
	return forecast.NumericForecast{
		Model: p.model, Grid: p.grid, ModelRun: run, RawResponse: []byte(`{"fixture":"point"}`),
		Values: []forecast.NumericValue{{
			Model: p.model, Grid: p.grid, ModelRun: run, ValidInstant: run.Add(time.Hour),
			Variable: forecast.VariableAirTemperature, Unit: forecast.UnitDegreesCelsius, Value: 17,
			RequestedPoint: point, EffectivePoint: point,
			Provenance: forecast.Provenance{SourceField: "temperature", SourceVersion: "fixture-v1"},
		}},
	}, nil
}

func (p *pointNumericSequence) count() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.calls
}

func (p *pointNumericSequence) addRuns(count int, run time.Time) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for range count {
		p.runs = append(p.runs, run)
	}
}

func (p *pointNumericSequence) setGate(gate *pointProviderGate) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.gate = gate
}

type pointSolarRecorder struct{ calls atomic.Int32 }

func (p *pointSolarRecorder) FetchSolar(_ context.Context, point forecast.Point, start, _ forecast.CivilDate) ([]forecast.SolarDay, []forecast.SolarAbsence, error) {
	p.calls.Add(1)
	return []forecast.SolarDay{{
		Point: point, Date: start, Sunrise: dateInstant(start, 6), SolarNoon: dateInstant(start, 12), Sunset: dateInstant(start, 18),
		Duration: 12 * time.Hour, Provenance: forecast.Provenance{SourceField: "solar", SourceVersion: "fixture-v1"},
	}}, nil, nil
}

type archiveInventory struct{ targets, values, raw, solar, solarAbsences int64 }

func pointQueryArchiveCounts(t *testing.T, pool *pgxpool.Pool) archiveInventory {
	t.Helper()
	var count archiveInventory
	for query, destination := range map[string]*int64{
		`SELECT count(*) FROM forecast_target_revisions`: &count.targets,
		`SELECT count(*) FROM forecast_values`:           &count.values,
		`SELECT count(*) FROM forecast_raw_responses`:    &count.raw,
		`SELECT count(*) FROM forecast_solar_days`:       &count.solar,
		`SELECT count(*) FROM forecast_solar_absences`:   &count.solarAbsences,
	} {
		if err := pool.QueryRow(context.Background(), query).Scan(destination); err != nil {
			t.Fatalf("read monitored archive count: %v", err)
		}
	}
	return count
}

func assertPointQueryGenerationCount(t *testing.T, pool *pgxpool.Pool, runID forecast.RunID, cell forecast.PointGridCell, want int) {
	t.Helper()
	var count int
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM forecast_point_generations WHERE run_id = $1 AND easting_index = $2 AND northing_index = $3`, runID, cell.EastingIndex, cell.NorthingIndex).Scan(&count); err != nil {
		t.Fatalf("count old point generation: %v", err)
	}
	if count != want {
		t.Fatalf("old point generation count = %d, want %d", count, want)
	}
}

func cleanupPointQueryDatabase(t *testing.T, pool *pgxpool.Pool, model string) {
	t.Helper()
	ctx := context.Background()
	if _, err := pool.Exec(ctx, `DELETE FROM forecast_sync_pass_targets WHERE pass_id IN (SELECT p.id FROM forecast_sync_passes p JOIN forecast_runs r ON r.id = p.run_id WHERE r.model = $1)`, model); err != nil {
		t.Errorf("delete point-query pass targets: %v", err)
	}
	if _, err := pool.Exec(ctx, `DELETE FROM forecast_sync_passes WHERE run_id IN (SELECT id FROM forecast_runs WHERE model = $1)`, model); err != nil {
		t.Errorf("delete point-query passes: %v", err)
	}
	if _, err := pool.Exec(ctx, `DELETE FROM forecast_promoted_runs WHERE model = $1`, model); err != nil {
		t.Errorf("delete point-query promoted pointer: %v", err)
	}
	if _, err := pool.Exec(ctx, `DELETE FROM forecast_archive_gaps WHERE model = $1`, model); err != nil {
		t.Errorf("delete point-query gaps: %v", err)
	}
	if _, err := pool.Exec(ctx, `DELETE FROM forecast_observed_runs WHERE model = $1`, model); err != nil {
		t.Errorf("delete point-query observed pointer: %v", err)
	}
	if _, err := pool.Exec(ctx, `DELETE FROM forecast_runs WHERE model = $1`, model); err != nil {
		t.Errorf("delete point-query runs: %v", err)
	}
}

func dateInstant(date forecast.CivilDate, hour int) time.Time {
	return time.Date(date.Year, date.Month, date.Day, hour, 0, 0, 0, time.UTC)
}
