//go:build integration

package integration_test

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DeJordev/saefora/internal/forecast"
	"github.com/DeJordev/saefora/internal/forecast/adminapp"
	forecastpostgres "github.com/DeJordev/saefora/internal/forecast/postgres"
)

func TestForecastPointAdminProcessMissThenHit(t *testing.T) {
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatalf("configure database pool: %v", err)
	}
	t.Cleanup(pool.Close)
	testRunID, modelRun := observedWRFRun(ctx, t, pool)

	var numericCalls, solarCalls atomic.Int32
	server := pointAdminFixtureServer(t, modelRun, &numericCalls, &solarCalls)
	defer server.Close()

	point := forecast.Point{
		Latitude:  41.123456 + float64(time.Now().UnixNano()%10000)/1e7,
		Longitude: -8.123456 - float64(time.Now().UnixNano()%10000)/1e7,
	}
	cell, err := forecastpostgres.NewPointGridNormalizer(pool).Normalize(ctx, point)
	if err != nil {
		t.Fatalf("normalize unique test point: %v", err)
	}
	defer func() {
		if _, err := pool.Exec(context.Background(), `DELETE FROM forecast_point_generations WHERE run_id = $1 AND easting_index = $2 AND northing_index = $3`, testRunID, cell.EastingIndex, cell.NorthingIndex); err != nil {
			t.Errorf("remove test point cache: %v", err)
		}
	}()

	t.Setenv("DATABASE_URL", os.Getenv("DATABASE_URL"))
	t.Setenv("METEOSIX_API_KEY", "fc29-test-key")
	var outcomes []string
	for invocation := 1; invocation <= 2; invocation++ {
		outcomes = append(outcomes, runPointAdminInvocation(ctx, t, server, point, invocation))
	}
	if numericCalls.Load() != 1 || solarCalls.Load() != 1 {
		t.Fatalf("expected one numeric and one solar call across miss/hit, got %d/%d; outputs=%q", numericCalls.Load(), solarCalls.Load(), outcomes)
	}
}

// observedWRFRun returns the currently observed WRF 1 km run, or installs an
// isolated one far in the future, removed when the test ends, when none is
// observed yet.
func observedWRFRun(ctx context.Context, t *testing.T, pool *pgxpool.Pool) (int64, time.Time) {
	t.Helper()
	var modelRun time.Time
	var runID int64
	err := pool.QueryRow(ctx, `SELECT r.id, r.model_run FROM forecast_observed_runs o JOIN forecast_runs r ON r.id = o.current_run_id WHERE o.model = 'WRF' AND o.grid = '1km'`).Scan(&runID, &modelRun)
	if err == nil {
		return runID, modelRun
	}
	modelRun = time.Date(2098, 1, 1, 0, 0, 0, time.Now().Nanosecond(), time.UTC)
	if err := pool.QueryRow(ctx, `INSERT INTO forecast_runs (model, grid, model_run) VALUES ('WRF', '1km', $1) RETURNING id`, modelRun).Scan(&runID); err != nil {
		t.Fatalf("create isolated observed run fixture: %v", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO forecast_observed_runs (model, grid, current_run_id) VALUES ('WRF', '1km', $1)`, runID); err != nil {
		_, _ = pool.Exec(ctx, `DELETE FROM forecast_runs WHERE id = $1`, runID)
		t.Fatalf("install isolated observed run fixture: %v", err)
	}
	t.Cleanup(func() {
		if _, err := pool.Exec(context.Background(), `DELETE FROM forecast_observed_runs WHERE model = 'WRF' AND grid = '1km' AND current_run_id = $1`, runID); err != nil {
			t.Errorf("remove isolated observed-run fixture pointer: %v", err)
		}
		if _, err := pool.Exec(context.Background(), `DELETE FROM forecast_runs WHERE id = $1`, runID); err != nil {
			t.Errorf("remove isolated observed-run fixture: %v", err)
		}
	})
	return runID, modelRun
}

// pointAdminFixtureServer serves the valid numeric and solar fixtures,
// re-dated to modelRun, and counts each kind of call.
func pointAdminFixtureServer(t *testing.T, modelRun time.Time, numericCalls, solarCalls *atomic.Int32) *httptest.Server {
	t.Helper()
	numericFixture, err := os.ReadFile("../../internal/forecast/meteosix/testdata/numeric-valid.json")
	if err != nil {
		t.Fatalf("read numeric fixture: %v", err)
	}
	numericBody := strings.ReplaceAll(string(numericFixture), "2026-09-20", modelRun.UTC().Format("2006-01-02"))
	numericBody = strings.ReplaceAll(numericBody, "2026-09-21", modelRun.UTC().AddDate(0, 0, 1).Format("2006-01-02"))
	numericBody = strings.ReplaceAll(numericBody, modelRun.UTC().Format("2006-01-02T00:00:00+00:00"), modelRun.UTC().Format(time.RFC3339Nano))
	solarFixture, err := os.ReadFile("../../internal/forecast/meteosix/testdata/solar.json")
	if err != nil {
		t.Fatalf("read solar fixture: %v", err)
	}
	solarFixture = []byte(strings.ReplaceAll(string(solarFixture), "2026-03-07", modelRun.UTC().Format("2006-01-02")))
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.Contains(r.URL.Path, "getSolarInfo") {
			solarCalls.Add(1)
			_, _ = w.Write(solarFixture)
			return
		}
		numericCalls.Add(1)
		_, _ = w.Write([]byte(numericBody))
	}))
}

// runPointAdminInvocation runs `admin forecast point` for point against
// server, requires success with forecast output and no point or key on
// stderr, and returns its stdout.
func runPointAdminInvocation(ctx context.Context, t *testing.T, server *httptest.Server, point forecast.Point, invocation int) string {
	t.Helper()
	latitude, longitude := fmt.Sprintf("%.9f", point.Latitude), fmt.Sprintf("%.9f", point.Longitude)
	args := []string{"point", "--latitude", latitude, "--longitude", longitude}
	var stdout, stderr bytes.Buffer
	status := adminapp.RunWithProvider(ctx, args, &stdout, &stderr, server.URL+"/apiv5/getNumericForecastInfo", server.URL+"/apiv5/getSolarInfo", &http.Client{Timeout: time.Second})
	if status != 0 {
		t.Fatalf("invocation %d status=%d stdout=%q stderr=%q", invocation, status, stdout.String(), stderr.String())
	}
	if !strings.Contains(stdout.String(), "cell_center:") || !strings.Contains(stdout.String(), "air_temperature") {
		t.Fatalf("invocation %d omitted forecast output: %q", invocation, stdout.String())
	}
	if strings.Contains(stderr.String(), latitude) || strings.Contains(stderr.String(), longitude) || strings.Contains(stderr.String(), "fc29-test-key") {
		t.Fatal("point input appeared on stderr")
	}
	return stdout.String()
}
