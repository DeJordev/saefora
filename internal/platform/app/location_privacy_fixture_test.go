//go:build integration

package app

import (
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"io"
	"log"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DeJordev/saefora/db/migrations"
	"github.com/DeJordev/saefora/internal/forecast"
	forecastpostgres "github.com/DeJordev/saefora/internal/forecast/postgres"
)

// privacyAPI is the production assembly serving a real loopback listener over
// the local database, controlled name and weather sources and captured logs.
// Its forecast run is owned: cleanup restores the previously observed run.
type privacyAPI struct {
	baseURL string
	client  *http.Client
	pool    *pgxpool.Pool
	runID   int64
	weather *weatherSource
	names   *nameSources
	logs    *lockedBuffer
}

// lockedBuffer collects log output written by serving goroutines.
type lockedBuffer struct {
	mu     sync.Mutex
	buffer bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buffer.Write(p)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buffer.String()
}

// checkLocalDatabaseURL accepts only a PostgreSQL address on a loopback host,
// including host overrides and fallbacks before connecting. Its error never repeats the
// address, which carries a credential.
func checkLocalDatabaseURL(raw string) error {
	parsed, err := url.Parse(raw)
	if err != nil || (parsed.Scheme != "postgres" && parsed.Scheme != "postgresql") {
		return errors.New("DATABASE_URL is not a PostgreSQL URL")
	}
	config, err := pgx.ParseConfig(raw)
	if err != nil {
		return errors.New("DATABASE_URL has invalid PostgreSQL settings")
	}
	hosts := []string{config.Host}
	for _, fallback := range config.Fallbacks {
		hosts = append(hosts, fallback.Host)
	}
	for _, host := range hosts {
		if ip := net.ParseIP(host); host != "localhost" && (ip == nil || !ip.IsLoopback()) {
			return errors.New("DATABASE_URL does not name only loopback hosts")
		}
	}
	return nil
}

// startPrivacyAPI composes production dispatch over the local database and
// checks its schema before any write. The forecast run is installed with
// modelRun one hour before now, because consultation reads the wall clock:
// the served windows must start within the run's twelve fixture hours.
func startPrivacyAPI(t *testing.T) *privacyAPI {
	t.Helper()
	databaseURL := testDatabaseURL(t)
	if err := checkLocalDatabaseURL(databaseURL); err != nil {
		t.Fatal(err)
	}
	expected, err := migrations.ExpectedVersion()
	if err != nil {
		t.Fatalf("embedded schema version: %v", err)
	}
	modelRun := time.Now().UTC().Truncate(time.Hour).Add(-time.Hour)
	api := &privacyAPI{client: &http.Client{Timeout: 20 * time.Second}, weather: newWeatherSource(t, modelRun),
		names: newNameSources(), logs: captureProcessLogs(t)}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	deps, err := openPostgresWithProviders(ctx, databaseURL, expected, api.weather.provider(), fixtureNames(api.names.upstream))
	if err != nil {
		t.Fatal("open dependencies failed")
	}
	t.Cleanup(deps.Close)
	if err := deps.Ready(ctx); err != nil {
		t.Fatalf("local database is not at the embedded schema: %v", err)
	}
	api.pool = deps.(postgresDependencies).pool
	api.runID = ownObservedRun(t, api.pool, modelRun)
	api.serve(t, deps)
	return api
}

func testDatabaseURL(t *testing.T) string {
	t.Helper()
	value := os.Getenv("DATABASE_URL")
	if value == "" {
		t.Fatal("DATABASE_URL is empty; run through make test-integration")
	}
	if err := checkLocalDatabaseURL(value); err != nil {
		t.Fatal(err)
	}
	return value
}

// captureProcessLogs sends the process-global loggers, which the server's
// own logger also writes to, into one buffer. Callers must not run in parallel.
func captureProcessLogs(t *testing.T) *lockedBuffer {
	t.Helper()
	logs := &lockedBuffer{}
	previousSlog, previousOutput := slog.Default(), log.Writer()
	slog.SetDefault(slog.New(slog.NewTextHandler(logs, &slog.HandlerOptions{Level: slog.LevelDebug})))
	log.SetOutput(logs)
	t.Cleanup(func() {
		slog.SetDefault(previousSlog)
		log.SetOutput(previousOutput)
	})
	return logs
}

// serve runs newAPIServer on a loopback listener; cleanup shuts it down and
// requires Serve to return.
func (a *privacyAPI) serve(t *testing.T, deps dependencies) {
	t.Helper()
	configuration := assemblyConfig()
	configuration.ForecastAPIKey = privacyForecastKey
	server, err := newAPIServer(configuration, deps, slog.Default())
	if err != nil {
		t.Fatalf("assemble server: %v", err)
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	a.baseURL = "http://" + listener.Addr().String()
	served := make(chan error, 1)
	go func() { served <- server.Serve(listener) }()
	t.Cleanup(func() {
		a.client.CloseIdleConnections()
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := server.Shutdown(ctx); err != nil {
			t.Errorf("shut down API: %v", err)
		}
		if err := <-served; !errors.Is(err, http.ErrServerClosed) {
			t.Errorf("serve: %v", err)
		}
	})
}

// ownObservedRun installs an owned WRF 1 km run as the observed run. Its
// cleanup is registered before the first write: it restores exactly the
// previous pointer, deletes the run with its point generations, and fails
// when any owned row remains.
func ownObservedRun(t *testing.T, pool *pgxpool.Pool, modelRun time.Time) int64 {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	var previous int64
	err := pool.QueryRow(ctx, `SELECT current_run_id FROM forecast_observed_runs WHERE model = 'WRF' AND grid = '1km'`).Scan(&previous)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("read observed WRF run: %v", err)
	}
	hadPrevious := err == nil
	var runID int64
	t.Cleanup(func() { releaseOwnedRun(t, pool, runID, previous, hadPrevious) })
	if err := pool.QueryRow(ctx, `INSERT INTO forecast_runs (model, grid, model_run) VALUES ('WRF', '1km', $1) RETURNING id`,
		modelRun).Scan(&runID); err != nil {
		t.Fatalf("create owned run: %v", err)
	}
	install := `INSERT INTO forecast_observed_runs (model, grid, current_run_id) VALUES ('WRF', '1km', $1)`
	if hadPrevious {
		install = `UPDATE forecast_observed_runs SET current_run_id = $1 WHERE model = 'WRF' AND grid = '1km'`
	}
	if _, err := pool.Exec(ctx, install, runID); err != nil {
		t.Fatalf("observe owned run: %v", err)
	}
	return runID
}

func releaseOwnedRun(t *testing.T, pool *pgxpool.Pool, runID, previous int64, hadPrevious bool) {
	if runID == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	restore, args := `DELETE FROM forecast_observed_runs WHERE model = 'WRF' AND grid = '1km' AND current_run_id = $1`, []any{runID}
	if hadPrevious {
		restore = `UPDATE forecast_observed_runs SET current_run_id = $2 WHERE model = 'WRF' AND grid = '1km' AND current_run_id = $1`
		args = append(args, previous)
	}
	for _, statement := range []struct {
		sql  string
		args []any
	}{
		{restore, args},
		{`DELETE FROM forecast_archive_gaps WHERE previous_run_id = $1 OR next_run_id = $1`, []any{runID}},
		{`DELETE FROM forecast_runs WHERE id = $1`, []any{runID}},
	} {
		if _, err := pool.Exec(ctx, statement.sql, statement.args...); err != nil {
			t.Errorf("release owned run: %v", err)
		}
	}
	var remaining int
	if err := pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM forecast_runs WHERE id = $1) +
		(SELECT count(*) FROM forecast_point_generations WHERE run_id = $1) +
		(SELECT count(*) FROM forecast_observed_runs WHERE current_run_id = $1)`, runID).Scan(&remaining); err != nil || remaining != 0 {
		t.Errorf("owned run left %d rows (%v)", remaining, err)
	}
}

// post sends body to path with the visitor sentinels and returns the status
// and the bounded body. Every answer must forbid caching.
func (a *privacyAPI) post(t *testing.T, path, body string) (int, string) {
	t.Helper()
	request, err := http.NewRequest(http.MethodPost, a.baseURL+path, strings.NewReader(body))
	if err != nil {
		t.Fatalf("build request: %v", err)
	}
	request.Header.Set("Content-Type", "application/json")
	for name, value := range privacyVisitorHeaders {
		request.Header.Set(name, value)
	}
	response, err := a.client.Do(request)
	if err != nil {
		t.Fatalf("POST %s: %v", path, err)
	}
	defer response.Body.Close()
	served, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if err != nil || response.Header.Get("Cache-Control") != "no-store" {
		t.Fatalf("POST %s: Cache-Control %q, %v; want a no-store answer", path, response.Header.Get("Cache-Control"), err)
	}
	return response.StatusCode, string(served)
}

// privacyVisitorHeaders carry sentinels no source request or log may hold.
var privacyVisitorHeaders = map[string]string{
	"Referer":         "https://visitor.invalid/privacy-referer",
	"X-Forwarded-For": "203.0.113.91",
	"Cookie":          "visitor=privacy-cookie",
	"Authorization":   "Bearer privacy-visitor-token",
	"User-Agent":      "privacy-visitor-agent",
}

// storageSnapshot fingerprints every row, preserving duplicates. It detects
// updates and replacements as well as insertions/deletions without printing data.
type storageSnapshot map[string][]string

func takeSnapshot(t *testing.T, pool *pgxpool.Pool) storageSnapshot {
	t.Helper()
	tables := collect(t, pool, pgx.RowTo[string],
		`SELECT table_name FROM information_schema.tables WHERE table_schema = 'public' AND table_type = 'BASE TABLE'`)
	snapshot := storageSnapshot{}
	for _, table := range tables {
		snapshot[table] = snapshotRows(t, pool, table, "")
	}
	return snapshot
}

// snapshotRows uses MD5 only as a compact change detector, not a security hash.
func snapshotRows(t *testing.T, pool *pgxpool.Pool, table, filter string, args ...any) []string {
	t.Helper()
	return collect(t, pool, pgx.RowTo[string], "SELECT md5(row_to_json(snapshot_row)::text) FROM "+
		pgx.Identifier{"public", table}.Sanitize()+" AS snapshot_row "+filter+" ORDER BY 1", args...)
}

// snapshotChanges names tables whose contents differ from the original rows
// plus the exact permitted additions, or that appeared or disappeared.
func snapshotChanges(before, after, permitted storageSnapshot) []string {
	var changed []string
	for table, rows := range after {
		want := append(slices.Clone(before[table]), permitted[table]...)
		slices.Sort(want)
		if _, existed := before[table]; !existed || !slices.Equal(rows, want) {
			changed = append(changed, table)
		}
	}
	for table := range before {
		if _, exists := after[table]; !exists {
			changed = append(changed, table)
		}
	}
	return changed
}

// ownedCacheRows fingerprints the exact point-cache rows the owned run may add.
func (a *privacyAPI) ownedCacheRows(t *testing.T) storageSnapshot {
	t.Helper()
	owned := storageSnapshot{"forecast_point_generations": snapshotRows(t, a.pool,
		"forecast_point_generations", "WHERE run_id = $1", a.runID)}
	for _, table := range []string{"forecast_point_values", "forecast_point_value_absences", "forecast_point_solar_days",
		"forecast_point_solar_absences", "forecast_point_raw_responses"} {
		owned[table] = snapshotRows(t, a.pool, table,
			"WHERE generation_id IN (SELECT id FROM forecast_point_generations WHERE run_id = $1)", a.runID)
	}
	return owned
}

// ownedCacheText joins the owned run's decompressed raw responses and
// absence details: every free text a generation keeps.
func (a *privacyAPI) ownedCacheText(t *testing.T) (string, int) {
	t.Helper()
	const owned = `generation_id IN (SELECT id FROM forecast_point_generations WHERE run_id = $1)`
	payloads := collect(t, a.pool, pgx.RowTo[[]byte], `SELECT compressed_response FROM forecast_point_raw_responses WHERE `+owned, a.runID)
	var text strings.Builder
	for _, payload := range payloads {
		reader, err := gzip.NewReader(bytes.NewReader(payload))
		if err != nil {
			t.Fatalf("decompress raw response: %v", err)
		}
		if _, err := io.Copy(&text, reader); err != nil {
			t.Fatalf("decompress raw response: %v", err)
		}
	}
	details := collect(t, a.pool, pgx.RowTo[string], `SELECT detail FROM forecast_point_value_absences WHERE `+owned+
		` UNION ALL SELECT detail FROM forecast_point_solar_absences WHERE `+owned, a.runID)
	return text.String() + strings.Join(details, "\n"), len(payloads)
}

// ownedEffectivePoints lists the distinct effective points the owned run's
// generations store.
func (a *privacyAPI) ownedEffectivePoints(t *testing.T) []forecast.Point {
	t.Helper()
	return collect(t, a.pool, func(row pgx.CollectableRow) (forecast.Point, error) {
		var point forecast.Point
		return point, row.Scan(&point.Longitude, &point.Latitude)
	}, `SELECT DISTINCT effective_longitude, effective_latitude FROM forecast_point_values
		WHERE generation_id IN (SELECT id FROM forecast_point_generations WHERE run_id = $1)`, a.runID)
}

// ownedGenerationCells lists the cells of the owned run's generations.
func (a *privacyAPI) ownedGenerationCells(t *testing.T) [][2]int64 {
	t.Helper()
	return collect(t, a.pool, func(row pgx.CollectableRow) ([2]int64, error) {
		var cell [2]int64
		return cell, row.Scan(&cell[0], &cell[1])
	}, `SELECT easting_index, northing_index FROM forecast_point_generations WHERE run_id = $1`, a.runID)
}

func (a *privacyAPI) cell(t *testing.T, point forecast.Point) forecast.PointGridCell {
	t.Helper()
	cell, err := forecastpostgres.NewPointGridNormalizer(a.pool).Normalize(context.Background(), point)
	if err != nil {
		t.Fatalf("normalize: %v", err)
	}
	return cell
}

func collect[T any](t *testing.T, pool *pgxpool.Pool, scan pgx.RowToFunc[T], query string, args ...any) []T {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	rows, err := pool.Query(ctx, query, args...)
	if err != nil {
		t.Fatalf("query: %v", err)
	}
	values, err := pgx.CollectRows(rows, scan)
	if err != nil {
		t.Fatalf("collect: %v", err)
	}
	return values
}
