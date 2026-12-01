//go:build integration

package integration_test

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"reflect"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	history "github.com/DeJordev/saefora/internal/observationhistory"
	"github.com/DeJordev/saefora/internal/observationhistory/postgres"
	"github.com/DeJordev/saefora/internal/platform/app"
	"github.com/DeJordev/saefora/internal/platform/httpserver"
)

func TestObservationComparisonsUseOriginalDailyReadings(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	archive := postgres.New(pool)
	createObservationStation(t, ctx, archive, pool)
	saveComparisonFixture(t, ctx, archive)
	server, err := httpserver.New("", app.NewHandler(nil, nil, nil, app.WithObservationArchive(archive)), nil)
	if err != nil {
		t.Fatal(err)
	}

	leap := readComparisons(t, server.Handler, stationPath+"2024-02-29/comparisons")
	assertLeapComparisons(t, leap)
	crossYear := readComparisons(t, server.Handler, stationPath+"2024-01-01/comparisons")
	assertNewYearComparisons(t, crossYear)
	empty := readComparisons(t, server.Handler, stationPath+"2024-07-01/comparisons")
	if empty == nil || len(empty) != 0 {
		t.Fatalf("expected an empty series array, got %+v", empty)
	}
	assertArchivedYearsOnly(t, readComparisons(t, server.Handler, stationPath+"2024-03-01/comparisons"))
	assertHourlyResponse(t, server.Handler, stationPath+"2025-01-02/comparisons", http.StatusBadRequest)
	assertHourlyResponse(t, server.Handler, stationPath+"2023-02-29/comparisons", http.StatusBadRequest)
	assertHourlyResponse(t, server.Handler, "/api/v1/observation-stations/2147482999/days/2024-02-29/comparisons", http.StatusBadRequest)
}

func saveComparisonFixture(t *testing.T, ctx context.Context, archive postgres.Archive) {
	t.Helper()
	for _, day := range []struct {
		date    string
		quality int16
		value   float64
	}{
		{"2020-02-29", 1, 0},
		{"2020-03-15", 1, 4},    // Upper bound in a leap year.
		{"2020-03-16", 1, 1000}, // Just outside the window.
		{"2021-02-13", 1, 6},    // Lower bound in a non-leap year.
		{"2021-02-28", 1, 8},    // Seasonal center, never an exact match.
		{"2021-03-15", 1, 10},
		{"2022-02-28", 1, 20},
		{"2023-02-28", 5, 1000},
		{"2024-02-29", 1, 1000},
		{"2022-12-17", 1, 3},
		{"2022-12-16", 1, 1000},
		{"2023-01-01", 1, 5},
		{"2023-01-16", 1, 7},
		{"2023-01-17", 1, 1000},
		{"2024-01-01", 1, 1000},
		{"2024-12-31", 1, 1000},
		{"2025-01-01", 1, 9},
	} {
		date, err := time.Parse(time.DateOnly, day.date)
		if err != nil {
			t.Fatal(err)
		}
		saveObservation(t, ctx, archive, history.Measurement{
			StationID: testStationID, Day: date, Parameter: "PP_SUM_1.5m", Unit: "L/m2", Quality: day.quality, Value: &day.value,
		})
	}
	for _, day := range []history.Measurement{
		{Day: time.Date(2020, 2, 29, 0, 0, 0, 0, time.UTC), Quality: 1, Value: new(float64)},
		{Day: time.Date(2021, 2, 28, 0, 0, 0, 0, time.UTC), Quality: 1, Value: new(float64)},
		{Day: time.Date(2022, 2, 28, 0, 0, 0, 0, time.UTC), Quality: 5, Value: new(float64)},
		{Day: time.Date(2023, 2, 28, 0, 0, 0, 0, time.UTC), Quality: 9},
	} {
		day.StationID, day.Parameter, day.Unit = testStationID, "TA_MIN_1.5m", "ºC"
		saveObservation(t, ctx, archive, day)
	}
}

type comparisonYear struct {
	Year           int
	ExactDate      *string
	ExactValue     *float64
	ValidDays      int
	SeasonalMedian *float64
}

type comparisonSeries struct {
	Parameter         string
	ContributingYears int
	SeasonalMedian    *float64
	Years             []comparisonYear
}

func readComparisons(t *testing.T, handler http.Handler, path string) []comparisonSeries {
	t.Helper()
	body := assertHourlyResponse(t, handler, path, http.StatusOK)
	var result struct{ Series []comparisonSeries }
	if err := json.Unmarshal(body, &result); err != nil {
		t.Fatal(err)
	}
	return result.Series
}

func assertLeapComparisons(t *testing.T, series []comparisonSeries) {
	t.Helper()
	if len(series) != 2 || series[0].Parameter != "PP_SUM_1.5m" || series[1].Parameter != "TA_MIN_1.5m" {
		t.Fatalf("expected precipitation and temperature in stable order: %+v", series)
	}
	rain, temperature := series[0], series[1]
	if rain.ContributingYears != 3 || !equalFloat(rain.SeasonalMedian, new(8.0)) {
		t.Fatalf("expected a median of three annual medians: %+v", rain)
	}
	wantYears := []comparisonYear{
		{Year: 2020, ExactDate: new("2020-02-29"), ExactValue: new(0.0), ValidDays: 2, SeasonalMedian: new(2.0)},
		{Year: 2021, ValidDays: 3, SeasonalMedian: new(8.0)},
		{Year: 2022, ValidDays: 1, SeasonalMedian: new(20.0)},
		{Year: 2023},
	}
	if !reflect.DeepEqual(rain.Years, wantYears) {
		t.Errorf("unexpected exact dates, values or coverage: %+v", rain.Years)
	}
	if temperature.ContributingYears != 2 || temperature.SeasonalMedian != nil {
		t.Errorf("interpolated and missing temperatures must not contribute: %+v", temperature)
	}
}

func assertNewYearComparisons(t *testing.T, series []comparisonSeries) {
	t.Helper()
	if len(series) != 1 || series[0].ContributingYears != 2 || len(series[0].Years) != 5 {
		t.Fatalf("unexpected New Year series: %+v", series)
	}
	years := series[0].Years
	if got := years[3]; got.Year != 2023 || got.ValidDays != 3 || !equalFloat(got.SeasonalMedian, new(5.0)) {
		t.Errorf("2023 window must span December 17 to January 16: %+v", got)
	}
	if got := years[4]; got.Year != 2025 || got.ValidDays != 1 || !equalFloat(got.ExactValue, new(9.0)) {
		t.Errorf("2025 window must exclude the requested calendar year and retain the later exact date: %+v", got)
	}
}

// The archive ends on 2025-01-01, so 2025-03-01 is not yet a recorded date and
// must not be reported as a missing measurement.
func assertArchivedYearsOnly(t *testing.T, series []comparisonSeries) {
	t.Helper()
	if len(series) == 0 {
		t.Fatal("expected comparison series for 2024-03-01")
	}
	for _, item := range series {
		if last := item.Years[len(item.Years)-1]; last.Year != 2023 {
			t.Errorf("%s must end with the last year whose equivalent date is archived: %+v", item.Parameter, item.Years)
		}
	}
}

func equalFloat(a, b *float64) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}
