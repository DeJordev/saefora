//go:build integration

package integration_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DeJordev/saefora/internal/forecast"
)

// locationFixtureHours is how many hourly instants, from the model run on,
// every served numeric variable covers: enough for a six-hour window
// starting up to two hours after the run.
const locationFixtureHours = 12

// Offsets from the cell centre at which the fixture declares each variable's
// effective point, so provenance proves per-variable coordinates.
var (
	temperatureOffset = forecast.Point{Longitude: 0.001, Latitude: 0.0005}
	windOffset        = forecast.Point{Longitude: -0.002, Latitude: 0.001}
	snowLevelOffset   = forecast.Point{Longitude: 0.003, Latitude: -0.0015}
)

// numericMode selects how the fixture answers numeric requests.
type numericMode int

const (
	numericReady    numericMode = iota // hourly values for every variable
	numericNoRun                       // every variable absent, so no run is confirmed
	numericFailing                     // non-retryable HTTP 400
	numericBlocking                    // held until released or the request ends
)

// solarMode selects how the fixture answers solar requests.
type solarMode int

const (
	solarReady   solarMode = iota // one day per date around the run
	solarFailing                  // non-retryable HTTP 400
)

// meteoSIXFixture is a loopback MeteoSIX double. It requires the configured
// key, serves values re-dated to modelRun for the requested cell centre and
// records each request's headers. Blocking requests report their arrival on
// arrived and, when their request ends first, their coordinates on ended.
type meteoSIXFixture struct {
	server       *httptest.Server
	key          string
	modelRun     time.Time
	numericCalls atomic.Int32
	solarCalls   atomic.Int32
	arrived      chan string
	ended        chan string
	release      chan struct{}

	mu      sync.Mutex
	mode    numericMode
	solar   solarMode
	headers []http.Header
}

func newMeteoSIXFixture(t *testing.T, key string, modelRun time.Time) *meteoSIXFixture {
	t.Helper()
	fixture := &meteoSIXFixture{key: key, modelRun: modelRun, arrived: make(chan string, 16),
		ended: make(chan string, 16), release: make(chan struct{})}
	fixture.server = httptest.NewServer(fixture)
	t.Cleanup(fixture.server.Close)
	t.Cleanup(fixture.releaseBlocked)
	return fixture
}

func (f *meteoSIXFixture) numericURL() string { return f.server.URL + "/apiv5/getNumericForecastInfo" }
func (f *meteoSIXFixture) solarURL() string   { return f.server.URL + "/apiv5/getSolarInfo" }

func (f *meteoSIXFixture) answer(numeric numericMode, solar solarMode) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.mode, f.solar = numeric, solar
}

// releaseBlocked lets every held numeric request answer; it is idempotent.
func (f *meteoSIXFixture) releaseBlocked() {
	f.mu.Lock()
	defer f.mu.Unlock()
	select {
	case <-f.release:
	default:
		close(f.release)
	}
}

func (f *meteoSIXFixture) recordedHeaders() []http.Header {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]http.Header(nil), f.headers...)
}

func (f *meteoSIXFixture) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	f.headers = append(f.headers, r.Header.Clone())
	mode, solar := f.mode, f.solar
	f.mu.Unlock()
	if r.URL.Query().Get("API_KEY") != f.key {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	center, ok := requestedCenter(r.URL.Query().Get("coords"))
	if !ok {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	if strings.HasSuffix(r.URL.Path, "getSolarInfo") {
		f.solarCalls.Add(1)
		f.writeSolar(w, center, solar)
		return
	}
	f.numericCalls.Add(1)
	f.writeNumeric(w, r, center, mode)
}

func (f *meteoSIXFixture) writeNumeric(w http.ResponseWriter, r *http.Request, center forecast.Point, mode numericMode) {
	switch mode {
	case numericFailing:
		w.WriteHeader(http.StatusBadRequest)
		return
	case numericBlocking:
		coords := r.URL.Query().Get("coords")
		f.arrived <- coords
		select {
		case <-f.release:
		case <-r.Context().Done():
			f.ended <- coords
			return
		}
	}
	writeFixtureJSON(w, featureCollection(center, f.numericDay(center, mode)))
}

func (f *meteoSIXFixture) writeSolar(w http.ResponseWriter, center forecast.Point, mode solarMode) {
	if mode == solarFailing {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	var days []map[string]any
	for offset := range 3 {
		day := f.modelRun.UTC().Truncate(24*time.Hour).AddDate(0, 0, offset)
		days = append(days, map[string]any{
			"timePeriod": map[string]any{"begin": instant(day), "end": instant(day.Add(24*time.Hour - time.Second))},
			"variables": []map[string]any{{"name": "solar",
				"sunrise": fixtureTime(day.Add(7 * time.Hour)), "midday": fixtureTime(day.Add(13*time.Hour + 30*time.Minute)),
				"sunset": fixtureTime(day.Add(20 * time.Hour)), "duration": "13h 0m"}},
		})
	}
	writeFixtureJSON(w, featureCollection(center, days...))
}

// numericDay serves the point-query variables, each at its own effective
// point, with mild values; numericNoRun serves none, so no run is confirmed.
func (f *meteoSIXFixture) numericDay(center forecast.Point, mode numericMode) map[string]any {
	hours := locationFixtureHours
	if mode == numericNoRun {
		hours = 0
	}
	variables := []map[string]any{
		f.numericVariable("temperature", map[string]any{"units": "degc"}, offset(center, temperatureOffset), hours, scalar(14)),
		f.numericVariable("precipitation_amount", map[string]any{"units": "lm2"}, center, hours, scalar(0)),
		f.numericVariable("wind", map[string]any{"moduleUnits": "kmh", "directionUnits": "deg"}, offset(center, windOffset), hours,
			func(v map[string]any) { v["moduleValue"], v["directionValue"] = 5, 200 }),
		f.numericVariable("snow_level", map[string]any{"units": "m"}, offset(center, snowLevelOffset), hours, scalar(2500)),
	}
	start := f.modelRun.UTC().Truncate(time.Hour)
	return map[string]any{
		"timePeriod": map[string]any{"begin": instant(start), "end": instant(start.Add(locationFixtureHours * time.Hour))},
		"variables":  variables,
	}
}

// numericVariable serves hours hourly values from the run's hour; with none
// the variable is absent, with neither geometry nor values.
func (f *meteoSIXFixture) numericVariable(name string, units map[string]any, effective forecast.Point, hours int, set func(map[string]any)) map[string]any {
	variable := map[string]any{"name": name, "model": "WRF", "grid": "1km", "geometry": nil, "values": []any{}}
	for key, value := range units {
		variable[key] = value
	}
	if hours == 0 {
		return variable
	}
	variable["geometry"] = map[string]any{"type": "Point", "coordinates": []float64{effective.Longitude, effective.Latitude}}
	var values []any
	first := f.modelRun.UTC().Truncate(time.Hour)
	for hour := range hours {
		value := map[string]any{"timeInstant": fixtureTime(first.Add(time.Duration(hour) * time.Hour)), "modelRun": fixtureTime(f.modelRun)}
		set(value)
		values = append(values, value)
	}
	variable["values"] = values
	return variable
}

func scalar(value float64) func(map[string]any) {
	return func(v map[string]any) { v["value"] = value }
}

func featureCollection(center forecast.Point, days ...map[string]any) map[string]any {
	return map[string]any{"type": "FeatureCollection", "features": []any{map[string]any{
		"type": "Feature", "geometry": map[string]any{"type": "Point", "coordinates": []float64{center.Longitude, center.Latitude}},
		"properties": map[string]any{"days": days},
	}}}
}

func writeFixtureJSON(w http.ResponseWriter, body any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(body)
}

func instant(at time.Time) map[string]any { return map[string]any{"timeInstant": fixtureTime(at)} }
func fixtureTime(at time.Time) string     { return at.UTC().Format(time.RFC3339Nano) }

func offset(center, by forecast.Point) forecast.Point {
	return forecast.Point{Longitude: center.Longitude + by.Longitude, Latitude: center.Latitude + by.Latitude}
}

// requestedCenter parses the one "longitude,latitude" pair a point query
// requests.
func requestedCenter(coords string) (forecast.Point, bool) {
	longitude, latitude, found := strings.Cut(coords, ",")
	lon, lonErr := strconv.ParseFloat(longitude, 64)
	lat, latErr := strconv.ParseFloat(latitude, 64)
	return forecast.Point{Longitude: lon, Latitude: lat}, found && lonErr == nil && latErr == nil
}

// ownObservedLocationRun installs a fresh WRF 1 km run at modelRun as the
// observed run, so the fixture's responses never advance the observed
// pointer. Cleanup restores exactly the previous pointer, or removes the
// one it created, then deletes the run and its point generations.
func ownObservedLocationRun(t *testing.T, pool *pgxpool.Pool, modelRun time.Time) int64 {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	var previous int64
	err := pool.QueryRow(ctx, `SELECT current_run_id FROM forecast_observed_runs WHERE model = 'WRF' AND grid = '1km'`).Scan(&previous)
	hadPrevious := err == nil
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("read observed WRF run: %v", err)
	}
	var runID int64
	if err := pool.QueryRow(ctx, `INSERT INTO forecast_runs (model, grid, model_run) VALUES ('WRF', '1km', $1) RETURNING id`, modelRun).Scan(&runID); err != nil {
		t.Fatalf("create owned location run: %v", err)
	}
	restore, args := `DELETE FROM forecast_observed_runs WHERE model = 'WRF' AND grid = '1km' AND current_run_id = $1`, []any{runID}
	install := `INSERT INTO forecast_observed_runs (model, grid, current_run_id) VALUES ('WRF', '1km', $1)`
	if hadPrevious {
		restore, args = `UPDATE forecast_observed_runs SET current_run_id = $2 WHERE model = 'WRF' AND grid = '1km' AND current_run_id = $1`, []any{runID, previous}
		install = `UPDATE forecast_observed_runs SET current_run_id = $1 WHERE model = 'WRF' AND grid = '1km'`
	}
	t.Cleanup(func() { releaseOwnedLocationRun(t, pool, runID, restore, args) })
	if _, err := pool.Exec(ctx, install, runID); err != nil {
		t.Fatalf("observe owned location run: %v", err)
	}
	return runID
}

func releaseOwnedLocationRun(t *testing.T, pool *pgxpool.Pool, runID int64, restore string, args []any) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	for _, statement := range []struct {
		sql  string
		args []any
	}{
		{restore, args},
		{`DELETE FROM forecast_archive_gaps WHERE previous_run_id = $1 OR next_run_id = $1`, []any{runID}},
		{`DELETE FROM forecast_runs WHERE id = $1`, []any{runID}},
	} {
		if _, err := pool.Exec(ctx, statement.sql, statement.args...); err != nil {
			t.Errorf("release owned location run: %v", err)
		}
	}
}
