//go:build integration

package integration_test

import (
	"context"
	"fmt"
	"math"
	"net/http"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/DeJordev/saefora/internal/forecast"
)

const (
	locationEvaluationsPath = "/api/v1/location-evaluations"
	locationForecastKey     = "synthetic-location-http-key"
	locationTemporaryLog    = "location forecast evaluation temporarily failed"
)

// visitorHeaders carry sentinels that must never reach MeteoSIX or the logs.
var visitorHeaders = map[string]string{
	"Referer":         "https://visitor.invalid/sentinel-referer",
	"X-Forwarded-For": "203.0.113.77",
	"Cookie":          "visitor=sentinel-cookie",
	"Authorization":   "Bearer sentinel-visitor-token",
	"User-Agent":      "sentinel-visitor-agent",
}

var (
	santiago   = lonLat{-8.5449, 42.8806}
	ponferrada = lonLat{-6.5980, 42.5466}
	lugo       = lonLat{-7.5560, 43.0120}
	ourense    = lonLat{-7.8639, 42.3358}
	coruna     = lonLat{-8.4115, 43.3623}
)

// TestLocationExperienceHTTPConsultsThroughTheComposedAPI drives the real API
// lifecycle: cache miss and hits across durations, the boundary, an exterior
// refusal and the uncached outcomes, without archive enrollment, visitor
// header forwarding or private log content.
func TestLocationExperienceHTTPConsultsThroughTheComposedAPI(t *testing.T) {
	api := startLocationAPI(t)
	before := readArchiveFootprint(t, api)
	vertex, _ := firstBoundaryEdge(t, api.pool)

	api.assertHealthAndRoutes(t)
	api.assertCachedConsultation(t, santiago, vertex)
	api.assertRefusedOutside(t)
	api.assertUncachedOutcomes(t)

	after := readArchiveFootprint(t, api)
	if after != before.withOwnedRun() {
		t.Fatalf("archive footprint changed: before=%+v after=%+v", before, after)
	}
	api.assertProviderRequestHeaders(t)
	api.assertLogsPrivate(t, santiago, vertex, ponferrada, lugo, ourense, coruna)
}

// assertCachedConsultation fills the cache for inside on a two-hour miss,
// serves four and six hours from it, then fills the boundary vertex.
func (a *locationAPI) assertCachedConsultation(t *testing.T, inside, border lonLat) {
	t.Helper()
	for i, hours := range []int{2, 4, 6} {
		a.assertReady(t, a.mustConsult(t, inside, hours), inside, hours)
		if numeric, solar := a.fixture.numericCalls.Load(), a.fixture.solarCalls.Load(); numeric != 1 || solar != 1 {
			t.Fatalf("after consultation %d: numeric=%d solar=%d, want one miss then hits", i+1, numeric, solar)
		}
	}
	if got := a.generations(t, inside); got != 1 {
		t.Fatalf("inside cell generations = %d, want 1", got)
	}
	a.assertReady(t, a.mustConsult(t, border, 2), border, 2)
	if got := a.generations(t, border); got != 1 || a.fixture.numericCalls.Load() != 2 {
		t.Fatalf("border cell generations = %d numeric=%d, want one fill", got, a.fixture.numericCalls.Load())
	}
}

func (a *locationAPI) assertRefusedOutside(t *testing.T) {
	t.Helper()
	calls := a.fixture.numericCalls.Load() + a.fixture.solarCalls.Load()
	response := a.mustConsult(t, ponferrada, 2)
	if response.status != http.StatusUnprocessableEntity || locationCode(t, response) != "outside_galicia" {
		t.Fatalf("outside = %d %s, want 422 outside_galicia", response.status, response.body)
	}
	if a.fixture.numericCalls.Load()+a.fixture.solarCalls.Load() != calls {
		t.Fatal("an exterior point reached the forecast provider")
	}
}

// assertUncachedOutcomes proves that an absent run, a numeric failure and a
// solar failure answer 200 without leaving a cache generation.
func (a *locationAPI) assertUncachedOutcomes(t *testing.T) {
	t.Helper()
	a.fixture.answer(numericNoRun, solarReady)
	if got := decode(t, a.mustConsult(t, lugo, 2)).Evaluation; got.Status != "no_forecast" || got.Reason != "no_usable_run" || got.Forecast != nil {
		t.Fatalf("absent forecast = %+v, want no_forecast/no_usable_run without run", got)
	}
	a.fixture.answer(numericFailing, solarReady)
	if got := decode(t, a.mustConsult(t, ourense, 4)).Evaluation; got.Status != "temporary_failure" || got.Forecast != nil {
		t.Fatalf("upstream failure = %+v, want temporary_failure", got)
	}
	a.fixture.answer(numericReady, solarFailing)
	solarBefore := a.fixture.solarCalls.Load()
	response := a.mustConsult(t, coruna, 6)
	a.assertReady(t, response, coruna, 6)
	if a.fixture.solarCalls.Load() != solarBefore+1 {
		t.Fatal("the solar port was not consulted after numeric admission")
	}
	a.fixture.answer(numericReady, solarReady)
	for _, point := range []lonLat{lugo, ourense, coruna} {
		if got := a.generations(t, point); got != 0 {
			t.Fatalf("uncached outcome left %d generations", got)
		}
	}
}

func (a *locationAPI) assertHealthAndRoutes(t *testing.T) {
	t.Helper()
	for _, path := range []string{livePath, readyPath, "/api/v1/routes"} {
		response, err := a.client.Get(a.baseURL + path)
		if err != nil {
			t.Fatalf("GET %s: %v", path, err)
		}
		_ = response.Body.Close()
		if response.StatusCode != http.StatusOK {
			t.Fatalf("GET %s = %d, want 200", path, response.StatusCode)
		}
	}
}

// assertProviderRequestHeaders requires every provider request to identify
// itself as saefora and to carry none of the visitor's headers.
func (a *locationAPI) assertProviderRequestHeaders(t *testing.T) {
	t.Helper()
	recorded := a.fixture.recordedHeaders()
	if len(recorded) == 0 {
		t.Fatal("the provider recorded no request")
	}
	for _, header := range recorded {
		if got := header.Get("User-Agent"); got != "saefora" {
			t.Fatalf("provider request User-Agent = %q, want saefora", got)
		}
		for name, value := range visitorHeaders {
			if name != "User-Agent" && header.Get(name) != "" {
				t.Fatalf("provider request carried %s", name)
			}
			for _, values := range header {
				if strings.Contains(strings.Join(values, ","), value) {
					t.Fatalf("provider request carried the visitor's %s", name)
				}
			}
		}
	}
}

// assertLogsPrivate requires the captured logs to hold the fixed failure
// message and no selected coordinate, key, header sentinel or database URL.
func (a *locationAPI) assertLogsPrivate(t *testing.T, points ...lonLat) {
	t.Helper()
	logs := a.logs.String()
	if !strings.Contains(logs, locationTemporaryLog) {
		t.Fatalf("log capture missed the temporary failure: %s", logs)
	}
	forbidden := []string{locationForecastKey, os.Getenv("DATABASE_URL")}
	for _, value := range visitorHeaders {
		forbidden = append(forbidden, value)
	}
	for _, point := range points {
		for _, coordinate := range []float64{point.longitude, point.latitude} {
			forbidden = append(forbidden, strconv.FormatFloat(coordinate, 'g', -1, 64), fmt.Sprintf("%.4f", coordinate))
		}
	}
	for _, value := range forbidden {
		if strings.Contains(logs, value) {
			t.Fatal("logs disclosed a selected coordinate, key, visitor header or database URL")
		}
	}
}

// assertReady checks a served ready result against values derived from the
// request, the fixture and the database normalizer, never the projector.
func (a *locationAPI) assertReady(t *testing.T, response locationResponse, point lonLat, hours int) {
	t.Helper()
	served := decode(t, response)
	got := served.Evaluation
	if served.Selected != (servedCoordinate{point.latitude, point.longitude}) || served.DurationHours != hours ||
		got.Status != "ready" || got.PolicyVersion != "hiking-v1" || got.Forecast == nil || got.Point == nil {
		t.Fatalf("served %s, want ready for the selected point and %d hours", response.body, hours)
	}
	if got.Forecast.Model != "WRF" || got.Forecast.Grid != "1km" || !got.Forecast.ReferenceTime.Equal(a.fixture.modelRun) {
		t.Fatalf("forecast run = %+v, want WRF 1km at %s", *got.Forecast, a.fixture.modelRun)
	}
	center := a.cell(t, point).Center
	assertNear(t, "forecastCoordinate", got.Point.ForecastCoordinate, center)
	assertEffectivePoints(t, got.Point.EffectivePoints, center)
	assertCandidates(t, got.Candidates, hours, ceilHour(served.ConsultedAt), ceilHour(response.receivedAt))
}

// assertEffectivePoints requires exactly the per-variable points the
// fixture declared around the cell centre.
func assertEffectivePoints(t *testing.T, points []servedEffectivePoint, center forecast.Point) {
	t.Helper()
	want := map[string]forecast.Point{"air_temperature": offset(center, temperatureOffset), "hourly_precipitation": center,
		"wind_speed": offset(center, windOffset), "wind_direction": offset(center, windOffset), "snow_level": offset(center, snowLevelOffset)}
	if len(points) != len(want) {
		t.Fatalf("effective points = %+v, want %d variables", points, len(want))
	}
	for _, effective := range points {
		expected, ok := want[effective.Variable]
		if !ok {
			t.Fatalf("unexpected effective point variable %q", effective.Variable)
		}
		assertNear(t, effective.Variable, effective.Coordinate, expected)
		delete(want, effective.Variable)
	}
}

// assertCandidates requires consecutive hourly windows of hours length whose
// first start is the first whole hour at or after consultation.
func assertCandidates(t *testing.T, candidates []servedWindow, hours int, earliest, latest time.Time) {
	t.Helper()
	if len(candidates) == 0 || candidates[0].Start.Before(earliest) || candidates[0].Start.After(latest) {
		t.Fatalf("candidates = %+v, want a first start between %s and %s", candidates, earliest, latest)
	}
	for i, window := range candidates {
		if window.End.Sub(window.Start) != time.Duration(hours)*time.Hour || !window.Start.Equal(candidates[0].Start.Add(time.Duration(i)*time.Hour)) {
			t.Fatalf("candidate %d = %+v, want consecutive %d-hour windows", i, window, hours)
		}
	}
}

func assertNear(t *testing.T, name string, got servedCoordinate, want forecast.Point) {
	t.Helper()
	if math.Abs(got.Latitude-want.Latitude) > 1e-9 || math.Abs(got.Longitude-want.Longitude) > 1e-9 {
		t.Fatalf("%s = %+v, want %+v", name, got, want)
	}
}

func ceilHour(at time.Time) time.Time {
	if truncated := at.UTC().Truncate(time.Hour); !truncated.Equal(at) {
		return truncated.Add(time.Hour)
	}
	return at.UTC()
}

// archiveFootprint counts what monitored archive enrollment would create:
// global target and series rows, plus the owned run's sync passes,
// promotion and monitored raw responses, and whether it is still observed.
type archiveFootprint struct {
	targetRevisions, targetReferences, seriesValues int
	runPasses, runPromotions, runRawResponses       int
	runObserved                                     int
}

// withOwnedRun is the footprint a consultation must leave: unchanged global
// counts and the owned run still observed, never promoted or synchronized.
func (f archiveFootprint) withOwnedRun() archiveFootprint {
	f.runPasses, f.runPromotions, f.runRawResponses, f.runObserved = 0, 0, 0, 1
	return f
}

func readArchiveFootprint(t *testing.T, api *locationAPI) archiveFootprint {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	var f archiveFootprint
	err := api.pool.QueryRow(ctx, `SELECT
		(SELECT count(*) FROM forecast_target_revisions), (SELECT count(*) FROM forecast_target_references),
		(SELECT count(*) FROM forecast_values), (SELECT count(*) FROM forecast_sync_passes WHERE run_id = $1),
		(SELECT count(*) FROM forecast_promoted_runs WHERE current_run_id = $1),
		(SELECT count(*) FROM forecast_raw_responses WHERE model = 'WRF' AND grid = '1km' AND model_run = $2),
		(SELECT count(*) FROM forecast_observed_runs WHERE model = 'WRF' AND grid = '1km' AND current_run_id = $1)`,
		api.runID, api.fixture.modelRun).Scan(&f.targetRevisions, &f.targetReferences, &f.seriesValues,
		&f.runPasses, &f.runPromotions, &f.runRawResponses, &f.runObserved)
	if err != nil {
		t.Fatalf("read archive footprint: %v", err)
	}
	return f
}
