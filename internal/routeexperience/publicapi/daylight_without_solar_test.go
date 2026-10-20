package publicapi_test

import (
	"errors"
	"testing"
	"time"

	"github.com/DeJordev/saefora/internal/hiking"
	"github.com/DeJordev/saefora/internal/hiking/windows"
	"github.com/DeJordev/saefora/internal/routeexperience"
	"github.com/DeJordev/saefora/internal/routeexperience/publicapi"
)

// nextDateEvaluation is the evaluator's real output for one five-hour window
// from 22:00 UTC whose three points have values but no solar day: daylight is
// unfavourable because the window reaches the next UTC date.
func nextDateEvaluation(t *testing.T) routeexperience.RouteEvaluation {
	t.Helper()
	start := time.Date(2026, 10, 2, 22, 0, 0, 0, time.UTC)
	var forecasts []hiking.PointForecast
	for _, point := range pointResults(3) {
		forecast := hiking.PointForecast{Reference: point.Reference, Altitude: point.Altitude}
		for hour := range 6 {
			at := start.Add(time.Duration(hour) * time.Hour)
			forecast.Values = append(forecast.Values,
				hiking.Value{Variable: hiking.VariableTemperature, Instant: at, Value: 14},
				hiking.Value{Variable: hiking.VariableWindSpeed, Instant: at, Value: 3},
				hiking.Value{Variable: hiking.VariablePrecipitation, Instant: at, Value: 0})
		}
		forecasts = append(forecasts, forecast)
	}
	result := windows.Evaluate(hiking.Forecast{Model: "WRF", Grid: "1km", ModelRun: start.Add(-6 * time.Hour),
		Points: forecasts}, 5, start)
	if len(result.Windows) != 1 || result.Windows[0].Category != hiking.CategoryUnfavorable {
		t.Fatalf("evaluator windows %+v, want one unfavourable window", result.Windows)
	}
	return testEvaluation(3, routeexperience.Evaluation{Status: routeexperience.StatusReady, Result: &result})
}

func TestResponseProjectsNextDateDaylightWithoutSolarDay(t *testing.T) {
	body := encode(t, nextDateEvaluation(t))
	candidate := body["evaluation"].(map[string]any)["candidates"].([]any)[0].(map[string]any)
	want := `{"indicator":"daylight","category":"unfavorable","pointOrder":1,"instant":"2026-10-03T03:00:00Z"}`
	assertJSON(t, "limiting condition", candidate["limitingCondition"], want)
	daylight := candidate["indicators"].([]any)[3].(map[string]any)
	assertJSON(t, "daylight worst observation", daylight["worstObservation"], want)
}

func TestResponseRejectsDaylightWithoutSolarTimesOutsideTheNextDateCase(t *testing.T) {
	daylight := func(e *routeexperience.RouteEvaluation) *hiking.ConditionObservation {
		return e.Evaluation.Result.Windows[0].Indicators[3].WorstObservation
	}
	tests := map[string]func(*routeexperience.RouteEvaluation){
		"only a sunrise": func(e *routeexperience.RouteEvaluation) { sunrise := instant(6); daylight(e).Sunrise = &sunrise },
		"not at the window end": func(e *routeexperience.RouteEvaluation) {
			daylight(e).Instant = e.Evaluation.Result.Windows[0].Start
		},
		"a favourable category": func(e *routeexperience.RouteEvaluation) { daylight(e).Category = hiking.CategoryFavorable },
		"a window within one UTC date": func(e *routeexperience.RouteEvaluation) {
			window := &e.Evaluation.Result.Windows[0]
			window.End = time.Date(2026, 10, 2, 23, 59, 0, 0, time.UTC)
			daylight(e).Instant, window.LimitingCondition.Instant = window.End, window.End
		},
	}
	for name, mutate := range tests {
		t.Run(name, func(t *testing.T) {
			evaluation := nextDateEvaluation(t)
			mutate(&evaluation)
			if _, err := publicapi.Response(evaluation, "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"); !errors.Is(err, publicapi.ErrProjection) {
				t.Fatalf("Response error = %v, want ErrProjection", err)
			}
		})
	}
}
