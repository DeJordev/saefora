//go:build integration

package integration_test

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DeJordev/saefora/internal/forecast"
	forecastpostgres "github.com/DeJordev/saefora/internal/forecast/postgres"
	hikingadmin "github.com/DeJordev/saefora/internal/hiking/adminapp"
)

type hikingPointFixture struct {
	modelRun     time.Time
	point        forecast.Point
	center       forecast.Point
	server       *httptest.Server
	numericCalls atomic.Int32
	solarCalls   atomic.Int32
}

func setupHikingPointFixture(t *testing.T, ctx context.Context) *hikingPointFixture {
	t.Helper()
	pool, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatalf("configure database pool: %v", err)
	}
	t.Cleanup(pool.Close)
	runID, modelRun := observedWRFRun(ctx, t, pool)
	fixture := &hikingPointFixture{modelRun: modelRun}
	fixture.server = pointAdminFixtureServer(t, modelRun, &fixture.numericCalls, &fixture.solarCalls)
	t.Cleanup(fixture.server.Close)
	point := forecast.Point{Latitude: 41.234567, Longitude: -8.234567}
	fixture.point = point
	cell, err := forecastpostgres.NewPointGridNormalizer(pool).Normalize(ctx, point)
	if err != nil {
		t.Fatalf("normalize fixture point: %v", err)
	}
	fixture.center = cell.Center
	if fixture.center == point {
		t.Fatal("fixture input must differ from its cell centre")
	}
	var existing int
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM forecast_point_generations WHERE run_id=$1 AND easting_index=$2 AND northing_index=$3`, runID, cell.EastingIndex, cell.NorthingIndex).Scan(&existing); err != nil || existing != 0 {
		t.Fatalf("fixture cell is already owned: count=%d error=%v", existing, err)
	}
	t.Cleanup(func() {
		if _, err := pool.Exec(context.Background(), `DELETE FROM forecast_point_generations WHERE run_id=$1 AND easting_index=$2 AND northing_index=$3`, runID, cell.EastingIndex, cell.NorthingIndex); err != nil {
			t.Errorf("remove fixture generation: %v", err)
		}
	})
	return fixture
}

func TestHikingCoordinateCommandEvaluatesCellAgainstPointFixture(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	fixture := setupHikingPointFixture(t, ctx)
	t.Setenv("METEOSIX_API_KEY", "he09-test-key")
	latitude, longitude := fmt.Sprintf("%.9f", fixture.point.Latitude), fmt.Sprintf("%.9f", fixture.point.Longitude)
	args := []string{"evaluate", "--duration", "1", "--latitude", latitude, "--longitude", longitude}
	var stdout, stderr bytes.Buffer
	status := hikingadmin.RunWithProvider(ctx, args, &stdout, &stderr,
		fixture.server.URL+"/apiv5/getNumericForecastInfo", fixture.server.URL+"/apiv5/getSolarInfo",
		&http.Client{Timeout: time.Second}, func() time.Time { return fixture.modelRun })
	if status != 0 || fixture.numericCalls.Load() != 1 || fixture.solarCalls.Load() != 1 {
		t.Fatalf("status=%d numeric=%d solar=%d stdout=%q stderr=%q", status, fixture.numericCalls.Load(), fixture.solarCalls.Load(), stdout.String(), stderr.String())
	}
	wantCenter := fmt.Sprintf("cell_center=%g,%g", fixture.center.Latitude, fixture.center.Longitude)
	if !strings.Contains(stdout.String(), wantCenter) || !strings.Contains(stdout.String(), "policy=hiking-v1") || !strings.Contains(stdout.String(), "window: start=") {
		t.Fatalf("missing evaluated centre or window: %q", stdout.String())
	}
	assertHikingCoordinateOutputPrivate(t, stdout.String()+stderr.String(), fixture.point, fixture.server.URL, latitude, longitude)
}

// assertHikingCoordinateOutputPrivate rejects each input component both as
// typed and in the shortest spelling the result writer would print.
func assertHikingCoordinateOutputPrivate(t *testing.T, combined string, input forecast.Point, providerURL string, typed ...string) {
	t.Helper()
	forbidden := append(typed, strconv.FormatFloat(input.Latitude, 'g', -1, 64), strconv.FormatFloat(input.Longitude, 'g', -1, 64),
		"he09-test-key", os.Getenv("DATABASE_URL"), providerURL, "requested=")
	for _, value := range forbidden {
		if strings.Contains(combined, value) {
			t.Fatal("command output disclosed an input or secret")
		}
	}
}
