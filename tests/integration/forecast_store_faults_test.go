//go:build integration

package integration_test

import (
	"context"
	"errors"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DeJordev/saefora/internal/forecast"
	forecastpostgres "github.com/DeJordev/saefora/internal/forecast/postgres"
)

var errInjectedFault = errors.New("injected: database operation failed")

// statementFault fails, or runs before, the call-th statement whose text
// contains match, or every such statement when call is 0. A match of
// "BEGIN", "COMMIT" or "ROLLBACK" targets the transaction calls themselves.
type statementFault struct {
	match  string
	call   int
	err    error
	before func()

	mu   sync.Mutex
	seen int
}

// sqlcQuery matches one sqlc query by the name comment sqlc keeps in its text.
func sqlcQuery(name string) string { return "-- name: " + name + " :" }

func (f *statementFault) fire(statement string) error {
	f.mu.Lock()
	hit := strings.Contains(statement, f.match)
	if hit {
		f.seen++
	}
	due := hit && (f.call == 0 || f.seen == f.call)
	f.mu.Unlock()
	if !due {
		return nil
	}
	if f.before != nil {
		f.before()
	}
	return f.err
}

// faultDBTX wraps a real pool and applies fault to its statements and to
// the transactions it begins; everything else reaches PostgreSQL.
type faultDBTX struct {
	pool  *pgxpool.Pool
	fault *statementFault
}

func (d faultDBTX) Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	if err := d.fault.fire(sql); err != nil {
		return pgconn.CommandTag{}, err
	}
	return d.pool.Exec(ctx, sql, args...)
}

func (d faultDBTX) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	if err := d.fault.fire(sql); err != nil {
		return nil, err
	}
	return d.pool.Query(ctx, sql, args...)
}

func (d faultDBTX) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	if err := d.fault.fire(sql); err != nil {
		return failingRow{err: err}
	}
	return d.pool.QueryRow(ctx, sql, args...)
}

func (d faultDBTX) Begin(ctx context.Context) (pgx.Tx, error) {
	if err := d.fault.fire("BEGIN"); err != nil {
		return nil, err
	}
	tx, err := d.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	return faultTx{Tx: tx, fault: d.fault}, nil
}

type faultTx struct {
	pgx.Tx
	fault *statementFault
}

func (t faultTx) Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	if err := t.fault.fire(sql); err != nil {
		return pgconn.CommandTag{}, err
	}
	return t.Tx.Exec(ctx, sql, args...)
}

func (t faultTx) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	if err := t.fault.fire(sql); err != nil {
		return nil, err
	}
	return t.Tx.Query(ctx, sql, args...)
}

func (t faultTx) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	if err := t.fault.fire(sql); err != nil {
		return failingRow{err: err}
	}
	return t.Tx.QueryRow(ctx, sql, args...)
}

func (t faultTx) Commit(ctx context.Context) error {
	if err := t.fault.fire("COMMIT"); err != nil {
		_ = t.Tx.Rollback(ctx)
		return err
	}
	return t.Tx.Commit(ctx)
}

func (t faultTx) Rollback(ctx context.Context) error {
	if err := t.fault.fire("ROLLBACK"); err != nil {
		_ = t.Tx.Rollback(ctx)
		return err
	}
	return t.Tx.Rollback(ctx)
}

// pointCacheFaultScenario observes one current run and returns a complete
// generation for it.
func pointCacheFaultScenario(t *testing.T, pool *pgxpool.Pool) forecast.PointGeneration {
	t.Helper()
	ctx := context.Background()
	model := "point-cache-fault-" + t.Name()
	t.Cleanup(func() { cleanupPointCacheRun(t, pool, model) })
	modelRun := time.Date(2026, 9, 23, 6, 0, 0, 0, time.UTC)
	runID, _, err := observeRun(ctx, pool, model, "1km", modelRun)
	if err != nil {
		t.Fatalf("observe fault run: %v", err)
	}
	cell := forecast.PointGridCell{EastingIndex: 4100, NorthingIndex: 7300, Center: forecast.Point{Longitude: -8.3, Latitude: 42.6}}
	return completePointGeneration(model, runID, modelRun, cell)
}

func faultPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool, err := pgxpool.New(context.Background(), os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatalf("configure database pool: %v", err)
	}
	t.Cleanup(pool.Close)
	return pool
}

// TestForecastPointCacheFillSurfacesEveryStoreFault fails each statement a
// first fill runs; every failure is a storage error that keeps its cause and
// leaves no generation behind.
func TestForecastPointCacheFillSurfacesEveryStoreFault(t *testing.T) {
	for _, match := range []string{
		"BEGIN",
		sqlcQuery("LockCurrentObservedForecastRun"),
		sqlcQuery("InsertForecastPointGeneration"),
		sqlcQuery("GetForecastPointGeneration"),
		sqlcQuery("InsertForecastPointValue"),
		sqlcQuery("InsertForecastPointValueAbsence"),
		sqlcQuery("InsertForecastPointSolarDay"),
		sqlcQuery("InsertForecastPointSolarAbsence"),
		sqlcQuery("InsertForecastPointRawResponse"),
		"COMMIT",
	} {
		t.Run(match, func(t *testing.T) {
			pool := faultPool(t)
			generation := pointCacheFaultScenario(t, pool)
			store := forecastpostgres.NewPointCacheStore(faultDBTX{pool: pool, fault: &statementFault{match: match, call: 1, err: errInjectedFault}})

			_, err := store.Fill(context.Background(), generation)
			if !errors.Is(err, errInjectedFault) || !errors.Is(err, forecastpostgres.ErrPointCacheStorage) {
				t.Fatalf("expected a storage error wrapping the fault, got %v", err)
			}
			if _, hit, err := forecastpostgres.NewPointCacheStore(pool).Get(context.Background(), generation.RunID, generation.Cell); err != nil || hit {
				t.Fatalf("expected no committed generation, hit=%v err=%v", hit, err)
			}
		})
	}
}

// TestForecastPointCacheFillRejectsUnusableRuns covers a run that was never
// observed and a generation whose values name another run.
func TestForecastPointCacheFillRejectsUnusableRuns(t *testing.T) {
	pool := faultPool(t)
	generation := pointCacheFaultScenario(t, pool)
	store := forecastpostgres.NewPointCacheStore(pool)

	unknown := generation
	unknown.RunID = generation.RunID + 1_000_000
	if _, err := store.Fill(context.Background(), unknown); !errors.Is(err, forecast.ErrStalePointGeneration) {
		t.Fatalf("expected an unobserved run to be stale, got %v", err)
	}
	mismatched := generation
	mismatched.Values = append([]forecast.NumericValue(nil), generation.Values...)
	mismatched.Values[0].Model = "other-model"
	if _, err := store.Fill(context.Background(), mismatched); err == nil || !strings.Contains(err.Error(), "does not match its run") {
		t.Fatalf("expected a run mismatch, got %v", err)
	}
}

// TestForecastPointCacheFillLosingARaceSurfacesItsReadFaults fills once, then
// fills the same cell again so the insert affects no row and the store reads
// the winner, failing each step of that path.
func TestForecastPointCacheFillLosingARaceSurfacesItsReadFaults(t *testing.T) {
	cases := []struct {
		name  string
		fault *statementFault
		want  error
	}{
		{"rollback", &statementFault{match: "ROLLBACK", call: 1, err: errInjectedFault}, errInjectedFault},
		{"winner read", &statementFault{match: sqlcQuery("GetForecastPointGeneration"), call: 1, err: errInjectedFault}, errInjectedFault},
		{"winner vanished", &statementFault{match: sqlcQuery("GetForecastPointGeneration"), call: 1, err: pgx.ErrNoRows}, forecast.ErrStalePointGeneration},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			pool := faultPool(t)
			generation := pointCacheFaultScenario(t, pool)
			if _, err := forecastpostgres.NewPointCacheStore(pool).Fill(context.Background(), generation); err != nil {
				t.Fatalf("first fill: %v", err)
			}

			_, err := forecastpostgres.NewPointCacheStore(faultDBTX{pool: pool, fault: tc.fault}).Fill(context.Background(), generation)
			if !errors.Is(err, tc.want) {
				t.Fatalf("expected %v, got %v", tc.want, err)
			}
		})
	}
}

// TestForecastPointCacheGetSurfacesEveryChildReadFault fails each child read
// of a committed generation, and a raw response that cannot be decompressed.
func TestForecastPointCacheGetSurfacesEveryChildReadFault(t *testing.T) {
	for _, name := range []string{
		"ListForecastPointValues",
		"ListForecastPointValueAbsences",
		"ListForecastPointSolarDays",
		"ListForecastPointSolarAbsences",
		"ListForecastPointRawResponses",
		"corrupt raw response",
	} {
		t.Run(name, func(t *testing.T) {
			pool := faultPool(t)
			generation := pointCacheFaultScenario(t, pool)
			if _, err := forecastpostgres.NewPointCacheStore(pool).Fill(context.Background(), generation); err != nil {
				t.Fatalf("fill: %v", err)
			}
			fault := &statementFault{match: sqlcQuery(name), call: 1, err: errInjectedFault}
			want := errInjectedFault
			if name == "corrupt raw response" {
				mustExec(t, pool, `UPDATE forecast_point_raw_responses SET compressed_response = '\x00'::bytea WHERE generation_id IN (
					SELECT g.id FROM forecast_point_generations g WHERE g.run_id = $1)`, int64(generation.RunID))
				fault, want = &statementFault{}, forecastpostgres.ErrPointCacheStorage
			}

			_, hit, err := forecastpostgres.NewPointCacheStore(faultDBTX{pool: pool, fault: fault}).Get(context.Background(), generation.RunID, generation.Cell)
			if hit || !errors.Is(err, want) || !errors.Is(err, forecastpostgres.ErrPointCacheStorage) {
				t.Fatalf("expected a storage error wrapping %v, got hit=%v err=%v", want, hit, err)
			}
		})
	}
}

// TestForecastTargetRegisterSurfacesEveryStoreFault fails each statement a
// registration or move runs, and interleaves a concurrent move.
func TestForecastTargetRegisterSurfacesEveryStoreFault(t *testing.T) {
	cases := []struct {
		name  string
		move  bool
		fault func(concurrentMove func()) *statementFault
		want  string
	}{
		{"revision upsert", false, func(func()) *statementFault {
			return &statementFault{match: sqlcQuery("UpsertForecastTargetRevision"), call: 1, err: errInjectedFault}
		}, "upsert forecast target revision"},
		{"open reference read", false, func(func()) *statementFault {
			return &statementFault{match: sqlcQuery("GetOpenForecastTargetReference"), call: 1, err: errInjectedFault}
		}, "read open forecast target reference"},
		{"open", false, func(func()) *statementFault {
			return &statementFault{match: sqlcQuery("OpenForecastTargetReference"), call: 1, err: errInjectedFault}
		}, "open forecast target reference: injected"},
		{"read after open", false, func(func()) *statementFault {
			return &statementFault{match: sqlcQuery("GetOpenForecastTargetReference"), call: 2, err: errInjectedFault}
		}, "read forecast target reference after opening"},
		{"close for move", true, func(func()) *statementFault {
			return &statementFault{match: sqlcQuery("CloseForecastTargetReference"), call: 1, err: errInjectedFault}
		}, "close forecast target reference for move"},
		{"move open and restore", true, func(func()) *statementFault {
			return &statementFault{match: sqlcQuery("OpenForecastTargetReference"), err: errInjectedFault}
		}, "restoring the prior association also failed"},
		{"concurrent move", true, func(concurrentMove func()) *statementFault {
			return &statementFault{match: sqlcQuery("GetOpenForecastTargetReference"), call: 2, before: concurrentMove}
		}, "was concurrently moved"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			pool := faultPool(t)
			points := make([]forecast.Point, 3)
			for i := range points {
				latitude, longitude := uniqueCoordinate(t)
				t.Cleanup(func() { deleteForecastTargetRevisionAtPoint(t, pool, latitude, longitude) })
				points[i] = forecast.Point{Latitude: latitude, Longitude: longitude}
			}
			reference := uniqueSourceReference(t)
			registry := forecastpostgres.NewTargetRegistry(pool)
			if tc.move {
				if _, err := registry.Register(ctx, "route-catalog", reference, points[0]); err != nil {
					t.Fatalf("register original: %v", err)
				}
			}
			concurrentMove := func() {
				if _, err := registry.Register(ctx, "route-catalog", reference, points[2]); err != nil {
					t.Errorf("concurrent move: %v", err)
				}
			}
			_, err := forecastpostgres.NewTargetRegistry(faultDBTX{pool: pool, fault: tc.fault(concurrentMove)}).Register(ctx, "route-catalog", reference, points[1])
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("expected error containing %q, got %v", tc.want, err)
			}
		})
	}
}
