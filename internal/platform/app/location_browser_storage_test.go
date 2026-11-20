//go:build integration

package app

import (
	"context"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/DeJordev/saefora/internal/forecast"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// The location browser smoke's storage view: the owned run's point cache by
// cell, the one deletion the failure journey needs, and the rule that
// nothing outside the owned cache changes. Control effects run on the
// control listener's goroutines, so these report errors instead of failing
// the test themselves.

// smokeCacheTables are the generation's dependent rows, all cascading from it.
var smokeCacheTables = []string{"forecast_point_values", "forecast_point_value_absences", "forecast_point_solar_days",
	"forecast_point_solar_absences", "forecast_point_raw_responses"}

// smokeStorage observes the database through the owner's pool.
type smokeStorage struct {
	pool   *pgxpool.Pool
	runID  int64
	before storageSnapshot // taken once the run was owned
}

// fingerprints is snapshotRows without a test: MD5 per row as a change
// detector, sorted, preserving duplicates.
func fingerprints(ctx context.Context, pool *pgxpool.Pool, table, filter string, args ...any) ([]string, error) {
	rows, err := pool.Query(ctx, "SELECT md5(row_to_json(snapshot_row)::text) FROM "+
		pgx.Identifier{"public", table}.Sanitize()+" AS snapshot_row "+filter+" ORDER BY 1", args...)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", table, err)
	}
	values, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", table, err)
	}
	return values, nil
}

// snapshot is takeSnapshot without a test.
func (s smokeStorage) snapshot(ctx context.Context) (storageSnapshot, error) {
	rows, err := s.pool.Query(ctx, `SELECT table_name FROM information_schema.tables WHERE table_schema = 'public' AND table_type = 'BASE TABLE'`)
	if err != nil {
		return nil, fmt.Errorf("list tables: %w", err)
	}
	tables, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, fmt.Errorf("list tables: %w", err)
	}
	snapshot := storageSnapshot{}
	for _, table := range tables {
		if snapshot[table], err = fingerprints(ctx, s.pool, table, ""); err != nil {
			return nil, err
		}
	}
	return snapshot, nil
}

// cache fingerprints the owned generations matching filter (on run_id = $1)
// and every dependent row.
func (s smokeStorage) cache(ctx context.Context, filter string, args ...any) (storageSnapshot, error) {
	args = append([]any{s.runID}, args...)
	generations, err := fingerprints(ctx, s.pool, "forecast_point_generations", "WHERE run_id = $1"+filter, args...)
	if err != nil {
		return nil, err
	}
	owned := storageSnapshot{"forecast_point_generations": generations}
	for _, table := range smokeCacheTables {
		owned[table], err = fingerprints(ctx, s.pool, table,
			"WHERE generation_id IN (SELECT id FROM forecast_point_generations WHERE run_id = $1"+filter+")", args...)
		if err != nil {
			return nil, err
		}
	}
	return owned, nil
}

const smokeCellFilter = " AND easting_index = $2 AND northing_index = $3"

// cachedCell requires exactly one complete owned generation for cell and
// returns its fingerprint.
func (s smokeStorage) cachedCell(ctx context.Context, cell smokeCell, schedule smokeSchedule) (storageSnapshot, error) {
	rows, err := s.cache(ctx, smokeCellFilter, cell.easting, cell.northing)
	if err != nil {
		return nil, err
	}
	hours := int(schedule.horizonEnd.Sub(schedule.modelRun)/time.Hour) + 1
	days := int(schedule.horizonEnd.Truncate(24*time.Hour).Sub(schedule.modelRun.Truncate(24*time.Hour))/(24*time.Hour)) + 1
	want := map[string]int{
		"forecast_point_generations":    1,
		"forecast_point_values":         hours * len(cell.effectiveByVariable()),
		"forecast_point_value_absences": 0,
		"forecast_point_solar_days":     days,
		"forecast_point_solar_absences": 0,
		"forecast_point_raw_responses":  1,
	}
	for table, count := range want {
		if got := len(rows[table]); got != count {
			return nil, fmt.Errorf("cell %d/%d has %d %s rows, want %d", cell.easting, cell.northing, got, table, count)
		}
	}
	if err := s.verifyCachedHours(ctx, cell, schedule, hours); err != nil {
		return nil, err
	}
	return rows, s.verifyCachedSolarDays(ctx, cell, schedule, days)
}

func (s smokeStorage) verifyCachedHours(ctx context.Context, cell smokeCell, schedule smokeSchedule, hours int) error {
	rows, err := s.pool.Query(ctx, `SELECT variable, effective_longitude, effective_latitude, count(DISTINCT valid_instant)
		FROM forecast_point_values WHERE generation_id IN
		(SELECT id FROM forecast_point_generations WHERE run_id = $1`+smokeCellFilter+`)
		AND valid_instant BETWEEN $4 AND $5 AND extract(epoch FROM valid_instant) % 3600 = 0
		GROUP BY variable, effective_longitude, effective_latitude`,
		s.runID, cell.easting, cell.northing, schedule.modelRun, schedule.horizonEnd)
	if err != nil {
		return fmt.Errorf("read effective cache points: %w", err)
	}
	defer rows.Close()
	expected := cell.effectiveByVariable()
	for rows.Next() {
		var variable string
		var point forecast.Point
		var count int
		if err := rows.Scan(&variable, &point.Longitude, &point.Latitude, &count); err != nil {
			return fmt.Errorf("read effective cache point: %w", err)
		}
		if want, exists := expected[variable]; !exists || !nearPoint(want, point, 1e-9) || count != hours {
			return fmt.Errorf("cached effective point or hourly count differs from the fixture")
		}
		delete(expected, variable)
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("read effective cache points: %w", err)
	}
	if len(expected) != 0 {
		return fmt.Errorf("cache is missing %d expected variables", len(expected))
	}
	return nil
}

func (s smokeStorage) verifyCachedSolarDays(ctx context.Context, cell smokeCell, schedule smokeSchedule, days int) error {
	var count int
	err := s.pool.QueryRow(ctx, `SELECT count(*) FROM forecast_point_solar_days WHERE generation_id IN
		(SELECT id FROM forecast_point_generations WHERE run_id = $1`+smokeCellFilter+`)
		AND civil_date BETWEEN ($4::timestamptz AT TIME ZONE 'UTC')::date AND ($5::timestamptz AT TIME ZONE 'UTC')::date`,
		s.runID, cell.easting, cell.northing, schedule.modelRun, schedule.horizonEnd).Scan(&count)
	if err != nil {
		return fmt.Errorf("read cached solar days: %w", err)
	}
	if count != days {
		return fmt.Errorf("cache has %d of %d expected UTC solar days", count, days)
	}
	return nil
}

// uncachedCell requires no owned row for cell.
func (s smokeStorage) uncachedCell(ctx context.Context, cell smokeCell) error {
	rows, err := s.cache(ctx, smokeCellFilter, cell.easting, cell.northing)
	if err != nil {
		return err
	}
	for table, values := range rows {
		if len(values) != 0 {
			return fmt.Errorf("cell %d/%d keeps %d %s rows", cell.easting, cell.northing, len(values), table)
		}
	}
	return nil
}

// dropCell deletes the owned generation of cell, which cascades to its rows,
// and reports how many it deleted (the cell is unique per run). It is test
// setup for an actual miss, not production expiry: it touches only the
// owned run and that exact cell.
func (s smokeStorage) dropCell(ctx context.Context, cell smokeCell) (int64, error) {
	tag, err := s.pool.Exec(ctx, `DELETE FROM forecast_point_generations WHERE run_id = $1`+smokeCellFilter,
		s.runID, cell.easting, cell.northing)
	if err != nil {
		return 0, fmt.Errorf("drop owned generation: %w", err)
	}
	return tag.RowsAffected(), nil
}

// onlyOwnedCacheChanged requires every table to equal the owned-run
// snapshot plus the owned cache: no target, archive value, promotion, sync
// or monitored raw response appears.
func (s smokeStorage) onlyOwnedCacheChanged(ctx context.Context) error {
	coordinate, named := smokeCoordinateCase.cell, smokeNamedCase.cell
	owned, err := s.cache(ctx, " AND (easting_index, northing_index) IN (($2, $3), ($4, $5))",
		coordinate.easting, coordinate.northing, named.easting, named.northing)
	if err != nil {
		return err
	}
	now, err := s.snapshot(ctx)
	if err != nil {
		return err
	}
	if changed := snapshotChanges(s.before, now, owned); len(changed) != 0 {
		slices.Sort(changed)
		return fmt.Errorf("storage changed beyond the owned cache: %v", changed)
	}
	return nil
}

// reserveSmoke holds the smoke's session advisory lock on a dedicated
// connection, so a second smoke owner refuses before writing. The returned
// function releases it.
func reserveSmoke(ctx context.Context, pool *pgxpool.Pool) (func(), error) {
	conn, err := pool.Acquire(ctx)
	if err != nil {
		return nil, fmt.Errorf("reserve smoke: %w", err)
	}
	var reserved bool
	if err := conn.QueryRow(ctx, `SELECT pg_try_advisory_lock($1)`, smokeReservationKey).Scan(&reserved); err != nil || !reserved {
		conn.Release()
		if err == nil {
			err = errSmokeReserved
		}
		return nil, err
	}
	return func() {
		ctx, cancel := context.WithTimeout(context.Background(), smokeDatabaseBound)
		defer cancel()
		var released bool
		if err := conn.QueryRow(ctx, `SELECT pg_advisory_unlock($1)`, smokeReservationKey).Scan(&released); err != nil || !released {
			// Closing a connection that cannot confirm the release ends its session lock.
			_ = conn.Conn().Close(ctx)
		}
		conn.Release()
	}, nil
}

// outsidePool is a pool the owner does not own, so a test can observe the
// database before the owner starts and after its cleanup has finished.
func outsidePool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), smokeDatabaseBound)
	defer cancel()
	pool, err := pgxpool.New(ctx, testDatabaseURL(t))
	if err != nil {
		t.Fatal("open outside pool failed")
	}
	t.Cleanup(pool.Close)
	return pool
}

// assertReleased requires the database to equal before exactly and the
// smoke reservation to be free again.
func assertReleased(t *testing.T, pool *pgxpool.Pool, before storageSnapshot) {
	t.Helper()
	if changed := snapshotChanges(before, takeSnapshot(t, pool), nil); len(changed) != 0 {
		t.Errorf("owner left changes in %v", changed)
	}
	ctx, cancel := context.WithTimeout(context.Background(), smokeDatabaseBound)
	defer cancel()
	var free bool
	if err := pool.QueryRow(ctx, `SELECT pg_try_advisory_lock($1)`, smokeReservationKey).Scan(&free); err != nil || !free {
		t.Fatalf("smoke reservation still held (%v)", err)
	}
	if _, err := pool.Exec(ctx, `SELECT pg_advisory_unlock($1)`, smokeReservationKey); err != nil {
		t.Fatalf("release probe reservation: %v", err)
	}
}
