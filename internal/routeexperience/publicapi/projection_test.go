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
	"github.com/google/uuid"

	api "github.com/DeJordev/saefora/internal/generated"
	"github.com/DeJordev/saefora/internal/hiking"
	"github.com/DeJordev/saefora/internal/routecatalog"
	routeapi "github.com/DeJordev/saefora/internal/routecatalog/publicapi"
	"github.com/DeJordev/saefora/internal/routecatalog/publicroute"
	"github.com/DeJordev/saefora/internal/routeexperience"
	"github.com/DeJordev/saefora/internal/routeexperience/publicapi"
)

const (
	testToken = "P5aKjvKlT1sjHvduj6S9giabpB2jNz3CSRKf2lfnAGY"
	// Private sentinels that must never reach a public response.
	privateRevision       = 555444333
	privateTargetRevision = 987654321
	privateCause          = "private-diagnostic-cause"
)

var madrid = time.FixedZone("CEST", 2*60*60)

func float(v float64) *float64 { return &v }

func category(c hiking.Category) *hiking.Category { return &c }

var routeCoordinates = []routecatalog.Coordinate{
	{Latitude: 42.88, Longitude: -9.13}, {Latitude: 42.89, Longitude: -9.12}, {Latitude: 42.9, Longitude: -9.11},
	{Latitude: 42.91, Longitude: -9.1}, {Latitude: 42.92, Longitude: -9.09},
}

// testRoute returns a published route of n points in editorial order.
func testRoute(n int) publicroute.Route {
	es := "Ruta del Pindo"
	points := make([]publicroute.Point, n)
	track := make([]routecatalog.Coordinate, n)
	for i := range points {
		coordinate := routeCoordinates[i]
		points[i] = publicroute.Point{Order: i + 1, Coordinate: coordinate}
		track[i] = coordinate
	}
	points[0].AltitudeMeters = float(0)
	return publicroute.Route{
		ID:                      uuid.MustParse("6f1d2c1e-8a8c-4c47-9f61-5d1c8c2a6b10"),
		Name:                    publicroute.Text{GL: "Ruta do Pindo", ES: &es},
		ShortDescription:        publicroute.Text{GL: "Subida ao miradoiro."},
		DistanceMeters:          11250.5,
		AscentMeters:            0,
		IntendedDurationMinutes: 241,
		Rights:                  publicroute.Rights{Author: "Autora", Source: "Fonte", Basis: "license", PublicAttribution: "CC BY 4.0"},
		AccessReviewedOn:        time.Date(2026, 9, 30, 0, 0, 0, 0, time.UTC),
		Points:                  points,
		Track:                   track,
	}
}

// pointResults returns evaluator points in caller order, all sharing one
// monitored target and its registered coordinate.
func pointResults(n int) []hiking.PointResult {
	points := make([]hiking.PointResult, n)
	for i := range points {
		points[i] = hiking.PointResult{
			Order: i,
			Reference: hiking.PointReference{
				Source:         hiking.SourceTargetRevision,
				TargetRevision: privateTargetRevision,
				Coordinate:     hiking.Coordinate{Latitude: 42.881, Longitude: -9.131},
			},
			EffectivePoints: []hiking.EffectivePoint{},
		}
	}
	points[0].Altitude = float(0)
	return points
}

func instant(hour int) time.Time {
	return time.Date(2026, 10, 2, hour, 0, 0, 0, time.UTC)
}

// favorableWindow returns a window with one favourable observation per indicator.
func favorableWindow(start int) hiking.Window {
	observation := func(indicator hiking.Indicator, value float64) *hiking.ConditionObservation {
		return &hiking.ConditionObservation{Indicator: indicator, Category: hiking.CategoryFavorable, PointOrder: 0, Instant: instant(start), Value: float(value)}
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
	return hiking.Window{Start: instant(start), End: instant(start + 5), Category: hiking.CategoryFavorable, Indicators: indicators}
}

func testResult(points int, windows ...hiking.Window) *hiking.Result {
	return &hiking.Result{
		PolicyVersion: "hiking-v1",
		Model:         "WRF",
		Grid:          "1km",
		ModelRun:      time.Date(2026, 10, 2, 2, 0, 0, 0, madrid),
		RunAge:        8*time.Hour + 15*time.Minute + 500*time.Millisecond,
		Warnings:      []hiking.ResultWarning{},
		Points:        pointResults(points),
		Windows:       windows,
	}
}

func testEvaluation(points int, evaluation routeexperience.Evaluation) routeexperience.RouteEvaluation {
	return routeexperience.RouteEvaluation{
		Route:                   testRoute(points),
		RevisionID:              privateRevision,
		ConsultedAt:             time.Date(2026, 10, 2, 10, 15, 30, 500_000_000, madrid),
		EvaluationDurationHours: 5,
		Evaluation:              evaluation,
	}
}

func ready(points int, windows ...hiking.Window) routeexperience.RouteEvaluation {
	return testEvaluation(points, routeexperience.Evaluation{Status: routeexperience.StatusReady, Result: testResult(points, windows...)})
}

func emptyResult(points int, reason hiking.EmptyReason) *hiking.Result {
	result := testResult(points)
	result.Windows = []hiking.Window{}
	result.EmptyReason = reason
	return result
}

var responseSchema = func() *openapi3.Schema {
	loader := openapi3.NewLoader()
	loader.IsExternalRefsAllowed = false
	document, err := loader.LoadFromFile("../../../api/openapi.yaml")
	if err != nil {
		panic(err)
	}
	return document.Components.Schemas["RouteEvaluationResponse"].Value
}()

// encode projects evaluation and returns its JSON document after checking it
// against the source contract.
func encode(t *testing.T, evaluation routeexperience.RouteEvaluation) map[string]any {
	t.Helper()
	response, err := publicapi.Response(evaluation, testToken)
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

func TestResponseProjectsEveryOutcome(t *testing.T) {
	unsupported := testEvaluation(3, routeexperience.Evaluation{Status: routeexperience.StatusUnsupportedDuration})
	unsupported.Route.IntendedDurationMinutes = 781
	unsupported.EvaluationDurationHours = 14

	tests := map[string]struct {
		evaluation routeexperience.RouteEvaluation
		want       string
	}{
		"ready": {ready(3, favorableWindow(9)), `{"status":"ready"}`},
		"no promoted run": {
			testEvaluation(3, routeexperience.Evaluation{Status: routeexperience.StatusNoForecast, Reason: routeexperience.ReasonNoPromotedRun}),
			`{"status":"no_forecast","reason":"no_promoted_run"}`,
		},
		"no horizon": {
			testEvaluation(3, routeexperience.Evaluation{Status: routeexperience.StatusNoForecast, Reason: routeexperience.ReasonNoHorizon,
				Result: emptyResult(3, hiking.EmptyNoHorizon)}),
			`{"status":"no_forecast","reason":"no_horizon","candidates":[]}`,
		},
		"insufficient horizon": {
			testEvaluation(3, routeexperience.Evaluation{Status: routeexperience.StatusInsufficientHorizon,
				Reason: routeexperience.ReasonHorizonShorterThanDuration, Result: emptyResult(3, hiking.EmptyHorizonShorterThanDuration)}),
			`{"status":"insufficient_horizon","reason":"horizon_shorter_than_duration","candidates":[]}`,
		},
		"unsupported duration": {unsupported, `{"status":"unsupported_duration","maximumDurationHours":12}`},
		"temporary failure": {
			testEvaluation(3, routeexperience.Evaluation{Status: routeexperience.StatusTemporaryFailure, Cause: errors.New(privateCause)}),
			`{"status":"temporary_failure"}`,
		},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			document := encode(t, test.evaluation)
			outcome := document["evaluation"].(map[string]any)
			var want map[string]any
			if err := json.Unmarshal([]byte(test.want), &want); err != nil {
				t.Fatal(err)
			}
			for key, value := range want {
				if !reflect.DeepEqual(outcome[key], value) {
					t.Fatalf("evaluation.%s = %v, want %v", key, outcome[key], value)
				}
			}
		})
	}
}

func TestResponseKeepsUnsupportedRouteMinutesAndHours(t *testing.T) {
	evaluation := testEvaluation(3, routeexperience.Evaluation{Status: routeexperience.StatusUnsupportedDuration})
	evaluation.Route.IntendedDurationMinutes = 781
	evaluation.EvaluationDurationHours = 14

	document := encode(t, evaluation)
	if got := document["evaluationDurationHours"]; got != float64(14) {
		t.Fatalf("evaluationDurationHours = %v, want 14", got)
	}
	if got := document["route"].(map[string]any)["intendedDurationMinutes"]; got != float64(781) {
		t.Fatalf("intendedDurationMinutes = %v, want 781", got)
	}
	if len(document["evaluation"].(map[string]any)) != 2 {
		t.Fatalf("unsupported outcome carries more than status and maximum: %v", document["evaluation"])
	}
}

func TestResponseReusesProviderRouteDetail(t *testing.T) {
	manual, synced := ready(5, favorableWindow(9)), ready(5, favorableWindow(9))
	synced.Route.Synced = &publicroute.SyncedContent{
		SyncedText: publicroute.NewSyncedText(publicroute.SourceName{Text: "Sigüeiro-Santiago", Lang: "und"}, "xunta", "0049/e05", nil),
	}
	for origin, evaluation := range map[string]routeexperience.RouteEvaluation{"manual": manual, "synced": synced} {
		t.Run(origin, func(t *testing.T) {
			response, err := publicapi.Response(evaluation, testToken)
			if err != nil {
				t.Fatalf("project: %v", err)
			}
			want, err := routeapi.RouteDetail(evaluation.Route)
			if err != nil || !reflect.DeepEqual(response.Route, want) {
				t.Fatalf("route = %#v, want provider detail %#v, %v", response.Route, want, err)
			}
			if got, err := response.Route.Discriminator(); err != nil || got != origin {
				t.Fatalf("origin = %q, %v", got, err)
			}
		})
	}
}

func TestResponseRefusesAnUnencodableRoute(t *testing.T) {
	evaluation := ready(3, favorableWindow(9))
	evaluation.Route.DistanceMeters = math.NaN()
	if _, err := publicapi.Response(evaluation, testToken); !errors.Is(err, publicapi.ErrProjection) {
		t.Fatalf("error = %v, want ErrProjection", err)
	}
}

func TestResponseCopiesTopLevelFieldsInUTC(t *testing.T) {
	document := encode(t, ready(3, favorableWindow(9)))
	if got := document["publicationToken"]; got != testToken {
		t.Fatalf("publicationToken = %v", got)
	}
	if got := document["consultedAt"]; got != "2026-10-02T08:15:30.5Z" {
		t.Fatalf("consultedAt = %v, want UTC with fractional seconds", got)
	}
	if got := document["evaluationDurationHours"]; got != float64(5) {
		t.Fatalf("evaluationDurationHours = %v", got)
	}
	forecast := document["evaluation"].(map[string]any)["forecast"].(map[string]any)
	want := map[string]any{"model": "WRF", "grid": "1km", "referenceTime": "2026-10-02T00:00:00Z", "runAgeSeconds": 29700.5, "warnings": []any{}}
	if !reflect.DeepEqual(forecast, want) {
		t.Fatalf("forecast = %v, want %v", forecast, want)
	}
}

func TestResponseKeepsReadyWithoutFavorableCandidate(t *testing.T) {
	window := favorableWindow(9)
	window.Category = hiking.CategoryUnfavorable
	window.Indicators[1].Category = hiking.CategoryUnfavorable
	window.Indicators[1].WorstKnown = category(hiking.CategoryUnfavorable)
	window.Indicators[1].WorstObservation.Category = hiking.CategoryUnfavorable
	window.LimitingCondition = window.Indicators[1].WorstObservation

	outcome := encode(t, ready(3, window))["evaluation"].(map[string]any)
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
	evaluation := ready(3, window)
	evaluation.Evaluation.Result.Warnings = nil
	evaluation.Evaluation.Result.Points[1].EffectivePoints = nil

	response, err := publicapi.Response(evaluation, testToken)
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
	noHorizon := func() routeexperience.Evaluation {
		return routeexperience.Evaluation{Status: routeexperience.StatusNoForecast, Reason: routeexperience.ReasonNoHorizon, Result: emptyResult(3, hiking.EmptyNoHorizon)}
	}
	tests := map[string]func(*routeexperience.RouteEvaluation){
		"unknown status":              func(e *routeexperience.RouteEvaluation) { e.Evaluation.Status = "partial" },
		"ready without result":        func(e *routeexperience.RouteEvaluation) { e.Evaluation.Result = nil },
		"ready without candidates":    func(e *routeexperience.RouteEvaluation) { e.Evaluation.Result.Windows = []hiking.Window{} },
		"ready with an empty reason":  func(e *routeexperience.RouteEvaluation) { e.Evaluation.Result.EmptyReason = hiking.EmptyNoHorizon },
		"ready with a reason":         func(e *routeexperience.RouteEvaluation) { e.Evaluation.Reason = routeexperience.ReasonNoHorizon },
		"empty policy version":        func(e *routeexperience.RouteEvaluation) { e.Evaluation.Result.PolicyVersion = "" },
		"zero duration hours":         func(e *routeexperience.RouteEvaluation) { e.EvaluationDurationHours = 0 },
		"hours disagree with minutes": func(e *routeexperience.RouteEvaluation) { e.EvaluationDurationHours = 4 },
		"no forecast without reason":  func(e *routeexperience.RouteEvaluation) { e.Evaluation = noHorizon(); e.Evaluation.Reason = "" },
		"no horizon without result":   func(e *routeexperience.RouteEvaluation) { e.Evaluation = noHorizon(); e.Evaluation.Result = nil },
		"no horizon with candidates": func(e *routeexperience.RouteEvaluation) {
			e.Evaluation = noHorizon()
			e.Evaluation.Result.Windows = []hiking.Window{favorableWindow(9)}
		},
		"no horizon with another reason": func(e *routeexperience.RouteEvaluation) {
			e.Evaluation = noHorizon()
			e.Evaluation.Result.EmptyReason = hiking.EmptyHorizonShorterThanDuration
		},
		"no promoted run with a result": func(e *routeexperience.RouteEvaluation) {
			e.Evaluation = routeexperience.Evaluation{Status: routeexperience.StatusNoForecast, Reason: routeexperience.ReasonNoPromotedRun, Result: emptyResult(3, hiking.EmptyNoHorizon)}
		},
		"insufficient horizon with no horizon reason": func(e *routeexperience.RouteEvaluation) {
			e.Evaluation = noHorizon()
			e.Evaluation.Status = routeexperience.StatusInsufficientHorizon
			e.Evaluation.Reason = routeexperience.ReasonHorizonShorterThanDuration
		},
		"unsupported duration within the maximum": func(e *routeexperience.RouteEvaluation) {
			e.Evaluation = routeexperience.Evaluation{Status: routeexperience.StatusUnsupportedDuration}
		},
		"unsupported duration with a result": func(e *routeexperience.RouteEvaluation) {
			e.Route.IntendedDurationMinutes, e.EvaluationDurationHours = 781, 14
			e.Evaluation.Status = routeexperience.StatusUnsupportedDuration
		},
		"temporary failure with a result": func(e *routeexperience.RouteEvaluation) {
			e.Evaluation.Status = routeexperience.StatusTemporaryFailure
		},
	}
	for name, mutate := range tests {
		t.Run(name, func(t *testing.T) {
			evaluation := ready(3, favorableWindow(9))
			mutate(&evaluation)
			response, err := publicapi.Response(evaluation, testToken)
			if !errors.Is(err, publicapi.ErrProjection) {
				t.Fatalf("error = %v, want ErrProjection", err)
			}
			if !reflect.DeepEqual(response, api.RouteEvaluationResponse{}) {
				t.Fatalf("returned a partial response %#v", response)
			}
		})
	}
}
