package publicapi_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/DeJordev/saefora/internal/hiking"
	"github.com/DeJordev/saefora/internal/routeexperience"
	"github.com/DeJordev/saefora/internal/routeexperience/publicapi"
)

// evidenceWindow is a mixed window whose evidence references every internal
// point position, with zero values and optional members present and absent.
func evidenceWindow() hiking.Window {
	window := favorableWindow(9)
	window.Start = time.Date(2026, 10, 2, 11, 0, 0, 0, madrid)
	window.Category = hiking.CategoryMixed
	wind := &hiking.ConditionObservation{Indicator: hiking.IndicatorWind, Category: hiking.CategoryMixed,
		PointOrder: 2, Instant: instant(12), Value: float(42), WindDirection: float(0)}
	window.Indicators[1] = hiking.IndicatorResult{Indicator: hiking.IndicatorWind, Category: hiking.CategoryMixed,
		WorstKnown: category(hiking.CategoryMixed), WorstObservation: wind, Absences: []hiking.ConditionAbsence{}}
	window.Indicators[2] = hiking.IndicatorResult{Indicator: hiking.IndicatorTemperature, Category: hiking.CategoryFavorable,
		Absences: []hiking.ConditionAbsence{{Indicator: hiking.IndicatorTemperature, PointOrder: 1, Instant: instant(10), Cause: hiking.CauseTargetError}}}
	window.Indicators[3].Absences = []hiking.ConditionAbsence{
		{Indicator: hiking.IndicatorDaylight, PointOrder: 2, SolarDate: hiking.CivilDate{Year: 2026, Month: time.October, Day: 2}, Cause: hiking.CauseMissing},
	}
	window.LimitingCondition = wind
	window.SnowAbsences = []hiking.ConditionAbsence{{Indicator: hiking.IndicatorSnowLevel, PointOrder: 1, Instant: instant(9), Cause: hiking.CauseSourceAbsent}}
	window.SnowReadings = []hiking.SnowReading{{PointOrder: 0, Instant: instant(9), Level: 0}, {PointOrder: 2, Instant: instant(10), Level: 1850.5}}
	window.Warnings = []hiking.WindowWarning{{Code: hiking.WarningSnowLevelNearPoint, PointOrder: 2, Instant: instant(10), LowestLevel: 650}}
	return window
}

func evidenceEvaluation() routeexperience.RouteEvaluation {
	evaluation := ready(3, evidenceWindow())
	result := evaluation.Evaluation.Result
	result.Warnings = []hiking.ResultWarning{{Code: hiking.WarningStaleRun, Age: -1500 * time.Millisecond}}
	result.Points[2].Altitude = float(627.5)
	result.Points[2].Reference.Coordinate = hiking.Coordinate{Latitude: 42.901, Longitude: -9.111}
	result.Points[2].EffectivePoints = []hiking.EffectivePoint{
		{Variable: hiking.VariableSnowLevel, Coordinate: hiking.Coordinate{Latitude: 42.902, Longitude: -9.112}},
		{Variable: hiking.VariableWindDirection, Coordinate: hiking.Coordinate{Latitude: 42.903, Longitude: -9.113}},
	}
	return evaluation
}

func decodeJSON(t *testing.T, document string) any {
	t.Helper()
	var value any
	if err := json.Unmarshal([]byte(document), &value); err != nil {
		t.Fatalf("decode %s: %v", document, err)
	}
	return value
}

func assertJSON(t *testing.T, name string, got any, want string) {
	t.Helper()
	if expected := decodeJSON(t, want); !reflect.DeepEqual(got, expected) {
		encoded, _ := json.Marshal(got)
		t.Fatalf("%s =\n%s\nwant\n%s", name, encoded, want)
	}
}

func TestResponseCopiesEveryEvidenceField(t *testing.T) {
	outcome := encode(t, evidenceEvaluation())["evaluation"].(map[string]any)
	candidate := outcome["candidates"].([]any)[0].(map[string]any)
	indicators := candidate["indicators"].([]any)

	assertJSON(t, "run warnings", outcome["forecast"].(map[string]any)["warnings"], `[{"code":"stale_run","ageSeconds":-1.5}]`)
	assertJSON(t, "points", outcome["points"], `[
		{"order":1,"latitude":42.88,"longitude":-9.13,"altitudeMeters":0,"forecastCoordinate":{"latitude":42.881,"longitude":-9.131},"effectivePoints":[]},
		{"order":2,"latitude":42.89,"longitude":-9.12,"forecastCoordinate":{"latitude":42.881,"longitude":-9.131},"effectivePoints":[]},
		{"order":3,"latitude":42.9,"longitude":-9.11,"altitudeMeters":627.5,"forecastCoordinate":{"latitude":42.901,"longitude":-9.111},
		 "effectivePoints":[{"variable":"snow_level","coordinate":{"latitude":42.902,"longitude":-9.112}},{"variable":"wind_direction","coordinate":{"latitude":42.903,"longitude":-9.113}}]}]`)
	assertJSON(t, "window bounds", []any{candidate["start"], candidate["end"], candidate["category"]},
		`["2026-10-02T09:00:00Z","2026-10-02T14:00:00Z","mixed"]`)
	assertJSON(t, "precipitation", indicators[0], `{"indicator":"precipitation","category":"favorable","worstKnown":"favorable",
		"worstObservation":{"indicator":"precipitation","category":"favorable","pointOrder":1,"instant":"2026-10-02T09:00:00Z","value":0},"absences":[]}`)
	assertJSON(t, "wind", indicators[1], `{"indicator":"wind","category":"mixed","worstKnown":"mixed",
		"worstObservation":{"indicator":"wind","category":"mixed","pointOrder":3,"instant":"2026-10-02T12:00:00Z","value":42,"windDirectionDegrees":0},"absences":[]}`)
	assertJSON(t, "temperature without known evidence", indicators[2], `{"indicator":"temperature","category":"favorable",
		"absences":[{"indicator":"temperature","pointOrder":2,"instant":"2026-10-02T10:00:00Z","cause":"target_error"}]}`)
	assertJSON(t, "daylight", indicators[3], `{"indicator":"daylight","category":"favorable","worstKnown":"favorable",
		"worstObservation":{"indicator":"daylight","category":"favorable","pointOrder":1,"instant":"2026-10-02T09:00:00Z","sunrise":"2026-10-02T06:00:00Z","sunset":"2026-10-02T18:00:00Z"},
		"absences":[{"indicator":"daylight","pointOrder":3,"solarDate":"2026-10-02","cause":"missing"}]}`)
	assertJSON(t, "limiting condition", candidate["limitingCondition"],
		`{"indicator":"wind","category":"mixed","pointOrder":3,"instant":"2026-10-02T12:00:00Z","value":42,"windDirectionDegrees":0}`)
	assertJSON(t, "snow absences", candidate["snowAbsences"], `[{"indicator":"snow_level","pointOrder":2,"instant":"2026-10-02T09:00:00Z","cause":"source_absent"}]`)
	assertJSON(t, "snow readings", candidate["snowReadings"], `[{"pointOrder":1,"instant":"2026-10-02T09:00:00Z","levelMeters":0},
		{"pointOrder":3,"instant":"2026-10-02T10:00:00Z","levelMeters":1850.5}]`)
	assertJSON(t, "window warnings", candidate["warnings"], `[{"code":"snow_level_near_point","pointOrder":3,"instant":"2026-10-02T10:00:00Z","lowestLevelMeters":650}]`)
}

func TestResponseCopiesEveryAbsenceCause(t *testing.T) {
	causes := []hiking.AbsenceCause{hiking.CauseMissing, hiking.CauseSourceAbsent, hiking.CauseTargetError,
		hiking.CauseNormalizationRejected, hiking.CauseUnprocessed, hiking.CauseAttemptFailed, hiking.CauseNotAttempted}
	window := favorableWindow(9)
	for i, cause := range causes {
		window.SnowAbsences = append(window.SnowAbsences, hiking.ConditionAbsence{
			Indicator: hiking.IndicatorSnowLevel, PointOrder: i % 3, Instant: instant(9 + i%5), Cause: cause})
	}
	absences := encode(t, ready(3, window))["evaluation"].(map[string]any)["candidates"].([]any)[0].(map[string]any)["snowAbsences"].([]any)
	for i, cause := range causes {
		if got := absences[i].(map[string]any)["cause"]; got != string(cause) {
			t.Fatalf("absence %d cause = %v, want %s", i, got, cause)
		}
	}
}

// TestResponseMapsEditorialPointOrder proves evidence is identified by the
// route's editorial order rather than the evaluator's position, and that
// points sharing a monitored target keep their own evidence.
func TestResponseMapsEditorialPointOrder(t *testing.T) {
	for _, points := range []int{3, 5} {
		t.Run(fmt.Sprint(points, " points"), func(t *testing.T) {
			window := favorableWindow(9)
			for position := range points {
				window.SnowReadings = append(window.SnowReadings, hiking.SnowReading{PointOrder: position, Instant: instant(9), Level: float64(1000 + position)})
			}
			evaluation := ready(points, window)
			// Editorial orders need not equal position + 1.
			for i := range evaluation.Route.Points {
				evaluation.Route.Points[i].Order = 5 - i
			}

			outcome := encode(t, evaluation)["evaluation"].(map[string]any)
			for position, value := range outcome["points"].([]any) {
				if got := value.(map[string]any)["order"]; got != float64(5-position) {
					t.Fatalf("point %d order = %v, want %d", position, got, 5-position)
				}
			}
			readings := outcome["candidates"].([]any)[0].(map[string]any)["snowReadings"].([]any)
			if len(readings) != points {
				t.Fatalf("got %d snow readings, want one per point", len(readings))
			}
			for position, value := range readings {
				reading := value.(map[string]any)
				if reading["pointOrder"] != float64(5-position) || reading["levelMeters"] != float64(1000+position) {
					t.Fatalf("reading %d = %v, want order %d and level %d", position, reading, 5-position, 1000+position)
				}
			}
		})
	}
}

func TestResponseOmitsServerOnlyData(t *testing.T) {
	evaluation := evidenceEvaluation()
	evaluation.Evaluation.Cause = errors.New(privateCause)
	failure := testEvaluation(3, routeexperience.Evaluation{Status: routeexperience.StatusTemporaryFailure, Cause: errors.New(privateCause)})

	for name, evaluation := range map[string]routeexperience.RouteEvaluation{"ready": evaluation, "temporary failure": failure} {
		t.Run(name, func(t *testing.T) {
			body, err := json.Marshal(encode(t, evaluation))
			if err != nil {
				t.Fatal(err)
			}
			for _, private := range []string{fmt.Sprint(privateRevision), fmt.Sprint(privateTargetRevision), privateCause,
				string(hiking.SourceTargetRevision), "targetRevision", "revisionId", "cause\":\"" + privateCause} {
				if strings.Contains(string(body), private) {
					t.Fatalf("response exposes %q: %s", private, body)
				}
			}
		})
	}
}

func TestResponseRejectsIncoherentEvidence(t *testing.T) {
	result := func(e *routeexperience.RouteEvaluation) *hiking.Result { return e.Evaluation.Result }
	window := func(e *routeexperience.RouteEvaluation) *hiking.Window { return &e.Evaluation.Result.Windows[0] }
	tests := map[string]func(*routeexperience.RouteEvaluation){
		"fewer evaluated points": func(e *routeexperience.RouteEvaluation) { result(e).Points = result(e).Points[:2] },
		"more evaluated points": func(e *routeexperience.RouteEvaluation) {
			result(e).Points = append(result(e).Points, result(e).Points[0])
		},
		"reordered evaluated points": func(e *routeexperience.RouteEvaluation) { result(e).Points[0].Order, result(e).Points[1].Order = 1, 0 },
		"duplicated evaluated point": func(e *routeexperience.RouteEvaluation) { result(e).Points[1].Order = 0 },
		"negative evidence point":    func(e *routeexperience.RouteEvaluation) { window(e).SnowReadings[0].PointOrder = -1 },
		"evidence beyond the route":  func(e *routeexperience.RouteEvaluation) { window(e).Warnings[0].PointOrder = 3 },
		"observation beyond route":   func(e *routeexperience.RouteEvaluation) { window(e).Indicators[1].WorstObservation.PointOrder = 3 },
		"absence beyond route":       func(e *routeexperience.RouteEvaluation) { window(e).Indicators[3].Absences[0].PointOrder = 9 },
		"missing observation value":  func(e *routeexperience.RouteEvaluation) { window(e).Indicators[0].WorstObservation.Value = nil },
		"missing daylight sunset":    func(e *routeexperience.RouteEvaluation) { window(e).Indicators[3].WorstObservation.Sunset = nil },
		"non-finite value":           func(e *routeexperience.RouteEvaluation) { window(e).SnowReadings[1].Level = math.Inf(1) },
		"unknown absence cause":      func(e *routeexperience.RouteEvaluation) { window(e).Indicators[2].Absences[0].Cause = "timeout" },
		"NaN wind direction": func(e *routeexperience.RouteEvaluation) {
			window(e).LimitingCondition.WindDirection = float(math.NaN())
		},
		"coordinate out of range": func(e *routeexperience.RouteEvaluation) {
			result(e).Points[2].EffectivePoints[0].Coordinate.Latitude = 91
		},
		"unprojected variable": func(e *routeexperience.RouteEvaluation) {
			result(e).Points[2].EffectivePoints[0].Variable = "relative_humidity"
		},
		"unknown window category": func(e *routeexperience.RouteEvaluation) { window(e).Category = "dangerous" },
		"incomplete worst known": func(e *routeexperience.RouteEvaluation) {
			window(e).Indicators[0].WorstKnown = category(hiking.CategoryIncomplete)
		},
		"incomplete observation": func(e *routeexperience.RouteEvaluation) {
			window(e).Indicators[0].WorstObservation.Category = hiking.CategoryIncomplete
		},
		"three indicators": func(e *routeexperience.RouteEvaluation) { window(e).Indicators = window(e).Indicators[:3] },
		"indicators out of order": func(e *routeexperience.RouteEvaluation) {
			window(e).Indicators[0], window(e).Indicators[1] = window(e).Indicators[1], window(e).Indicators[0]
		},
		"limiting snow level": func(e *routeexperience.RouteEvaluation) {
			window(e).LimitingCondition.Indicator = hiking.IndicatorSnowLevel
		},
		"mixed without limit":           func(e *routeexperience.RouteEvaluation) { window(e).LimitingCondition = nil },
		"favorable with a limit":        func(e *routeexperience.RouteEvaluation) { window(e).Category = hiking.CategoryFavorable },
		"snow absence of another kind":  func(e *routeexperience.RouteEvaluation) { window(e).SnowAbsences[0].Indicator = hiking.IndicatorWind },
		"stale run warning in a window": func(e *routeexperience.RouteEvaluation) { window(e).Warnings[0].Code = hiking.WarningStaleRun },
		"snow warning on the run": func(e *routeexperience.RouteEvaluation) {
			result(e).Warnings[0].Code = hiking.WarningSnowLevelNearPoint
		},
	}
	for name, mutate := range tests {
		t.Run(name, func(t *testing.T) {
			evaluation := evidenceEvaluation()
			mutate(&evaluation)
			if _, err := publicapi.Response(evaluation, testToken); !errors.Is(err, publicapi.ErrProjection) {
				t.Fatalf("error = %v, want ErrProjection", err)
			}
		})
	}
}
