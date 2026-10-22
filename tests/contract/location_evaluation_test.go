package contract_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/DeJordev/saefora/internal/hiking"
	"github.com/DeJordev/saefora/internal/locationexperience"
	locationapi "github.com/DeJordev/saefora/internal/locationexperience/publicapi"
	"github.com/DeJordev/saefora/internal/platform/app"
	"github.com/DeJordev/saefora/internal/platform/httpserver"
)

// consultation answers every location consultation through answer and counts
// them, so a test cannot pass on a request that never reached it.
type consultation struct {
	answer func(context.Context, locationexperience.Request) (locationexperience.LocationEvaluation, error)
	calls  atomic.Int32
}

func (c *consultation) Evaluate(ctx context.Context, request locationexperience.Request) (locationexperience.LocationEvaluation, error) {
	c.calls.Add(1)
	return c.answer(ctx, request)
}

// outcome answers request with evaluation, keeping the request's own point
// and duration as the consultation would.
func outcome(evaluation locationexperience.Evaluation) func(context.Context, locationexperience.Request) (locationexperience.LocationEvaluation, error) {
	return func(_ context.Context, request locationexperience.Request) (locationexperience.LocationEvaluation, error) {
		return locationexperience.LocationEvaluation{Selected: request.Selected, Duration: request.Duration,
			ConsultedAt: time.Date(2026, 10, 21, 9, 12, 0, 0, time.UTC), Evaluation: evaluation}, nil
	}
}

func refusing(err error) func(context.Context, locationexperience.Request) (locationexperience.LocationEvaluation, error) {
	return func(context.Context, locationexperience.Request) (locationexperience.LocationEvaluation, error) {
		return locationexperience.LocationEvaluation{}, err
	}
}

func locationInstant(hour int) time.Time { return time.Date(2026, 10, 21, hour, 0, 0, 0, time.UTC) }

// pointResult is the single point the consultation normalized to its forecast
// cell, with one effective point that differs from that cell.
func pointResult(windows ...hiking.Window) *hiking.Result {
	return &hiking.Result{
		PolicyVersion: "hiking-2026-10", Model: "WRF", Grid: "1km", ModelRun: locationInstant(0), RunAge: 9 * time.Hour,
		Warnings: []hiking.ResultWarning{},
		Points: []hiking.PointResult{{
			Reference: hiking.PointReference{Source: hiking.SourceCoordinate, Coordinate: hiking.Coordinate{Latitude: 42.875, Longitude: -8.545}},
			EffectivePoints: []hiking.EffectivePoint{
				{Variable: hiking.VariableSnowLevel, Coordinate: hiking.Coordinate{Latitude: 42.85, Longitude: -8.55}}},
		}},
		Windows: windows,
	}
}

func favorableLocationWindow() hiking.Window {
	favorable := hiking.CategoryFavorable
	indicators := []hiking.IndicatorResult{}
	for _, indicator := range []hiking.Indicator{hiking.IndicatorPrecipitation, hiking.IndicatorWind, hiking.IndicatorTemperature} {
		value := 1.0
		indicators = append(indicators, hiking.IndicatorResult{Indicator: indicator, Category: favorable, WorstKnown: &favorable,
			WorstObservation: &hiking.ConditionObservation{Indicator: indicator, Category: favorable, Instant: locationInstant(10), Value: &value}})
	}
	sunrise, sunset := locationInstant(6), locationInstant(18)
	indicators = append(indicators, hiking.IndicatorResult{Indicator: hiking.IndicatorDaylight, Category: favorable, WorstKnown: &favorable,
		WorstObservation: &hiking.ConditionObservation{Indicator: hiking.IndicatorDaylight, Category: favorable,
			Instant: locationInstant(10), Sunrise: &sunrise, Sunset: &sunset}})
	return hiking.Window{Start: locationInstant(10), End: locationInstant(12), Category: favorable, Indicators: indicators}
}

func emptyPointResult(reason hiking.EmptyReason) *hiking.Result {
	result := pointResult()
	result.Windows = []hiking.Window{}
	result.EmptyReason = reason
	return result
}

// serveLocation posts body through the real server composed by the public app
// constructor around evaluator.
func serveLocation(t *testing.T, evaluator locationapi.Evaluator, body string) *httptest.ResponseRecorder {
	t.Helper()
	server, err := httpserver.New("", app.NewHandler(readyChecker{}, nil, nil,
		app.WithLocationEvaluation(locationapi.NewHandler(evaluator, slog.New(slog.DiscardHandler)))), slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatalf("create server: %v", err)
	}
	response := httptest.NewRecorder()
	server.Handler.ServeHTTP(response, locationRequest(body))
	return response
}

func locationRequest(body string) *http.Request {
	request := httptest.NewRequest(http.MethodPost, "/api/v1/location-evaluations", strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	return request
}

func locationBody(durationHours int) string {
	return fmt.Sprintf(`{"latitude":42.8806,"longitude":-8.5457,"durationHours":%d}`, durationHours)
}

// Every agreed outcome and refusal, answered by the composed consultation,
// reaches the caller through the real router in a shape the contract accepts.
func TestServedLocationResponsesSatisfyTheContract(t *testing.T) {
	cases := []struct {
		name   string
		answer func(context.Context, locationexperience.Request) (locationexperience.LocationEvaluation, error)
		status int
	}{
		{name: "ready", answer: outcome(locationexperience.Evaluation{Status: locationexperience.StatusReady,
			Result: pointResult(favorableLocationWindow())}), status: http.StatusOK},
		{name: "no usable run", answer: outcome(locationexperience.Evaluation{Status: locationexperience.StatusNoForecast,
			Reason: locationexperience.ReasonNoUsableRun}), status: http.StatusOK},
		{name: "no horizon", answer: outcome(locationexperience.Evaluation{Status: locationexperience.StatusNoForecast,
			Reason: locationexperience.ReasonNoHorizon, Result: emptyPointResult(hiking.EmptyNoHorizon)}), status: http.StatusOK},
		{name: "insufficient horizon", answer: outcome(locationexperience.Evaluation{Status: locationexperience.StatusInsufficientHorizon,
			Reason: locationexperience.ReasonHorizonShorterThanDuration, Result: emptyPointResult(hiking.EmptyHorizonShorterThanDuration)}),
			status: http.StatusOK},
		{name: "temporary failure", answer: outcome(locationexperience.Evaluation{Status: locationexperience.StatusTemporaryFailure,
			Cause: errors.New("private cause")}), status: http.StatusOK},
		{name: "invalid request", answer: refusing(locationexperience.ErrInvalidRequest), status: http.StatusBadRequest},
		{name: "outside Galicia", answer: refusing(locationexperience.ErrOutsideGalicia), status: http.StatusUnprocessableEntity},
		{name: "eligibility unavailable", answer: refusing(locationexperience.ErrEligibilityUnavailable), status: http.StatusServiceUnavailable},
		{name: "defect", answer: refusing(errors.New("private defect")), status: http.StatusInternalServerError},
		{name: "incoherent result", answer: outcome(locationexperience.Evaluation{Status: locationexperience.StatusReady}),
			status: http.StatusInternalServerError},
	}
	for _, testCase := range cases {
		for _, duration := range []int{2, 4, 6} {
			t.Run(fmt.Sprintf("%s/%dh", testCase.name, duration), func(t *testing.T) {
				evaluator := &consultation{answer: testCase.answer}
				response := serveLocation(t, evaluator, locationBody(duration))

				if evaluator.calls.Load() != 1 {
					t.Fatalf("expected one consultation, got %d", evaluator.calls.Load())
				}
				assertServedLocation(t, response, testCase.status)
				if testCase.status == http.StatusOK && !strings.Contains(response.Body.String(), fmt.Sprintf(`"durationHours":%d`, duration)) {
					t.Fatalf("expected the requested duration in %s", response.Body)
				}
			})
		}
	}
}

func assertServedLocation(t *testing.T, response *httptest.ResponseRecorder, status int) {
	t.Helper()
	if response.Code != status || response.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("expected %d with no-store, got %d %v %s", status, response.Code, response.Header(), response.Body)
	}
	if err := validateResponse(t, locationRequest(""), response.Code, response.Header(), response.Body.Bytes()); err != nil {
		t.Fatalf("served response does not satisfy the contract: %v\n%s", err, response.Body)
	}
}

// A ready response carries the selected point, the forecast cell it was
// normalized to and each effective point as distinct public provenance.
func TestServedLocationResponseCarriesItsProvenance(t *testing.T) {
	response := serveLocation(t, &consultation{answer: outcome(locationexperience.Evaluation{
		Status: locationexperience.StatusReady, Result: pointResult(favorableLocationWindow())})}, locationBody(2))

	var body struct {
		Selected   map[string]float64 `json:"selected"`
		Evaluation struct {
			Point struct {
				ForecastCoordinate map[string]float64 `json:"forecastCoordinate"`
				EffectivePoints    []struct {
					Variable   string             `json:"variable"`
					Coordinate map[string]float64 `json:"coordinate"`
				} `json:"effectivePoints"`
			} `json:"point"`
		} `json:"evaluation"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	point := body.Evaluation.Point
	if body.Selected["latitude"] != 42.8806 || body.Selected["longitude"] != -8.5457 ||
		point.ForecastCoordinate["latitude"] != 42.875 || point.ForecastCoordinate["longitude"] != -8.545 ||
		len(point.EffectivePoints) != 1 || point.EffectivePoints[0].Coordinate["latitude"] != 42.85 {
		t.Fatalf("unexpected provenance: %s", response.Body)
	}
}

// The seventeenth concurrent consultation is refused as busy in the
// documented shape, without consulting, while sixteen hold the shared limit.
func TestServedLocationBusyRefusalSatisfiesTheContract(t *testing.T) {
	entered, release := make(chan struct{}), make(chan struct{})
	evaluator := &consultation{answer: func(ctx context.Context, request locationexperience.Request) (locationexperience.LocationEvaluation, error) {
		entered <- struct{}{}
		<-release
		return outcome(locationexperience.Evaluation{Status: locationexperience.StatusTemporaryFailure})(ctx, request)
	}}
	server, err := httpserver.New("", app.NewHandler(readyChecker{}, nil, nil,
		app.WithLocationEvaluation(locationapi.NewHandler(evaluator, slog.New(slog.DiscardHandler)))), slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatalf("create server: %v", err)
	}
	var wg sync.WaitGroup
	defer wg.Wait()
	finished := make(chan int, 16)
	for range 16 {
		wg.Go(func() {
			recorder := httptest.NewRecorder()
			server.Handler.ServeHTTP(recorder, locationRequest(locationBody(2)))
			finished <- recorder.Code
		})
	}
	// A request that answers before holding a slot fails the test instead of
	// leaving it waiting for consultations that never start.
	for range 16 {
		select {
		case <-entered:
		case status := <-finished:
			close(release)
			t.Fatalf("a request answered %d without holding a slot", status)
		}
	}

	response := httptest.NewRecorder()
	server.Handler.ServeHTTP(response, locationRequest(locationBody(2)))
	close(release)

	assertServedLocation(t, response, http.StatusServiceUnavailable)
	if strings.TrimSpace(response.Body.String()) != `{"code":"busy"}` || evaluator.calls.Load() != 16 {
		t.Fatalf("expected busy without a 17th consultation, got %s after %d", response.Body, evaluator.calls.Load())
	}
}

// Each mutation of a served response breaks one contractual rule, so the
// validation above cannot pass by accepting everything.
func TestMutatedLocationResponsesFailValidation(t *testing.T) {
	served := serveLocation(t, &consultation{answer: outcome(locationexperience.Evaluation{
		Status: locationexperience.StatusReady, Result: pointResult(favorableLocationWindow())})}, locationBody(2))
	ready := served.Body.String()
	cases := []struct {
		name   string
		status int
		header http.Header
		body   string
	}{
		{name: "undocumented status", status: http.StatusCreated, header: contractualHeaders(), body: ready},
		{name: "missing no-store", status: http.StatusOK, header: http.Header{"Content-Type": {"application/json"}}, body: ready},
		{name: "route points", status: http.StatusOK, header: contractualHeaders(), body: strings.Replace(ready, `"point":`, `"points":`, 1)},
		{name: "private field", status: http.StatusOK, header: contractualHeaders(),
			body: strings.Replace(ready, `"selected":`, `"targetRevision":7,"selected":`, 1)},
		{name: "unlisted duration", status: http.StatusOK, header: contractualHeaders(),
			body: strings.Replace(ready, `"durationHours":2`, `"durationHours":3`, 1)},
		{name: "route error code", status: http.StatusUnprocessableEntity, header: contractualHeaders(), body: `{"code":"not_found"}`},
	}
	assertServedLocation(t, served, http.StatusOK)
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			if validateResponse(t, locationRequest(""), testCase.status, testCase.header, []byte(testCase.body)) == nil {
				t.Fatal("expected the mutated response to fail validation")
			}
		})
	}
}
