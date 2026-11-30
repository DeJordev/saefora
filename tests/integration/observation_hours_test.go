//go:build integration

package integration_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	api "github.com/DeJordev/saefora/internal/generated"
	history "github.com/DeJordev/saefora/internal/observationhistory"
	"github.com/DeJordev/saefora/internal/observationhistory/meteogalicia"
	"github.com/DeJordev/saefora/internal/observationhistory/postgres"
	"github.com/DeJordev/saefora/internal/observationhistory/readhourly"
	"github.com/DeJordev/saefora/internal/platform/app"
	"github.com/DeJordev/saefora/internal/platform/httpserver"
)

func TestObservationHoursRetriesAndReusesArchive(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	archive := postgres.New(pool)
	createObservationStation(t, ctx, archive, pool)
	day := time.Date(2024, 10, 27, 0, 0, 0, 0, time.UTC)
	saveObservation(t, ctx, archive, history.Measurement{
		StationID: testStationID, Day: day, Parameter: "PP_SUM_1.5m", Unit: "L/m2", Value: new(float64), Quality: 1,
	})
	source := &hourlySource{failure: true}
	handler := newHourlyTestHandler(t, archive, source)
	hours := stationPath + "2024-10-27/hours"
	assertHourlyResponse(t, handler, stationPath+"2024-10-28/hours", http.StatusBadRequest)
	assertHourlyResponse(t, handler, "/api/v1/observation-stations/2147482999/days/2024-10-27/hours", http.StatusBadRequest)
	assertHourlyResponse(t, handler, stationPath+"2024-10-25/hours", http.StatusBadRequest)
	if source.requests != 0 {
		t.Fatalf("invalid archive queries reached the source: %d", source.requests)
	}
	assertUnavailableCode(t, assertHourlyResponse(t, handler, hours, http.StatusServiceUnavailable), "source_unavailable")
	assertObservationDayValue(t, handler, stationPath+"2024-10-27")
	source.failure = false
	expected := assertHourlyResponse(t, handler, hours, http.StatusOK)
	assertHourlyMeasurements(t, expected)
	source.failure = true
	assertSameHourlyResponse(t, newHourlyTestHandler(t, postgres.New(pool), source), hours, expected)
	if source.requests != 4 {
		t.Fatalf("provider called %d times, want two blocks for each attempt", source.requests)
	}
	saveObservation(t, ctx, archive, history.Measurement{
		StationID: testStationID, Day: day.AddDate(0, 0, -1), Parameter: "PP_SUM_1.5m", Unit: "L/m2", Quality: 9,
	})
	assertEmptyHoursAreArchived(t, handler, source)
	assertDayWithoutRecordsIsNotStored(t, ctx, pool, day.AddDate(0, 0, -2))
}

func assertUnavailableCode(t *testing.T, body []byte, code string) {
	t.Helper()
	var result api.ObservationHoursApiError
	if err := json.Unmarshal(body, &result); err != nil || string(result.Code) != code {
		t.Fatalf("expected code %s, got %s", code, body)
	}
}

func assertDayWithoutRecordsIsNotStored(t *testing.T, ctx context.Context, pool *pgxpool.Pool, day time.Time) {
	t.Helper()
	var windows int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM observation_hourly_windows WHERE station_id = $1 AND day = $2",
		testStationID, day).Scan(&windows); err != nil || windows != 0 {
		t.Fatalf("day without daily records stored %d windows: %v", windows, err)
	}
}

func assertEmptyHoursAreArchived(t *testing.T, handler http.Handler, source *hourlySource) {
	t.Helper()
	source.failure = false
	emptyPath := stationPath + "2024-10-26/hours"
	empty := assertHourlyResponse(t, handler, emptyPath, http.StatusOK)
	var result api.ObservationHours
	if err := json.Unmarshal(empty, &result); err != nil || result.Measurements == nil || len(result.Measurements) != 0 {
		t.Fatalf("expected an empty array, got %s", empty)
	}
	source.failure = true
	assertSameHourlyResponse(t, handler, emptyPath, empty)
}

type hourlySource struct {
	failure  bool
	requests int
}

func (s *hourlySource) RoundTrip(request *http.Request) (*http.Response, error) {
	s.requests++
	start := request.URL.Query().Get("dataIni")
	status, body := http.StatusOK, `{"listHorarios":[]}`
	switch start {
	case "27/10/2024 01:00":
		body = `{"listHorarios":[{"idEstacion":2147483000,"listaInstantes":[{"instanteLecturaUTC":"2024-10-27T01:00:00","listaMedidas":[{"codigoParametro":"PP_SUM_1.5m","lnCodigoValidacion":1,"unidade":"L/m2","valor":0}]},{"instanteLecturaUTC":"2024-10-27T02:00:00","listaMedidas":[{"codigoParametro":"PP_SUM_1.5m","lnCodigoValidacion":3,"unidade":"L/m2","valor":0}]}]}]}`
	case "27/10/2024 13:00":
		if s.failure {
			status = http.StatusServiceUnavailable
		}
	}
	return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body))}, nil
}

func assertHourlyMeasurements(t *testing.T, body []byte) {
	t.Helper()
	var result api.ObservationHours
	if err := json.Unmarshal(body, &result); err != nil {
		t.Fatal(err)
	}
	if len(result.Measurements) != 2 || result.Measurements[0].Value == nil || *result.Measurements[0].Value != 0 ||
		result.Measurements[1].Quality != 3 || result.Measurements[1].Value != nil {
		t.Fatalf("unexpected hourly detail: %+v", result)
	}
}

func newHourlyTestHandler(t *testing.T, archive postgres.Archive, source *hourlySource) http.Handler {
	t.Helper()
	handler := app.NewHandler(nil, nil, nil, app.WithObservationArchive(archive),
		app.WithObservationHours(readhourly.New(archive, meteogalicia.New(&http.Client{Transport: source}))))
	server, err := httpserver.New("", handler, nil)
	if err != nil {
		t.Fatal(err)
	}
	return server.Handler
}

func assertObservationDayValue(t *testing.T, handler http.Handler, path string) {
	t.Helper()
	response := assertHourlyResponse(t, handler, path, http.StatusOK)
	var daily api.ObservationDay
	if err := json.Unmarshal(response, &daily); err != nil || len(daily.Measurements) != 1 || daily.Measurements[0].Quality != 1 {
		t.Fatalf("failed hours disturbed the daily summary: %s", response)
	}
}

func assertSameHourlyResponse(t *testing.T, handler http.Handler, path string, expected []byte) {
	t.Helper()
	if archived := assertHourlyResponse(t, handler, path, http.StatusOK); !bytes.Equal(archived, expected) {
		t.Fatalf("archived hours %s differ from %s", archived, expected)
	}
}

func assertHourlyResponse(t *testing.T, handler http.Handler, path string, status int) []byte {
	t.Helper()
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, path, nil))
	if response.Code != status {
		t.Fatalf("%s: got %d, want %d: %s", path, response.Code, status, response.Body)
	}
	if status == http.StatusServiceUnavailable && response.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("temporary failure must not be cached")
	}
	return response.Body.Bytes()
}
