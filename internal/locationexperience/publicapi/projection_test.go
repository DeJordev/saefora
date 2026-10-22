package publicapi_test

import (
	"encoding/json"
	"errors"
	"math"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/getkin/kin-openapi/openapi3"

	api "github.com/DeJordev/saefora/internal/generated"
	"github.com/DeJordev/saefora/internal/hiking"
	"github.com/DeJordev/saefora/internal/locationexperience"
	"github.com/DeJordev/saefora/internal/locationexperience/publicapi"
)

// privateCause is a diagnostic that must never reach a public response.
const privateCause = "private-diagnostic-cause"

var madrid = time.FixedZone("CEST", 2*60*60)

func float(v float64) *float64 { return &v }

func category(c hiking.Category) *hiking.Category { return &c }

func instant(hour int) time.Time {
	return time.Date(2026, 10, 2, hour, 0, 0, 0, time.UTC)
}

// favorableWindow returns a window with one favourable observation per
// indicator, all at evaluation position 0.
func favorableWindow(start int) hiking.Window {
	observation := func(indicator hiking.Indicator, value float64) *hiking.ConditionObservation {
		return &hiking.ConditionObservation{Indicator: indicator, Category: hiking.CategoryFavorable, Instant: instant(start), Value: float(value)}
	}
	daylight := &hiking.ConditionObservation{Indicator: hiking.IndicatorDaylight, Category: hiking.CategoryFavorable,
		Instant: instant(start), Sunrise: &[]time.Time{instant(6)}[0], Sunset: &[]time.Time{instant(18)}[0]}
	indicators := []hiking.IndicatorResult{
		{Indicator: hiking.IndicatorPrecipitation, WorstObservation: observation(hiking.IndicatorPrecipitation, 0)},
		{Indicator: hiking.IndicatorWind, WorstObservation: observation(hiking.IndicatorWind, 10)},
		{Indicator: hiking.IndicatorTemperature, WorstObservation: observation(hiking.IndicatorTemperature, 15)},
		{Indicator: hiking.IndicatorDaylight, WorstObservation: daylight},
	}
	for i := range indicators {
		indicators[i].Category = hiking.CategoryFavorable
		indicators[i].WorstKnown = category(hiking.CategoryFavorable)
	}
	return hiking.Window{Start: instant(start), End: instant(start + 4), Category: hiking.CategoryFavorable, Indicators: indicators}
}

// testResult returns the single ad-hoc point result the evaluator produces
// for a selected coordinate, normalized to its cell centre.
func testResult(windows ...hiking.Window) *hiking.Result {
	return &hiking.Result{
		PolicyVersion: "hiking-v1",
		Model:         "WRF",
		Grid:          "1km",
		ModelRun:      time.Date(2026, 10, 2, 2, 0, 0, 0, madrid),
		RunAge:        8*time.Hour + 15*time.Minute + 500*time.Millisecond,
		Warnings:      []hiking.ResultWarning{},
		Points: []hiking.PointResult{{
			Order:           0,
			Reference:       hiking.PointReference{Source: hiking.SourceCoordinate, Coordinate: hiking.Coordinate{Latitude: 42.875, Longitude: -8.545}},
			EffectivePoints: []hiking.EffectivePoint{},
		}},
		Windows: windows,
	}
}

func testEvaluation(evaluation locationexperience.Evaluation) locationexperience.LocationEvaluation {
	return locationexperience.LocationEvaluation{
		Selected:    hiking.Coordinate{Latitude: 42.8806, Longitude: -8.5457},
		Duration:    locationexperience.FourHours,
		ConsultedAt: time.Date(2026, 10, 2, 10, 15, 30, 500_000_000, madrid),
		Evaluation:  evaluation,
	}
}

func ready(windows ...hiking.Window) locationexperience.LocationEvaluation {
	return testEvaluation(locationexperience.Evaluation{Status: locationexperience.StatusReady, Result: testResult(windows...)})
}

func emptyResult(reason hiking.EmptyReason) *hiking.Result {
	result := testResult()
	result.Windows = []hiking.Window{}
	result.EmptyReason = reason
	return result
}

func noHorizon() locationexperience.Evaluation {
	return locationexperience.Evaluation{Status: locationexperience.StatusNoForecast,
		Reason: locationexperience.ReasonNoHorizon, Result: emptyResult(hiking.EmptyNoHorizon)}
}

func insufficientHorizon() locationexperience.Evaluation {
	return locationexperience.Evaluation{Status: locationexperience.StatusInsufficientHorizon,
		Reason: locationexperience.ReasonHorizonShorterThanDuration, Result: emptyResult(hiking.EmptyHorizonShorterThanDuration)}
}

var responseSchema = func() *openapi3.Schema {
	loader := openapi3.NewLoader()
	loader.IsExternalRefsAllowed = false
	document, err := loader.LoadFromFile("../../../api/openapi.yaml")
	if err != nil {
		panic(err)
	}
	return document.Components.Schemas["LocationEvaluationResponse"].Value
}()

// encode projects evaluation and returns its JSON document after checking it
// against the source contract.
func encode(t *testing.T, evaluation locationexperience.LocationEvaluation) map[string]any {
	t.Helper()
	response, err := publicapi.Response(evaluation)
	if err != nil {
		t.Fatalf("project: %v", err)
	}
	body, err := json.Marshal(response)
	if err != nil {
		t.Fatalf("encode: %v", err)
	}
	var document map[string]any
	if err := json.Unmarshal(body, &document); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if err := responseSchema.VisitJSON(document); err != nil {
		t.Fatalf("response violates the contract: %v\n%s", err, body)
	}
	return document
}

func TestResponseProjectsEveryOutcomeWithExactlyItsFields(t *testing.T) {
	withResult := []string{"status", "policyVersion", "forecast", "point", "candidates"}
	tests := map[string]struct {
		evaluation locationexperience.LocationEvaluation
		want       string
		keys       []string
	}{
		"ready": {ready(favorableWindow(9)), `{"status":"ready"}`, withResult},
		"no usable run": {
			testEvaluation(locationexperience.Evaluation{Status: locationexperience.StatusNoForecast, Reason: locationexperience.ReasonNoUsableRun}),
			`{"status":"no_forecast","reason":"no_usable_run"}`, []string{"status", "reason"},
		},
		"no horizon": {
			testEvaluation(noHorizon()),
			`{"status":"no_forecast","reason":"no_horizon","candidates":[]}`, append([]string{"reason"}, withResult...),
		},
		"insufficient horizon": {
			testEvaluation(insufficientHorizon()),
			`{"status":"insufficient_horizon","reason":"horizon_shorter_than_duration","candidates":[]}`, append([]string{"reason"}, withResult...),
		},
		"temporary failure": {
			testEvaluation(locationexperience.Evaluation{Status: locationexperience.StatusTemporaryFailure, Cause: errors.New(privateCause)}),
			`{"status":"temporary_failure"}`, []string{"status"},
		},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			outcome := encode(t, test.evaluation)["evaluation"].(map[string]any)
			var want map[string]any
			if err := json.Unmarshal([]byte(test.want), &want); err != nil {
				t.Fatal(err)
			}
			for key, value := range want {
				if !reflect.DeepEqual(outcome[key], value) {
					t.Fatalf("evaluation.%s = %v, want %v", key, outcome[key], value)
				}
			}
			if len(outcome) != len(test.keys) {
				t.Fatalf("evaluation has keys %v, want exactly %v", outcome, test.keys)
			}
			for _, key := range test.keys {
				if _, ok := outcome[key]; !ok {
					t.Fatalf("evaluation lacks %s: %v", key, outcome)
				}
			}
		})
	}
}

func TestResponseCopiesTopLevelFieldsInUTC(t *testing.T) {
	document := encode(t, ready(favorableWindow(9)))
	want := map[string]any{"latitude": 42.8806, "longitude": -8.5457}
	if !reflect.DeepEqual(document["selected"], want) {
		t.Fatalf("selected = %v, want %v", document["selected"], want)
	}
	if got := document["durationHours"]; got != float64(4) {
		t.Fatalf("durationHours = %v, want 4", got)
	}
	if got := document["consultedAt"]; got != "2026-10-02T08:15:30.5Z" {
		t.Fatalf("consultedAt = %v, want UTC with fractional seconds", got)
	}
	outcome := document["evaluation"].(map[string]any)
	if got := outcome["policyVersion"]; got != "hiking-v1" {
		t.Fatalf("policyVersion = %v", got)
	}
	forecast := outcome["forecast"].(map[string]any)
	wantForecast := map[string]any{"model": "WRF", "grid": "1km", "referenceTime": "2026-10-02T00:00:00Z", "runAgeSeconds": 29700.5, "warnings": []any{}}
	if !reflect.DeepEqual(forecast, wantForecast) {
		t.Fatalf("forecast = %v, want %v", forecast, wantForecast)
	}
}

func TestResponseCopiesEverySupportedDuration(t *testing.T) {
	for _, duration := range []locationexperience.DurationHours{locationexperience.TwoHours, locationexperience.FourHours, locationexperience.SixHours} {
		evaluation := ready(favorableWindow(9))
		evaluation.Duration = duration
		if got := encode(t, evaluation)["durationHours"]; got != float64(duration) {
			t.Fatalf("durationHours = %v, want %d", got, duration)
		}
	}
}

func TestResponseKeepsReadyWithoutFavorableCandidate(t *testing.T) {
	window := favorableWindow(9)
	window.Category = hiking.CategoryUnfavorable
	window.Indicators[1].Category = hiking.CategoryUnfavorable
	window.Indicators[1].WorstKnown = category(hiking.CategoryUnfavorable)
	window.Indicators[1].WorstObservation.Category = hiking.CategoryUnfavorable
	window.LimitingCondition = window.Indicators[1].WorstObservation

	outcome := encode(t, ready(window))["evaluation"].(map[string]any)
	if outcome["status"] != "ready" {
		t.Fatalf("status = %v, want ready", outcome["status"])
	}
	candidate := outcome["candidates"].([]any)[0].(map[string]any)
	if candidate["category"] != "unfavorable" || candidate["limitingCondition"] == nil {
		t.Fatalf("candidate = %v, want unfavorable with its limiting condition", candidate)
	}
}

func TestResponseEmitsEmptyArraysForNilSlices(t *testing.T) {
	window := favorableWindow(9)
	window.SnowAbsences, window.SnowReadings, window.Warnings = nil, nil, nil
	window.Indicators[0].Absences = nil
	evaluation := ready(window)
	evaluation.Evaluation.Result.Warnings = nil
	evaluation.Evaluation.Result.Points[0].EffectivePoints = nil

	response, err := publicapi.Response(evaluation)
	if err != nil {
		t.Fatalf("project: %v", err)
	}
	body, err := json.Marshal(response)
	if err != nil {
		t.Fatalf("encode: %v", err)
	}
	if strings.Contains(string(body), "null") {
		t.Fatalf("response contains null: %s", body)
	}
	encode(t, evaluation)
}

func TestResponseRejectsIncoherentOutcomes(t *testing.T) {
	tests := map[string]func(*locationexperience.LocationEvaluation){
		"unknown status":             func(e *locationexperience.LocationEvaluation) { e.Evaluation.Status = "partial" },
		"unsupported duration":       func(e *locationexperience.LocationEvaluation) { e.Duration = 3 },
		"selected latitude too high": func(e *locationexperience.LocationEvaluation) { e.Selected.Latitude = 90.5 },
		"selected longitude NaN":     func(e *locationexperience.LocationEvaluation) { e.Selected.Longitude = math.NaN() },
		"ready without result":       func(e *locationexperience.LocationEvaluation) { e.Evaluation.Result = nil },
		"ready without candidates":   func(e *locationexperience.LocationEvaluation) { e.Evaluation.Result.Windows = []hiking.Window{} },
		"ready with an empty reason": func(e *locationexperience.LocationEvaluation) {
			e.Evaluation.Result.EmptyReason = hiking.EmptyNoHorizon
		},
		"ready with a reason": func(e *locationexperience.LocationEvaluation) {
			e.Evaluation.Reason = locationexperience.ReasonNoHorizon
		},
		"empty policy version":       func(e *locationexperience.LocationEvaluation) { e.Evaluation.Result.PolicyVersion = "" },
		"no forecast without reason": func(e *locationexperience.LocationEvaluation) { e.Evaluation = noHorizon(); e.Evaluation.Reason = "" },
		"no forecast with insufficient reason": func(e *locationexperience.LocationEvaluation) {
			e.Evaluation = noHorizon()
			e.Evaluation.Reason = locationexperience.ReasonHorizonShorterThanDuration
		},
		"no horizon without result": func(e *locationexperience.LocationEvaluation) { e.Evaluation = noHorizon(); e.Evaluation.Result = nil },
		"no horizon with candidates": func(e *locationexperience.LocationEvaluation) {
			e.Evaluation = noHorizon()
			e.Evaluation.Result.Windows = []hiking.Window{favorableWindow(9)}
		},
		"no horizon with another empty reason": func(e *locationexperience.LocationEvaluation) {
			e.Evaluation = noHorizon()
			e.Evaluation.Result.EmptyReason = hiking.EmptyHorizonShorterThanDuration
		},
		"no usable run with a result": func(e *locationexperience.LocationEvaluation) {
			e.Evaluation = locationexperience.Evaluation{Status: locationexperience.StatusNoForecast,
				Reason: locationexperience.ReasonNoUsableRun, Result: emptyResult(hiking.EmptyNoHorizon)}
		},
		"insufficient horizon without reason": func(e *locationexperience.LocationEvaluation) {
			e.Evaluation = insufficientHorizon()
			e.Evaluation.Reason = ""
		},
		"insufficient horizon with no horizon result": func(e *locationexperience.LocationEvaluation) {
			e.Evaluation = insufficientHorizon()
			e.Evaluation.Result.EmptyReason = hiking.EmptyNoHorizon
		},
		"temporary failure with a result": func(e *locationexperience.LocationEvaluation) {
			e.Evaluation.Status = locationexperience.StatusTemporaryFailure
		},
		"temporary failure with a reason": func(e *locationexperience.LocationEvaluation) {
			e.Evaluation = locationexperience.Evaluation{Status: locationexperience.StatusTemporaryFailure, Reason: locationexperience.ReasonNoUsableRun}
		},
	}
	for name, mutate := range tests {
		t.Run(name, func(t *testing.T) {
			evaluation := ready(favorableWindow(9))
			mutate(&evaluation)
			response, err := publicapi.Response(evaluation)
			if !errors.Is(err, publicapi.ErrProjection) {
				t.Fatalf("error = %v, want ErrProjection", err)
			}
			if !reflect.DeepEqual(response, api.LocationEvaluationResponse{}) {
				t.Fatalf("returned a partial response %#v", response)
			}
		})
	}
}
