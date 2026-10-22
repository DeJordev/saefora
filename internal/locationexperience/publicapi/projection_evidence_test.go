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
	"github.com/DeJordev/saefora/internal/locationexperience"
	"github.com/DeJordev/saefora/internal/locationexperience/publicapi"
)

// Private sentinels that must never reach a public response.
const (
	privateTargetRevision = 987654321
	privateAltitude       = 4321.25
)

// evidenceWindow is a mixed window whose evidence covers every kind the
// single point can carry, with zero values and optional members present and
// absent.
func evidenceWindow() hiking.Window {
	window := favorableWindow(9)
	window.Category = hiking.CategoryMixed
	wind := &hiking.ConditionObservation{Indicator: hiking.IndicatorWind, Category: hiking.CategoryMixed,
		Instant: instant(12), Value: float(42), WindDirection: float(0)}
	window.Indicators[1] = hiking.IndicatorResult{Indicator: hiking.IndicatorWind, Category: hiking.CategoryMixed,
		WorstKnown: category(hiking.CategoryMixed), WorstObservation: wind, Absences: []hiking.ConditionAbsence{}}
	window.Indicators[2] = hiking.IndicatorResult{Indicator: hiking.IndicatorTemperature, Category: hiking.CategoryFavorable,
		Absences: []hiking.ConditionAbsence{{Indicator: hiking.IndicatorTemperature, Instant: instant(10), Cause: hiking.CauseAttemptFailed}}}
	window.Indicators[3].Absences = []hiking.ConditionAbsence{
		{Indicator: hiking.IndicatorDaylight, SolarDate: hiking.CivilDate{Year: 2026, Month: time.October, Day: 2}, Cause: hiking.CauseMissing},
	}
	window.LimitingCondition = wind
	window.SnowAbsences = []hiking.ConditionAbsence{{Indicator: hiking.IndicatorSnowLevel, Instant: instant(9), Cause: hiking.CauseNotAttempted}}
	window.SnowReadings = []hiking.SnowReading{{Instant: instant(9), Level: 0}, {Instant: instant(10), Level: 1850.5}}
	window.Warnings = []hiking.WindowWarning{{Code: hiking.WarningSnowLevelNearPoint, Instant: instant(10), LowestLevel: 650}}
	return window
}

// evidenceEvaluation is a partial, old result whose forecast coordinates
// were adjusted to cells beyond the coast, outside Galicia.
func evidenceEvaluation() locationexperience.LocationEvaluation {
	evaluation := ready(evidenceWindow())
	result := evaluation.Evaluation.Result
	result.Warnings = []hiking.ResultWarning{{Code: hiking.WarningStaleRun, Age: 30*time.Hour + 1500*time.Millisecond}}
	result.Points[0].Reference.Coordinate = hiking.Coordinate{Latitude: 42.9, Longitude: -9.32}
	result.Points[0].EffectivePoints = []hiking.EffectivePoint{
		{Variable: hiking.VariableTemperature, Coordinate: hiking.Coordinate{Latitude: 42.9, Longitude: -9.32}},
		{Variable: hiking.VariableSnowLevel, Coordinate: hiking.Coordinate{Latitude: 42.95, Longitude: -9.35}},
	}
	evaluation.Selected = hiking.Coordinate{Latitude: 42.9105, Longitude: -9.2638}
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

func TestResponseCopiesEveryEvidenceFieldAtPointOrderOne(t *testing.T) {
	document := encode(t, evidenceEvaluation())
	outcome := document["evaluation"].(map[string]any)
	candidate := outcome["candidates"].([]any)[0].(map[string]any)
	indicators := candidate["indicators"].([]any)

	assertJSON(t, "selected", document["selected"], `{"latitude":42.9105,"longitude":-9.2638}`)
	assertJSON(t, "run warnings", outcome["forecast"].(map[string]any)["warnings"], `[{"code":"stale_run","ageSeconds":108001.5}]`)
	assertJSON(t, "point", outcome["point"], `{"forecastCoordinate":{"latitude":42.9,"longitude":-9.32},
		"effectivePoints":[{"variable":"air_temperature","coordinate":{"latitude":42.9,"longitude":-9.32}},
		{"variable":"snow_level","coordinate":{"latitude":42.95,"longitude":-9.35}}]}`)
	assertJSON(t, "window bounds", []any{candidate["start"], candidate["end"], candidate["category"]},
		`["2026-10-02T09:00:00Z","2026-10-02T13:00:00Z","mixed"]`)
	assertJSON(t, "precipitation", indicators[0], `{"indicator":"precipitation","category":"favorable","worstKnown":"favorable",
		"worstObservation":{"indicator":"precipitation","category":"favorable","pointOrder":1,"instant":"2026-10-02T09:00:00Z","value":0},"absences":[]}`)
	assertJSON(t, "wind", indicators[1], `{"indicator":"wind","category":"mixed","worstKnown":"mixed",
		"worstObservation":{"indicator":"wind","category":"mixed","pointOrder":1,"instant":"2026-10-02T12:00:00Z","value":42,"windDirectionDegrees":0},"absences":[]}`)
	assertJSON(t, "temperature without known evidence", indicators[2], `{"indicator":"temperature","category":"favorable",
		"absences":[{"indicator":"temperature","pointOrder":1,"instant":"2026-10-02T10:00:00Z","cause":"attempt_failed"}]}`)
	assertJSON(t, "daylight", indicators[3], `{"indicator":"daylight","category":"favorable","worstKnown":"favorable",
		"worstObservation":{"indicator":"daylight","category":"favorable","pointOrder":1,"instant":"2026-10-02T09:00:00Z","sunrise":"2026-10-02T06:00:00Z","sunset":"2026-10-02T18:00:00Z"},
		"absences":[{"indicator":"daylight","pointOrder":1,"solarDate":"2026-10-02","cause":"missing"}]}`)
	assertJSON(t, "limiting condition", candidate["limitingCondition"],
		`{"indicator":"wind","category":"mixed","pointOrder":1,"instant":"2026-10-02T12:00:00Z","value":42,"windDirectionDegrees":0}`)
	assertJSON(t, "snow absences", candidate["snowAbsences"], `[{"indicator":"snow_level","pointOrder":1,"instant":"2026-10-02T09:00:00Z","cause":"not_attempted"}]`)
	assertJSON(t, "snow readings", candidate["snowReadings"], `[{"pointOrder":1,"instant":"2026-10-02T09:00:00Z","levelMeters":0},
		{"pointOrder":1,"instant":"2026-10-02T10:00:00Z","levelMeters":1850.5}]`)
	assertJSON(t, "window warnings", candidate["warnings"], `[{"code":"snow_level_near_point","pointOrder":1,"instant":"2026-10-02T10:00:00Z","lowestLevelMeters":650}]`)
}

// TestResponseKeepsEveryCategoryInOrder proves candidates are neither
// reclassified, merged nor dropped, whatever their category.
func TestResponseKeepsEveryCategoryInOrder(t *testing.T) {
	unfavorable := favorableWindow(11)
	unfavorable.Category = hiking.CategoryUnfavorable
	unfavorable.Indicators[0].Category = hiking.CategoryUnfavorable
	unfavorable.Indicators[0].WorstKnown = category(hiking.CategoryUnfavorable)
	unfavorable.Indicators[0].WorstObservation.Category = hiking.CategoryUnfavorable
	unfavorable.LimitingCondition = unfavorable.Indicators[0].WorstObservation
	incomplete := favorableWindow(12)
	incomplete.Category = hiking.CategoryIncomplete
	incomplete.Indicators[2] = hiking.IndicatorResult{Indicator: hiking.IndicatorTemperature, Category: hiking.CategoryIncomplete,
		Absences: []hiking.ConditionAbsence{{Indicator: hiking.IndicatorTemperature, Instant: instant(12), Cause: hiking.CauseSourceAbsent}}}
	mixed := evidenceWindow()
	mixed.Start, mixed.End = instant(10), instant(14)

	outcome := encode(t, ready(favorableWindow(9), mixed, unfavorable, incomplete))["evaluation"].(map[string]any)
	var got []string
	for _, candidate := range outcome["candidates"].([]any) {
		window := candidate.(map[string]any)
		got = append(got, fmt.Sprint(window["start"], " ", window["category"]))
	}
	want := []string{"2026-10-02T09:00:00Z favorable", "2026-10-02T10:00:00Z mixed",
		"2026-10-02T11:00:00Z unfavorable", "2026-10-02T12:00:00Z incomplete"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("candidates = %v, want %v", got, want)
	}
}

func TestResponseInventsNoSnowWarning(t *testing.T) {
	window := favorableWindow(9)
	window.SnowReadings = []hiking.SnowReading{{Instant: instant(9), Level: 200}}
	candidate := encode(t, ready(window))["evaluation"].(map[string]any)["candidates"].([]any)[0].(map[string]any)
	assertJSON(t, "warnings", candidate["warnings"], `[]`)
}

func TestResponseOmitsServerOnlyData(t *testing.T) {
	evaluation := evidenceEvaluation()
	evaluation.Evaluation.Result.Points[0].Altitude = float(privateAltitude)
	failure := testEvaluation(locationexperience.Evaluation{Status: locationexperience.StatusTemporaryFailure, Cause: errors.New(privateCause)})

	for name, evaluation := range map[string]locationexperience.LocationEvaluation{"ready": evaluation, "temporary failure": failure} {
		t.Run(name, func(t *testing.T) {
			body, err := json.Marshal(encode(t, evaluation))
			if err != nil {
				t.Fatal(err)
			}
			for _, private := range []string{privateCause, fmt.Sprint(privateAltitude), `"source"`, `"cause":"` + privateCause,
				"targetRevision", "altitude", `"order":`} {
				if strings.Contains(string(body), private) {
					t.Fatalf("response exposes %q: %s", private, body)
				}
			}
		})
	}
}

func TestResponseRejectsIncoherentEvidence(t *testing.T) {
	result := func(e *locationexperience.LocationEvaluation) *hiking.Result { return e.Evaluation.Result }
	point := func(e *locationexperience.LocationEvaluation) *hiking.PointResult {
		return &e.Evaluation.Result.Points[0]
	}
	window := func(e *locationexperience.LocationEvaluation) *hiking.Window { return &e.Evaluation.Result.Windows[0] }
	tests := map[string]func(*locationexperience.LocationEvaluation){
		"no evaluated point":   func(e *locationexperience.LocationEvaluation) { result(e).Points = []hiking.PointResult{} },
		"two evaluated points": func(e *locationexperience.LocationEvaluation) { result(e).Points = append(result(e).Points, *point(e)) },
		"point at position 1":  func(e *locationexperience.LocationEvaluation) { point(e).Order = 1 },
		"monitored target source": func(e *locationexperience.LocationEvaluation) {
			point(e).Reference.Source = hiking.SourceTargetRevision
		},
		"target revision identity": func(e *locationexperience.LocationEvaluation) {
			point(e).Reference.TargetRevision = privateTargetRevision
		},
		"forecast coordinate out of range": func(e *locationexperience.LocationEvaluation) {
			point(e).Reference.Coordinate.Longitude = 180.5
		},
		"NaN effective coordinate": func(e *locationexperience.LocationEvaluation) {
			point(e).EffectivePoints[1].Coordinate.Latitude = math.NaN()
		},
		"unprojected variable": func(e *locationexperience.LocationEvaluation) {
			point(e).EffectivePoints[0].Variable = "relative_humidity"
		},
		"evidence beyond the point": func(e *locationexperience.LocationEvaluation) { window(e).SnowReadings[1].PointOrder = 1 },
		"negative evidence point":   func(e *locationexperience.LocationEvaluation) { window(e).Warnings[0].PointOrder = -1 },
		"observation beyond point": func(e *locationexperience.LocationEvaluation) {
			window(e).Indicators[1].WorstObservation.PointOrder = 1
		},
		"missing observation value": func(e *locationexperience.LocationEvaluation) { window(e).Indicators[0].WorstObservation.Value = nil },
		"mixed without limit":       func(e *locationexperience.LocationEvaluation) { window(e).LimitingCondition = nil },
		"unknown absence cause":     func(e *locationexperience.LocationEvaluation) { window(e).Indicators[2].Absences[0].Cause = "timeout" },
		"snow warning on the run": func(e *locationexperience.LocationEvaluation) {
			result(e).Warnings[0].Code = hiking.WarningSnowLevelNearPoint
		},
	}
	for name, mutate := range tests {
		t.Run(name, func(t *testing.T) {
			evaluation := evidenceEvaluation()
			mutate(&evaluation)
			if _, err := publicapi.Response(evaluation); !errors.Is(err, publicapi.ErrProjection) {
				t.Fatalf("error = %v, want ErrProjection", err)
			}
		})
	}
}
