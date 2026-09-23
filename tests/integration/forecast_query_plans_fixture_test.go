//go:build integration

package integration_test

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DeJordev/saefora/internal/forecast"
)

// volumeFixture writes a synthetic archive directly with set-based SQL, so
// query plans can be measured at a representative volume without running
// the ingestion stores row by row. Every value is a pure function of
// (revision, run, instant, variable): the same parameters always write the
// same rows. Runs are daily at 00:00Z, as WRF 1 km publishes them, and run 0
// is the newest. Every generated run has one terminal pass, so each one is
// eligible for an exact read, and run 0 is promoted.
type volumeFixture struct {
	t         *testing.T
	pool      *pgxpool.Pool
	model     string
	newest    time.Time
	hours     int
	revisions []int64
	depth     int
}

// volumeGrid is the only grid the fixture writes.
const volumeGrid = "1km"

// volumeLongitude keeps the fixture's coordinates apart from every other
// fixture's, so the UNIQUE (latitude, longitude) constraint never collides.
const volumeLongitude = -7.123

// volumeVariableCount is the number of rows in volumeVariables.
const volumeVariableCount = 8

// volumeVariables are the eight canonical numeric variables with the source
// field each one is normalized from. Their order is the one values are
// written in, and position 2 is the one absences replace.
const volumeVariables = `(VALUES
	(1, 'air_temperature', 'degrees_celsius', 'temperature'),
	(2, 'hourly_precipitation', 'millimetres', 'precipitation_amount'),
	(3, 'wind_speed', 'metres_per_second', 'wind'),
	(4, 'wind_direction', 'degrees', 'wind'),
	(5, 'relative_humidity', 'percent', 'relative_humidity'),
	(6, 'cloud_cover', 'percent', 'cloud_area_fraction'),
	(7, 'sea_level_pressure', 'hectopascals', 'sea_level_pressure'),
	(8, 'snow_level', 'metres', 'snow_level')) AS v(n, variable, unit, source_field)`

// volumeCells joins every run with every fixture revision and hourly
// instant; volumeNewRuns keeps only the runs being added. Their parameters
// are $1 model, $2 revisions, $3 newest new run, $4 oldest new run and $5
// hours per run. Revision position t.n and the run's day number feed the
// value functions.
const (
	volumeCells = `
		FROM forecast_runs r
		CROSS JOIN unnest($2::bigint[]) WITH ORDINALITY AS t(id, n)
		JOIN forecast_target_revisions tr ON tr.id = t.id
		CROSS JOIN generate_series(0, $5::int - 1) AS h`
	volumeNewRuns = `r.model = $1 AND r.model_run BETWEEN $4 AND $3`
)

// volumeAbsent selects the cells whose precipitation is an explicit
// source_absent absence instead of a value: the last instant of every fifth
// revision, a small fixed share of every run. absences mirrors it.
const volumeAbsent = `h = $5::int - 1 AND t.n % 5 = 0`

// volumeOrder writes each run's rows together, oldest run first as
// ingestion would, grouped by revision the way one target is ingested at a
// time.
const volumeOrder = `ORDER BY r.model_run, t.n, h`

func newVolumeFixture(t *testing.T, pool *pgxpool.Pool, targets, hours int) *volumeFixture {
	t.Helper()
	f := &volumeFixture{
		t:      t,
		pool:   pool,
		model:  "query-plans-test",
		newest: time.Date(2026, 9, 21, 0, 0, 0, 0, time.UTC),
		hours:  hours,
	}
	f.compact()
	t.Cleanup(f.cleanup)
	for i := range targets {
		var id int64
		err := pool.QueryRow(context.Background(),
			`INSERT INTO forecast_target_revisions (latitude, longitude) VALUES ($1, $2) RETURNING id`,
			43.2+float64(i)*0.001, volumeLongitude).Scan(&id)
		if err != nil {
			t.Fatalf("insert fixture target revision: %v", err)
		}
		f.revisions = append(f.revisions, id)
	}
	return f
}

func (f *volumeFixture) cleanup() {
	t, pool := f.t, f.pool
	mustExec(t, pool, `DELETE FROM forecast_sync_pass_targets WHERE pass_id IN (
		SELECT sp.id FROM forecast_sync_passes sp JOIN forecast_runs r ON r.id = sp.run_id WHERE r.model = $1)`, f.model)
	mustExec(t, pool, `DELETE FROM forecast_sync_passes WHERE run_id IN (SELECT id FROM forecast_runs WHERE model = $1)`, f.model)
	mustExec(t, pool, `DELETE FROM forecast_observed_runs WHERE model = $1`, f.model)
	mustExec(t, pool, `DELETE FROM forecast_promoted_runs WHERE model = $1`, f.model)
	mustExec(t, pool, `DELETE FROM forecast_runs WHERE model = $1`, f.model)
	for _, table := range []string{"forecast_values", "forecast_sky_conditions", "forecast_value_absences", "forecast_solar_days"} {
		mustExec(t, pool, `DELETE FROM `+table+` WHERE target_revision_id = ANY($1)`, f.revisions)
	}
	mustExec(t, pool, `DELETE FROM forecast_target_revisions WHERE id = ANY($1)`, f.revisions)
	f.compact()
}

// volumeTables are the tables the fixture writes and the reads measure.
const volumeTables = `forecast_runs, forecast_sync_passes, forecast_sync_pass_targets, forecast_values,
	forecast_value_absences, forecast_sky_conditions, forecast_solar_days, forecast_target_revisions`

// compact rewrites the volume tables without the pages that deleted rows
// left empty. Rows are unchanged. Without it, a table keeps the size of the
// deepest archive any earlier run loaded, and a sequential scan would cost
// the same at every depth. Running it before loading and after cleanup makes
// the measurement start from the same physical state every time.
func (f *volumeFixture) compact() {
	f.t.Helper()
	mustExec(f.t, f.pool, `VACUUM (FULL, ANALYZE) `+volumeTables)
}

// run returns the n-th generated run; run 0 is the newest.
func (f *volumeFixture) run(n int) time.Time {
	return f.newest.AddDate(0, 0, -n)
}

// revisionIDs returns the fixture revisions as domain identifiers.
func (f *volumeFixture) revisionIDs() []forecast.TargetRevisionID {
	ids := make([]forecast.TargetRevisionID, len(f.revisions))
	for i, id := range f.revisions {
		ids[i] = forecast.TargetRevisionID(id)
	}
	return ids
}

// absences returns how many absences each run holds for revision: one for
// every fifth revision (t.n in volumeAbsent counts from 1), none otherwise.
func (f *volumeFixture) absences(revision forecast.TargetRevisionID) int {
	for i, id := range f.revisions {
		if forecast.TargetRevisionID(id) == revision {
			if (i+1)%5 == 0 {
				return 1
			}
			return 0
		}
	}
	f.t.Fatalf("revision %d is not part of the fixture", revision)
	return 0
}

// deepen extends the archive to depth runs by generating the runs older
// than the current oldest one, then refreshes statistics and the visibility
// map so the plans measured next do not depend on autovacuum timing.
func (f *volumeFixture) deepen(depth int) {
	f.t.Helper()
	if depth <= f.depth {
		f.t.Fatalf("deepen to %d runs, already at %d", depth, f.depth)
	}
	started := time.Now()
	defer func() { f.t.Logf("deepened to %d runs in %s", depth, time.Since(started).Round(time.Second)) }()
	newest, oldest := f.run(f.depth), f.run(depth-1)
	f.writeRuns(newest, oldest, depth-f.depth)
	f.writeArchive(newest, oldest)
	f.depth = depth
	mustExec(f.t, f.pool, `VACUUM (ANALYZE) `+volumeTables)
}

// writeRuns writes count runs from newest back to oldest, each with one
// pass in which every fixture revision was attempted successfully. The
// first call also points the promoted and observed runs at the newest run.
func (f *volumeFixture) writeRuns(newest, oldest time.Time, count int) {
	f.t.Helper()
	mustExec(f.t, f.pool, `INSERT INTO forecast_runs (model, grid, model_run)
		SELECT $1, '`+volumeGrid+`', $2::timestamptz - k * interval '24 hours'
		FROM generate_series($3::int - 1, 0, -1) AS k`, f.model, newest, count)
	mustExec(f.t, f.pool, `INSERT INTO forecast_sync_passes (run_id)
		SELECT id FROM forecast_runs WHERE model = $1 AND model_run BETWEEN $3 AND $2
		ORDER BY model_run`, f.model, newest, oldest)
	mustExec(f.t, f.pool, `INSERT INTO forecast_sync_pass_targets (pass_id, target_revision_id, attempted_at, succeeded)
		SELECT sp.id, t.id, r.model_run + interval '1 hour', true
		FROM forecast_sync_passes sp
		JOIN forecast_runs r ON r.id = sp.run_id
		CROSS JOIN unnest($2::bigint[]) WITH ORDINALITY AS t(id, n)
		WHERE r.model = $1 AND r.model_run BETWEEN $4 AND $3
		ORDER BY r.model_run, t.n`, f.model, f.revisions, newest, oldest)
	if f.depth == 0 {
		for _, pointer := range []string{"forecast_promoted_runs", "forecast_observed_runs"} {
			mustExec(f.t, f.pool, `INSERT INTO `+pointer+` (model, grid, current_run_id)
				SELECT model, grid, id FROM forecast_runs WHERE model = $1 AND model_run = $2`, f.model, f.newest)
		}
	}
}

// writeArchive writes the values, absences, sky conditions and solar days
// of the runs from newest back to oldest.
func (f *volumeFixture) writeArchive(newest, oldest time.Time) {
	f.t.Helper()
	cells := []any{f.model, f.revisions, newest, oldest, f.hours}
	mustExec(f.t, f.pool, `INSERT INTO forecast_values (target_revision_id, model, grid, model_run, valid_instant, variable, unit, value,
			effective_latitude, effective_longitude, source_field, source_version)
		SELECT tr.id, r.model, r.grid, r.model_run, r.model_run + h * interval '1 hour', v.variable, v.unit,
			((t.n * 7 + ((r.model_run AT TIME ZONE 'UTC')::date - DATE '2000-01-01') * 3 + h * 5 + v.n * 11) % 97) / 4.0,
			tr.latitude, tr.longitude, v.source_field, 'v5'`+volumeCells+`
		CROSS JOIN `+volumeVariables+`
		WHERE `+volumeNewRuns+` AND NOT (v.n = 2 AND `+volumeAbsent+`)
		`+volumeOrder+`, v.n`, cells...)
	mustExec(f.t, f.pool, `INSERT INTO forecast_value_absences (target_revision_id, model, grid, model_run, valid_instant, source_field, cause, detail)
		SELECT tr.id, r.model, r.grid, r.model_run, r.model_run + h * interval '1 hour', 'precipitation_amount', 'source_absent', ''`+
		volumeCells+`
		WHERE `+volumeNewRuns+` AND `+volumeAbsent+`
		`+volumeOrder, cells...)
	mustExec(f.t, f.pool, `INSERT INTO forecast_sky_conditions (target_revision_id, model, grid, model_run, valid_instant, code,
			effective_latitude, effective_longitude, source_field, source_version)
		SELECT tr.id, r.model, r.grid, r.model_run, r.model_run + h * interval '1 hour', ((t.n + h) % 3 + 101)::text,
			tr.latitude, tr.longitude, 'sky_state', 'v5'`+volumeCells+`
		WHERE `+volumeNewRuns+`
		`+volumeOrder, cells...)
	// Solar days cover every UTC civil date the new runs' instants reach,
	// skipping the dates an existing run already covers.
	mustExec(f.t, f.pool, `INSERT INTO forecast_solar_days (target_revision_id, civil_date, sunrise, solar_noon, sunset,
			duration_seconds, source_field, source_version)
		SELECT t.id, d::date, (d + interval '7 hours 30 minutes') AT TIME ZONE 'UTC',
			(d + interval '13 hours 30 minutes') AT TIME ZONE 'UTC', (d + interval '19 hours 30 minutes') AT TIME ZONE 'UTC',
			43200, 'solar', 'v5'
		FROM unnest($1::bigint[]) WITH ORDINALITY AS t(id, n)
		CROSS JOIN generate_series(($3::timestamptz AT TIME ZONE 'UTC')::date::timestamp,
			(($2::timestamptz + ($4::int - 1) * interval '1 hour') AT TIME ZONE 'UTC')::date::timestamp, interval '1 day') AS d
		ORDER BY d, t.n
		ON CONFLICT (target_revision_id, civil_date) DO NOTHING`, f.revisions, newest, oldest, f.hours)
}

// newVolumePool opens a pool whose connections report every statement to
// tracer.
func newVolumePool(t *testing.T, tracer *statementRecorder) *pgxpool.Pool {
	t.Helper()
	config, err := pgxpool.ParseConfig(os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatalf("parse database URL: %v", err)
	}
	config.ConnConfig.Tracer = tracer
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatalf("configure database pool: %v", err)
	}
	t.Cleanup(pool.Close)
	return pool
}
