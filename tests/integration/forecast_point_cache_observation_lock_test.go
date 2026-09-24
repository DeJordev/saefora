//go:build integration

package integration_test

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/DeJordev/saefora/internal/forecast"
	forecastpostgres "github.com/DeJordev/saefora/internal/forecast/postgres"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// TestForecastPointCacheFillDuringCurrentRunReobservationDoesNotDeadlock
// forces the interleaving in which a non-advancing observation has already
// upserted the current run row and waits on the observed pointer while a fill
// for that run holds the pointer and inserts its generation. The run-row
// upsert must not take a key lock that the generation's foreign-key check
// waits on, or the two transactions deadlock.
func TestForecastPointCacheFillDuringCurrentRunReobservationDoesNotDeadlock(t *testing.T) {
	observers := []struct {
		name    string
		observe func(ctx context.Context, db *pgxpool.Conn, model, grid string, modelRun time.Time) error
	}{
		{name: "point", observe: func(ctx context.Context, db *pgxpool.Conn, model, grid string, modelRun time.Time) error {
			_, advanced, err := observeRun(ctx, db, model, grid, modelRun)
			if err == nil && advanced {
				return errors.New("re-observing the current run reported an advance")
			}
			return err
		}},
		{name: "sync", observe: func(ctx context.Context, db *pgxpool.Conn, model, grid string, modelRun time.Time) error {
			_, _, err := forecastpostgres.NewOperationalStore(db).ObserveRunAndRecordGap(ctx, model, grid, modelRun)
			return err
		}},
	}
	for _, observer := range observers {
		t.Run(observer.name, func(t *testing.T) {
			ctx := context.Background()
			pool, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
			if err != nil {
				t.Fatalf("configure database pool: %v", err)
			}
			t.Cleanup(pool.Close)
			model := "point-cache-reobserve-" + t.Name()
			defer cleanupPointCacheRun(t, pool, model)
			grid := "1km"
			modelRun := time.Date(2026, 9, 23, 6, 0, 0, 0, time.UTC)
			runID := observeNewRun(ctx, t, pool, "observe current run", model, grid, modelRun)

			// A shared pointer lock parks the observer after its run upsert.
			blocker := shareLockObservedPointer(ctx, t, pool, model, grid)
			defer blocker.Rollback(ctx)

			observerConn := acquireConn(t, pool)
			observed := make(chan error, 1)
			go func() { observed <- observer.observe(ctx, observerConn, model, grid, modelRun) }()
			waitForDatabaseLockWait(t, pool, observerConn.Conn().PgConn().PID())

			fillerConn := acquireConn(t, pool)
			cell := forecast.PointGridCell{EastingIndex: 5100, NorthingIndex: 9300, Center: forecast.Point{Longitude: -8.2, Latitude: 42.7}}
			filled := make(chan error, 1)
			go func() {
				_, err := forecastpostgres.NewPointCacheStore(fillerConn).Fill(ctx, completePointGeneration(model, runID, modelRun, cell))
				filled <- err
			}()
			fillErr, fillDone := waitForLockWaitOrResult(t, pool, fillerConn.Conn().PgConn().PID(), filled)

			if err := blocker.Commit(ctx); err != nil {
				t.Fatalf("release observed pointer: %v", err)
			}
			assertFillAndReobservationFinish(t, fillErr, fillDone, filled, observed)
			assertPointGenerationCounts(t, pool, runID, cell, 1, 1, 1, 1, 1, 2)
		})
	}
}

// shareLockObservedPointer opens a transaction holding a shared lock on
// model's observed pointer for grid; the caller ends it.
func shareLockObservedPointer(ctx context.Context, t *testing.T, pool *pgxpool.Pool, model, grid string) pgx.Tx {
	t.Helper()
	blocker, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin pointer blocker: %v", err)
	}
	if _, err := blocker.Exec(ctx, `SELECT 1 FROM forecast_observed_runs WHERE model = $1 AND grid = $2 FOR SHARE`, model, grid); err != nil {
		_ = blocker.Rollback(ctx)
		t.Fatalf("lock observed pointer: %v", err)
	}
	return blocker
}

// assertFillAndReobservationFinish requires the fill, unless it already
// finished with fillErr, and the re-observation both to finish without
// error.
func assertFillAndReobservationFinish(t *testing.T, fillErr error, fillDone bool, filled, observed <-chan error) {
	t.Helper()
	if !fillDone {
		fillErr = awaitResult(t, "point fill", filled)
	}
	if fillErr != nil {
		t.Fatalf("fill concurrent with current-run re-observation: %v", fillErr)
	}
	if err := awaitResult(t, "observation", observed); err != nil {
		t.Fatalf("re-observe current run concurrent with fill: %v", err)
	}
}

func acquireConn(t *testing.T, pool *pgxpool.Pool) *pgxpool.Conn {
	t.Helper()
	conn, err := pool.Acquire(context.Background())
	if err != nil {
		t.Fatalf("acquire database connection: %v", err)
	}
	t.Cleanup(conn.Release)
	return conn
}

// waitForLockWaitOrResult returns once pid waits on a database lock or its
// operation has finished, reporting the result in the latter case.
func waitForLockWaitOrResult(t *testing.T, pool *pgxpool.Pool, pid uint32, result <-chan error) (error, bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		select {
		case err := <-result:
			return err, true
		default:
		}
		var waitEvent string
		if err := pool.QueryRow(context.Background(), `SELECT COALESCE(wait_event_type, '') FROM pg_stat_activity WHERE pid = $1`, pid).Scan(&waitEvent); err != nil {
			t.Fatalf("inspect lock state: %v", err)
		}
		if waitEvent == "Lock" {
			return nil, false
		}
		if time.Now().After(deadline) {
			t.Fatalf("operation neither finished nor waited on a lock; last wait event %q", waitEvent)
		}
		time.Sleep(time.Millisecond)
	}
}

func awaitResult(t *testing.T, name string, result <-chan error) error {
	t.Helper()
	select {
	case err := <-result:
		return err
	case <-time.After(10 * time.Second):
		t.Fatalf("%s did not finish", name)
		return nil
	}
}
