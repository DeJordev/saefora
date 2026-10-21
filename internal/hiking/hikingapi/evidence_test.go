package hikingapi_test

import (
	"encoding/json"
	"errors"
	"math"
	"reflect"
	"testing"
	"time"

	"github.com/DeJordev/saefora/internal/hiking"
	"github.com/DeJordev/saefora/internal/hiking/hikingapi"
)

var madrid = time.FixedZone("CEST", 2*60*60)

func float(v float64) *float64 { return &v }

func category(c hiking.Category) *hiking.Category { return &c }

func at(hour int) time.Time { return time.Date(2026, 10, 2, hour, 0, 0, 0, time.UTC) }

// favorableWindow has one favourable observation per indicator, every one at
// evaluation position 0, and nil optional collections.
func favorableWindow() hiking.Window {
	observation := func(indicator hiking.Indicator, value float64) *hiking.ConditionObservation {
		return &hiking.ConditionObservation{Indicator: indicator, Category: hiking.CategoryFavorable, Instant: at(9), Value: float(value)}
	}
	sunrise, sunset := at(6), at(18)
	indicators := []hiking.IndicatorResult{
		{Indicator: hiking.IndicatorPrecipitation, WorstObservation: observation(hiking.IndicatorPrecipitation, 0)},
		{Indicator: hiking.IndicatorWind, WorstObservation: observation(hiking.IndicatorWind, 10)},
		{Indicator: hiking.IndicatorTemperature, WorstObservation: observation(hiking.IndicatorTemperature, 15)},
		{Indicator: hiking.IndicatorDaylight, WorstObservation: &hiking.ConditionObservation{Indicator: hiking.IndicatorDaylight,
			Category: hiking.CategoryFavorable, Instant: at(9), Sunrise: &sunrise, Sunset: &sunset}},
	}
	for i := range indicators {
		indicators[i].Category = hiking.CategoryFavorable
		indicators[i].WorstKnown = category(hiking.CategoryFavorable)
	}
	return hiking.Window{Start: at(9), End: at(11), Category: hiking.CategoryFavorable, Indicators: indicators}
}

// encode projects windows and returns their JSON document.
func encode(t *testing.T, windows []hiking.Window, pointOrders []int) any {
	t.Helper()
	projected, err := hikingapi.Windows(windows, pointOrders)
	if err != nil {
		t.Fatalf("project: %v", err)
	}
	body, err := json.Marshal(projected)
	if err != nil {
		t.Fatalf("encode: %v", err)
	}
	var document any
	if err := json.Unmarshal(body, &document); err != nil {
		t.Fatalf("decode: %v", err)
	}
	return document
}

// firstCandidate projects window alone and returns its JSON object.
func firstCandidate(t *testing.T, window hiking.Window, pointOrders ...int) map[string]any {
	t.Helper()
	return encode(t, []hiking.Window{window}, pointOrders).([]any)[0].(map[string]any)
}

func assertJSON(t *testing.T, got any, want string) {
	t.Helper()
	var expected any
	if err := json.Unmarshal([]byte(want), &expected); err != nil {
		t.Fatalf("decode want: %v", err)
	}
	if !reflect.DeepEqual(got, expected) {
		body, _ := json.Marshal(got)
		t.Fatalf("got\n%s\nwant\n%s", body, want)
	}
}

func TestWindowsProjectsOnePointEvidenceAsOrderOne(t *testing.T) {
	window := favorableWindow()
	window.Start = time.Date(2026, 10, 2, 11, 0, 0, 0, madrid)
	window.Category = hiking.CategoryMixed
	wind := &hiking.ConditionObservation{Indicator: hiking.IndicatorWind, Category: hiking.CategoryMixed,
		Instant: time.Date(2026, 10, 2, 12, 0, 0, 0, madrid), Value: float(42), WindDirection: float(0)}
	window.Indicators[1] = hiking.IndicatorResult{Indicator: hiking.IndicatorWind, Category: hiking.CategoryMixed,
		WorstKnown: category(hiking.CategoryMixed), WorstObservation: wind}
	window.Indicators[2] = hiking.IndicatorResult{Indicator: hiking.IndicatorTemperature, Category: hiking.CategoryFavorable,
		Absences: []hiking.ConditionAbsence{{Indicator: hiking.IndicatorTemperature, Instant: at(10), Cause: hiking.CauseTargetError}}}
	window.LimitingCondition = wind
	window.SnowAbsences = []hiking.ConditionAbsence{{Indicator: hiking.IndicatorSnowLevel, Instant: at(9), Cause: hiking.CauseSourceAbsent}}
	window.SnowReadings = []hiking.SnowReading{{Instant: at(9), Level: 0}}
	window.Warnings = []hiking.WindowWarning{{Code: hiking.WarningSnowLevelNearPoint, Instant: at(10), LowestLevel: 650}}

	assertJSON(t, encode(t, []hiking.Window{window}, []int{1}), `[{
		"start": "2026-10-02T09:00:00Z", "end": "2026-10-02T11:00:00Z", "category": "mixed",
		"limitingCondition": {"indicator": "wind", "category": "mixed", "pointOrder": 1, "instant": "2026-10-02T10:00:00Z", "value": 42, "windDirectionDegrees": 0},
		"indicators": [
			{"indicator": "precipitation", "category": "favorable", "worstKnown": "favorable", "absences": [],
			 "worstObservation": {"indicator": "precipitation", "category": "favorable", "pointOrder": 1, "instant": "2026-10-02T09:00:00Z", "value": 0}},
			{"indicator": "wind", "category": "mixed", "worstKnown": "mixed", "absences": [],
			 "worstObservation": {"indicator": "wind", "category": "mixed", "pointOrder": 1, "instant": "2026-10-02T10:00:00Z", "value": 42, "windDirectionDegrees": 0}},
			{"indicator": "temperature", "category": "favorable", "absences": [
				{"indicator": "temperature", "pointOrder": 1, "instant": "2026-10-02T10:00:00Z", "cause": "target_error"}]},
			{"indicator": "daylight", "category": "favorable", "worstKnown": "favorable", "absences": [],
			 "worstObservation": {"indicator": "daylight", "category": "favorable", "pointOrder": 1, "instant": "2026-10-02T09:00:00Z",
				"sunrise": "2026-10-02T06:00:00Z", "sunset": "2026-10-02T18:00:00Z"}}
		],
		"snowAbsences": [{"indicator": "snow_level", "pointOrder": 1, "instant": "2026-10-02T09:00:00Z", "cause": "source_absent"}],
		"snowReadings": [{"pointOrder": 1, "instant": "2026-10-02T09:00:00Z", "levelMeters": 0}],
		"warnings": [{"code": "snow_level_near_point", "pointOrder": 1, "instant": "2026-10-02T10:00:00Z", "lowestLevelMeters": 650}]
	}]`)
}

func TestWindowsMapsPositionsToNonPositionalOrders(t *testing.T) {
	window := favorableWindow()
	window.Indicators[0].WorstObservation.PointOrder = 2
	window.SnowReadings = []hiking.SnowReading{{PointOrder: 0, Instant: at(9), Level: 1000}, {PointOrder: 1, Instant: at(9), Level: 1001},
		{PointOrder: 2, Instant: at(9), Level: 1002}}
	window.Warnings = []hiking.WindowWarning{{Code: hiking.WarningSnowLevelNearPoint, PointOrder: 1, Instant: at(10), LowestLevel: 900}}

	candidate := firstCandidate(t, window, 7, 3, 12)

	assertJSON(t, candidate["snowReadings"], `[
		{"pointOrder": 7, "instant": "2026-10-02T09:00:00Z", "levelMeters": 1000},
		{"pointOrder": 3, "instant": "2026-10-02T09:00:00Z", "levelMeters": 1001},
		{"pointOrder": 12, "instant": "2026-10-02T09:00:00Z", "levelMeters": 1002}]`)
	worst := candidate["indicators"].([]any)[0].(map[string]any)["worstObservation"].(map[string]any)
	if worst["pointOrder"] != float64(12) {
		t.Fatalf("worst observation order = %v, want 12", worst["pointOrder"])
	}
	if order := candidate["warnings"].([]any)[0].(map[string]any)["pointOrder"]; order != float64(3) {
		t.Fatalf("warning order = %v, want 3", order)
	}
}

func TestWindowsKeepsEveryCategoryInCandidateOrder(t *testing.T) {
	limiting := &hiking.ConditionObservation{Indicator: hiking.IndicatorPrecipitation, Category: hiking.CategoryUnfavorable, Instant: at(10), Value: float(8)}
	var windows []hiking.Window
	for i, c := range []hiking.Category{hiking.CategoryUnfavorable, hiking.CategoryFavorable, hiking.CategoryIncomplete, hiking.CategoryMixed} {
		window := favorableWindow()
		window.Start, window.End = at(9+i), at(11+i)
		window.Category = c
		if c == hiking.CategoryMixed || c == hiking.CategoryUnfavorable {
			window.LimitingCondition = limiting
		}
		windows = append(windows, window)
	}

	var got []string
	for _, candidate := range encode(t, windows, []int{1}).([]any) {
		window := candidate.(map[string]any)
		got = append(got, window["category"].(string)+"@"+window["start"].(string))
		if _, limited := window["limitingCondition"]; limited != (window["category"] == "mixed" || window["category"] == "unfavorable") {
			t.Fatalf("window %v has limiting condition %v", window["category"], limited)
		}
	}
	want := []string{"unfavorable@2026-10-02T09:00:00Z", "favorable@2026-10-02T10:00:00Z",
		"incomplete@2026-10-02T11:00:00Z", "mixed@2026-10-02T12:00:00Z"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("candidates = %v, want %v", got, want)
	}
}

func TestWindowsCopiesEveryAbsenceCauseAndIndicator(t *testing.T) {
	causes := []hiking.AbsenceCause{hiking.CauseMissing, hiking.CauseSourceAbsent, hiking.CauseTargetError,
		hiking.CauseNormalizationRejected, hiking.CauseUnprocessed, hiking.CauseAttemptFailed, hiking.CauseNotAttempted}
	for _, cause := range causes {
		t.Run(string(cause), func(t *testing.T) {
			window := favorableWindow()
			window.Indicators[0].Absences = []hiking.ConditionAbsence{{Indicator: hiking.IndicatorPrecipitation, Instant: at(9), Cause: cause}}
			window.Indicators[1].Absences = []hiking.ConditionAbsence{{Indicator: hiking.IndicatorWind, Instant: at(9), Cause: cause}}
			window.Indicators[3].Absences = []hiking.ConditionAbsence{
				{Indicator: hiking.IndicatorDaylight, SolarDate: hiking.CivilDate{Year: 2026, Month: time.October, Day: 2}, Cause: cause}}
			window.SnowAbsences = []hiking.ConditionAbsence{{Indicator: hiking.IndicatorSnowLevel, Instant: at(10), Cause: cause}}

			candidate := firstCandidate(t, window, 1)
			indicators := candidate["indicators"].([]any)
			c := string(cause)
			assertJSON(t, indicators[0].(map[string]any)["absences"],
				`[{"indicator": "precipitation", "pointOrder": 1, "instant": "2026-10-02T09:00:00Z", "cause": "`+c+`"}]`)
			assertJSON(t, indicators[1].(map[string]any)["absences"],
				`[{"indicator": "wind", "pointOrder": 1, "instant": "2026-10-02T09:00:00Z", "cause": "`+c+`"}]`)
			assertJSON(t, indicators[3].(map[string]any)["absences"],
				`[{"indicator": "daylight", "pointOrder": 1, "solarDate": "2026-10-02", "cause": "`+c+`"}]`)
			assertJSON(t, candidate["snowAbsences"],
				`[{"indicator": "snow_level", "pointOrder": 1, "instant": "2026-10-02T10:00:00Z", "cause": "`+c+`"}]`)
		})
	}
}

// nextDateWindow ends on the next UTC date with an unfavourable daylight
// observation at its end and no solar times: the evaluator's one known case
// without a solar day.
func nextDateWindow() hiking.Window {
	window := favorableWindow()
	window.Start, window.End = at(22), at(22).Add(5*time.Hour)
	dark := &hiking.ConditionObservation{Indicator: hiking.IndicatorDaylight, Category: hiking.CategoryUnfavorable, Instant: window.End}
	window.Indicators[3] = hiking.IndicatorResult{Indicator: hiking.IndicatorDaylight, Category: hiking.CategoryUnfavorable,
		WorstKnown: category(hiking.CategoryUnfavorable), WorstObservation: dark}
	window.Category, window.LimitingCondition = hiking.CategoryUnfavorable, dark
	return window
}

func TestWindowsAcceptsNextDateDaylightWithoutSolarTimes(t *testing.T) {
	candidate := firstCandidate(t, nextDateWindow(), 1)

	assertJSON(t, candidate["limitingCondition"],
		`{"indicator": "daylight", "category": "unfavorable", "pointOrder": 1, "instant": "2026-10-03T03:00:00Z"}`)
}

func TestWindowsEncodesEmptyCollectionsAsArrays(t *testing.T) {
	assertJSON(t, encode(t, nil, []int{1}), `[]`)

	candidate := firstCandidate(t, favorableWindow(), 1)
	for _, key := range []string{"snowAbsences", "snowReadings", "warnings"} {
		assertJSON(t, candidate[key], `[]`)
	}
	assertJSON(t, candidate["indicators"].([]any)[0].(map[string]any)["absences"], `[]`)
}

func TestWindowsLeavesItsInputsUnchanged(t *testing.T) {
	windows := []hiking.Window{favorableWindow()}
	windows[0].SnowReadings = []hiking.SnowReading{{PointOrder: 1, Instant: at(9), Level: 1200}}
	orders := []int{4, 2}
	wantWindows, wantOrders := []hiking.Window{favorableWindow()}, []int{4, 2}
	wantWindows[0].SnowReadings = []hiking.SnowReading{{PointOrder: 1, Instant: at(9), Level: 1200}}

	encode(t, windows, orders)

	if !reflect.DeepEqual(windows, wantWindows) || !reflect.DeepEqual(orders, wantOrders) {
		t.Fatal("projection changed its inputs")
	}
}

func TestWindowsRejectsIncoherentEvidenceWithoutPartialList(t *testing.T) {
	tests := map[string]func(*hiking.Window){
		"position beyond orders": func(w *hiking.Window) { w.SnowReadings = []hiking.SnowReading{{PointOrder: 1, Instant: at(9)}} },
		"negative position":      func(w *hiking.Window) { w.Indicators[0].WorstObservation.PointOrder = -1 },
		"limited favourable":     func(w *hiking.Window) { w.LimitingCondition = w.Indicators[0].WorstObservation },
		"unlimited mixed":        func(w *hiking.Window) { w.Category = hiking.CategoryMixed },
		"unknown category":       func(w *hiking.Window) { w.Category = "excellent" },
		"missing indicator":      func(w *hiking.Window) { w.Indicators = w.Indicators[:3] },
		"reordered indicators": func(w *hiking.Window) {
			w.Indicators[0], w.Indicators[1] = w.Indicators[1], w.Indicators[0]
		},
		"unknown worst known":    func(w *hiking.Window) { w.Indicators[0].WorstKnown = category("excellent") },
		"value missing":          func(w *hiking.Window) { w.Indicators[2].WorstObservation.Value = nil },
		"non-finite value":       func(w *hiking.Window) { w.Indicators[2].WorstObservation.Value = float(math.NaN()) },
		"incomplete observation": func(w *hiking.Window) { w.Indicators[2].WorstObservation.Category = hiking.CategoryIncomplete },
		"unknown absence cause": func(w *hiking.Window) {
			w.Indicators[0].Absences = []hiking.ConditionAbsence{{Indicator: hiking.IndicatorPrecipitation, Instant: at(9), Cause: "guessed"}}
		},
		"invalid solar date": func(w *hiking.Window) {
			w.Indicators[3].Absences = []hiking.ConditionAbsence{{Indicator: hiking.IndicatorDaylight,
				SolarDate: hiking.CivilDate{Year: 2026, Month: time.February, Day: 30}, Cause: hiking.CauseMissing}}
		},
		"snow absence of another indicator": func(w *hiking.Window) {
			w.SnowAbsences = []hiking.ConditionAbsence{{Indicator: hiking.IndicatorWind, Instant: at(9), Cause: hiking.CauseMissing}}
		},
		"unknown window warning": func(w *hiking.Window) {
			w.Warnings = []hiking.WindowWarning{{Code: hiking.WarningStaleRun, Instant: at(9)}}
		},
		"daylight with one solar time": func(w *hiking.Window) { w.Indicators[3].WorstObservation.Sunset = nil },
		"daylight without solar times on the same date": func(w *hiking.Window) {
			w.Indicators[3].WorstObservation.Sunrise, w.Indicators[3].WorstObservation.Sunset = nil, nil
		},
	}
	for name, breakWindow := range tests {
		t.Run(name, func(t *testing.T) {
			broken := favorableWindow()
			breakWindow(&broken)

			projected, err := hikingapi.Windows([]hiking.Window{favorableWindow(), broken}, []int{1})

			if !errors.Is(err, hikingapi.ErrProjection) {
				t.Fatalf("error = %v, want ErrProjection", err)
			}
			if projected != nil {
				t.Fatalf("got partial list %v", projected)
			}
		})
	}
}
