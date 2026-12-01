//go:build integration

package integration_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	api "github.com/DeJordev/saefora/internal/generated"
	history "github.com/DeJordev/saefora/internal/observationhistory"
	"github.com/DeJordev/saefora/internal/observationhistory/postgres"
	"github.com/DeJordev/saefora/internal/platform/app"
	"github.com/DeJordev/saefora/internal/platform/httpserver"
)

const testStationID int32 = 2147483000
const stationPath = "/api/v1/observation-stations/2147483000/days/"

func TestObservationArchiveRevisesMeasuresAndServesStationDays(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	archive := postgres.New(pool)
	createObservationStation(t, ctx, archive, pool)
	day := time.Date(2024, 2, 29, 0, 0, 0, 0, time.UTC)
	row := history.Measurement{
		StationID: testStationID, Day: day, Parameter: "PP_SUM_1.5m", Unit: "L/m2", Value: new(float64), Quality: 1,
	}
	saveObservation(t, ctx, archive, row)
	saveObservation(t, ctx, archive, row)

	server, err := httpserver.New("", app.NewHandler(nil, nil, nil, app.WithObservationArchive(archive)), nil)
	if err != nil {
		t.Fatal(err)
	}
	assertObservationInventoryPosition(t, server.Handler)
	assertObservationDay(t, server.Handler, stationPath+"2024-02-29", 1, 0)
	row.Quality = 5
	*row.Value = 3
	saveObservation(t, ctx, archive, row)
	assertObservationDay(t, server.Handler, stationPath+"2024-02-29", 5, 3)
	assertObservationStatuses(t, server.Handler)
	assertObservationProgress(t, ctx, archive, day)
}

func assertObservationInventoryPosition(t *testing.T, handler http.Handler) {
	t.Helper()
	res := httptest.NewRecorder()
	handler.ServeHTTP(res, httptest.NewRequest(http.MethodGet, "/api/v1/observation-stations", nil))
	var inventory []api.ObservationStationInventoryItem
	if err := json.Unmarshal(res.Body.Bytes(), &inventory); res.Code != http.StatusOK || err != nil {
		t.Fatalf("got HTTP %d: %s (%v)", res.Code, res.Body, err)
	}
	for _, station := range inventory {
		if station.Id == testStationID {
			if station.Name != "Example station" || station.Latitude != 42.88 || station.Longitude != -8.55 || station.AltitudeMeters != nil {
				t.Fatalf("incorrect station metadata: %+v", station)
			}
			return
		}
	}
	t.Fatal("station missing from the public inventory")
}

func createObservationStation(t *testing.T, ctx context.Context, archive postgres.Archive, pool *pgxpool.Pool) {
	t.Helper()
	lat, lon := 42.88, -8.55
	station := history.Station{ID: testStationID, Name: "Example station", Latitude: &lat, Longitude: &lon}
	if err := archive.SaveStations(ctx, []history.Station{station}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		for _, query := range []string{"DELETE FROM observation_daily WHERE station_id = $1", "DELETE FROM observation_stations WHERE id = $1"} {
			if _, err := pool.Exec(ctx, query, testStationID); err != nil {
				t.Error(err)
			}
		}
	})
}

func saveObservation(t *testing.T, ctx context.Context, archive postgres.Archive, row history.Measurement) {
	t.Helper()
	if err := archive.SaveDaily(ctx, []int32{row.StationID}, row.Day, []history.Measurement{row}); err != nil {
		t.Fatal(err)
	}
}

func assertObservationDay(t *testing.T, handler http.Handler, path string, quality int, value float64) {
	t.Helper()
	res := httptest.NewRecorder()
	handler.ServeHTTP(res, httptest.NewRequest(http.MethodGet, path, nil))
	var day api.ObservationDay
	if err := json.Unmarshal(res.Body.Bytes(), &day); res.Code != 200 || err != nil {
		t.Fatalf("got HTTP %d: %s", res.Code, res.Body)
	}
	if len(day.Measurements) != 1 {
		t.Fatalf("expected exactly one measurement, got %+v", day.Measurements)
	}
	if len(day.Coverage) != 1 || day.Coverage[0].Days != 1 || day.Coverage[0].FirstDate.Time.Format(time.DateOnly) != "2024-02-29" {
		t.Fatalf("coverage lost or duplicated the observation: %+v", day.Coverage)
	}
	item := day.Measurements[0]
	if item.Value == nil || *item.Value != value || item.Quality != quality {
		t.Fatalf("got %+v, want %g with quality %d", item, value, quality)
	}
}

func assertObservationStatuses(t *testing.T, handler http.Handler) {
	t.Helper()
	for _, row := range []struct {
		path   string
		status int
	}{
		{stationPath + "2024-02-28", 200},
		{stationPath + "2024-03-01", 400},
		{stationPath + "2023-02-29", 400},
		{"/api/v1/observation-stations/2147482999/days/2024-02-29", 400},
	} {
		res := httptest.NewRecorder()
		handler.ServeHTTP(res, httptest.NewRequest(http.MethodGet, row.path, nil))
		if res.Code != row.status {
			t.Errorf("%s => %d, want %d: %s", row.path, res.Code, row.status, res.Body)
		}
	}
}

func assertObservationProgress(t *testing.T, ctx context.Context, archive postgres.Archive, day time.Time) {
	t.Helper()
	through := day.AddDate(0, 0, 1)
	if err := archive.SaveDaily(ctx, []int32{testStationID}, through, nil); err != nil {
		t.Fatal(err)
	}
	progress, err := archive.Progress(ctx, []int32{testStationID})
	if err != nil {
		t.Fatal(err)
	}
	if !progress[testStationID].Equal(through) {
		t.Fatalf("an empty interval lost sync progress: %+v", progress)
	}
}
