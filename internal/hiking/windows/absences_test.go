package windows

import (
	"reflect"
	"testing"
	"time"

	"github.com/DeJordev/saefora/internal/hiking"
)

func removeValue(point *hiking.PointForecast, variable hiking.Variable, instant time.Time) {
	for i, value := range point.Values {
		if value.Variable == variable && value.Instant.Equal(instant) {
			point.Values = append(point.Values[:i], point.Values[i+1:]...)
			return
		}
	}
}

func singleWindow(t *testing.T, points ...hiking.PointForecast) hiking.Window {
	t.Helper()
	result := Evaluate(forecastOf(points...), 1, ten)
	if len(result.Windows) != 1 || result.PolicyVersion != PolicyVersion {
		t.Fatalf("windows = %d, policy = %q", len(result.Windows), result.PolicyVersion)
	}
	return result.Windows[0]
}

type precedenceCase struct {
	name           string
	change         func(*hiking.PointForecast)
	code           hiking.Indicator
	wantIndicator  hiking.Category
	wantWindow     hiking.Category
	wantKnown      *hiking.Category
	wantAbsences   int
	wantSnowAbsent int
}

func TestEvaluateMissingValuePrecedence(t *testing.T) {
	tests := []precedenceCase{
		{name: "endpoint wind absence makes window incomplete", change: func(p *hiking.PointForecast) {
			removeValue(p, hiking.VariableWindSpeed, hour(0))
		}, code: hiking.IndicatorWind, wantIndicator: hiking.CategoryIncomplete, wantWindow: hiking.CategoryIncomplete,
			wantKnown: categoryPtr(hiking.CategoryFavorable), wantAbsences: 1},
		{name: "mixed known temperature and absent endpoint is incomplete", change: func(p *hiking.PointForecast) {
			setValue(p, hiking.VariableTemperature, hour(0), 27)
			removeValue(p, hiking.VariableTemperature, hour(1))
		}, code: hiking.IndicatorTemperature, wantIndicator: hiking.CategoryIncomplete, wantWindow: hiking.CategoryIncomplete,
			wantKnown: categoryPtr(hiking.CategoryMixed), wantAbsences: 1},
		{name: "all wind values absent has no known category", change: func(p *hiking.PointForecast) {
			removeValue(p, hiking.VariableWindSpeed, hour(0))
			removeValue(p, hiking.VariableWindSpeed, hour(1))
		}, code: hiking.IndicatorWind, wantIndicator: hiking.CategoryIncomplete, wantWindow: hiking.CategoryIncomplete,
			wantAbsences: 2},
		{name: "unfavorable wind survives an absent endpoint", change: func(p *hiking.PointForecast) {
			setValue(p, hiking.VariableWindSpeed, hour(0), 10)
			removeValue(p, hiking.VariableWindSpeed, hour(1))
		}, code: hiking.IndicatorWind, wantIndicator: hiking.CategoryUnfavorable, wantWindow: hiking.CategoryUnfavorable,
			wantKnown: categoryPtr(hiking.CategoryUnfavorable), wantAbsences: 1},
		{name: "unfavorable rain survives missing wind", change: func(p *hiking.PointForecast) {
			setValue(p, hiking.VariablePrecipitation, hour(1), 3)
			removeValue(p, hiking.VariableWindSpeed, hour(0))
		}, code: hiking.IndicatorWind, wantIndicator: hiking.CategoryIncomplete, wantWindow: hiking.CategoryUnfavorable,
			wantKnown: categoryPtr(hiking.CategoryFavorable), wantAbsences: 1},
		{name: "precipitation at start is ignored and end is missing", change: func(p *hiking.PointForecast) {
			p.Values = append(p.Values, hiking.Value{Variable: hiking.VariablePrecipitation, Instant: hour(0), Value: 4})
			removeValue(p, hiking.VariablePrecipitation, hour(1))
		}, code: hiking.IndicatorPrecipitation, wantIndicator: hiking.CategoryIncomplete, wantWindow: hiking.CategoryIncomplete,
			wantAbsences: 1},
		{name: "snow gap is visible without changing category", change: func(p *hiking.PointForecast) {
			removeValue(p, hiking.VariableSnowLevel, hour(1))
		}, code: hiking.IndicatorTemperature, wantIndicator: hiking.CategoryFavorable, wantWindow: hiking.CategoryFavorable,
			wantKnown: categoryPtr(hiking.CategoryFavorable), wantSnowAbsent: 1},
		{name: "wind direction is not required", code: hiking.IndicatorWind,
			wantIndicator: hiking.CategoryFavorable, wantWindow: hiking.CategoryFavorable,
			wantKnown: categoryPtr(hiking.CategoryFavorable)},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			runPrecedenceCase(t, test)
		})
	}
}

func runPrecedenceCase(t *testing.T, test precedenceCase) {
	t.Helper()
	point := completePoint(1)
	if test.change != nil {
		test.change(&point)
	}
	window := singleWindow(t, point)
	got := indicator(window, test.code)
	if got.Category != test.wantIndicator || window.Category != test.wantWindow ||
		!reflect.DeepEqual(got.WorstKnown, test.wantKnown) || len(got.Absences) != test.wantAbsences ||
		len(window.SnowAbsences) != test.wantSnowAbsent {
		t.Fatalf("indicator = %+v, window category = %q, snow absences = %+v", got, window.Category, window.SnowAbsences)
	}
	assertMissingCauses(t, got.Absences, test.code)
	assertMissingCauses(t, window.SnowAbsences, hiking.IndicatorSnowLevel)
}

func assertMissingCauses(t *testing.T, absences []hiking.ConditionAbsence, code hiking.Indicator) {
	t.Helper()
	for _, absence := range absences {
		if absence.Cause != hiking.CauseMissing || absence.PointOrder != 0 || absence.Indicator != code {
			t.Errorf("absence = %+v, want missing at point 0 for %s", absence, code)
		}
	}
}

func categoryPtr(category hiking.Category) *hiking.Category { return &category }

func TestEvaluateExplicitNumericAbsenceScopeAndSpecificity(t *testing.T) {
	tests := []struct {
		name     string
		absences []hiking.Absence
		want     hiking.AbsenceCause
	}{
		{name: "instant scope", absences: []hiking.Absence{{Scope: hiking.ScopeInstant, Variable: hiking.VariableWindSpeed,
			Instant: hour(0), Cause: hiking.CauseSourceAbsent}}, want: hiking.CauseSourceAbsent},
		{name: "variable scope", absences: []hiking.Absence{{Scope: hiking.ScopeVariable, Variable: hiking.VariableWindSpeed,
			Cause: hiking.CauseUnprocessed}}, want: hiking.CauseUnprocessed},
		{name: "point scope", absences: []hiking.Absence{{Scope: hiking.ScopePoint,
			Cause: hiking.CauseNotAttempted}}, want: hiking.CauseNotAttempted},
		{name: "instant beats variable and point regardless of input order", absences: []hiking.Absence{
			{Scope: hiking.ScopePoint, Cause: hiking.CauseAttemptFailed},
			{Scope: hiking.ScopeVariable, Variable: hiking.VariableWindSpeed, Cause: hiking.CauseUnprocessed},
			{Scope: hiking.ScopeInstant, Variable: hiking.VariableWindSpeed, Instant: hour(0), Cause: hiking.CauseTargetError},
		}, want: hiking.CauseTargetError},
		{name: "variable beats point", absences: []hiking.Absence{
			{Scope: hiking.ScopePoint, Cause: hiking.CauseAttemptFailed},
			{Scope: hiking.ScopeVariable, Variable: hiking.VariableWindSpeed, Cause: hiking.CauseNormalizationRejected},
		}, want: hiking.CauseNormalizationRejected},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			point := completePoint(1)
			removeValue(&point, hiking.VariableWindSpeed, hour(0))
			point.Absences = test.absences
			wind := indicator(singleWindow(t, point), hiking.IndicatorWind)
			want := hiking.ConditionAbsence{Indicator: hiking.IndicatorWind, PointOrder: 0,
				Instant: hour(0), Cause: test.want}
			if !reflect.DeepEqual(wind.Absences, []hiking.ConditionAbsence{want}) {
				t.Fatalf("wind absences = %+v, want %+v", wind.Absences, want)
			}
		})
	}
}

func TestEvaluateSolarAbsence(t *testing.T) {
	date := hiking.CivilDate{Year: 2026, Month: time.September, Day: 25}
	tests := []struct {
		name      string
		absences  []hiking.SolarAbsence
		wantCause hiking.AbsenceCause
	}{
		{name: "unexplained day", wantCause: hiking.CauseMissing},
		{name: "day scope", absences: []hiking.SolarAbsence{{Scope: hiking.SolarScopeDay, Date: date,
			Cause: hiking.CauseSourceAbsent}}, wantCause: hiking.CauseSourceAbsent},
		{name: "all days", absences: []hiking.SolarAbsence{{Scope: hiking.SolarScopeAll,
			Cause: hiking.CauseAttemptFailed}}, wantCause: hiking.CauseAttemptFailed},
		{name: "day beats all days", absences: []hiking.SolarAbsence{
			{Scope: hiking.SolarScopeAll, Cause: hiking.CauseNotAttempted},
			{Scope: hiking.SolarScopeDay, Date: date, Cause: hiking.CauseTargetError},
		}, wantCause: hiking.CauseTargetError},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			point := completePoint(1)
			point.SolarDays = nil
			point.SolarAbsences = test.absences
			window := singleWindow(t, point)
			daylight := indicator(window, hiking.IndicatorDaylight)
			want := hiking.ConditionAbsence{Indicator: hiking.IndicatorDaylight, PointOrder: 0,
				SolarDate: date, Cause: test.wantCause}
			if daylight.Category != hiking.CategoryIncomplete || window.Category != hiking.CategoryIncomplete ||
				!reflect.DeepEqual(daylight.Absences, []hiking.ConditionAbsence{want}) {
				t.Fatalf("daylight = %+v, window category = %q, want absence %+v", daylight, window.Category, want)
			}
		})
	}
}

func TestEvaluateCrossMidnightDaylightDespiteSolarAbsence(t *testing.T) {
	date := hiking.CivilDate{Year: 2026, Month: time.September, Day: 25}
	start := time.Date(2026, 9, 25, 23, 0, 0, 0, time.UTC)
	end := start.Add(time.Hour)
	point := completePoint(1)
	point.Values = []hiking.Value{{Variable: hiking.VariableTemperature, Instant: end, Value: 15}}
	point.SolarDays = nil
	point.SolarAbsences = []hiking.SolarAbsence{{Scope: hiking.SolarScopeAll, Cause: hiking.CauseUnprocessed}}
	result := Evaluate(forecastOf(point), 1, start)
	if len(result.Windows) != 1 {
		t.Fatalf("cross-midnight windows = %d, want 1", len(result.Windows))
	}
	window := result.Windows[0]
	daylight := indicator(window, hiking.IndicatorDaylight)
	if daylight.Category != hiking.CategoryUnfavorable || window.Category != hiking.CategoryUnfavorable ||
		len(daylight.Absences) != 1 || daylight.Absences[0].Cause != hiking.CauseUnprocessed ||
		daylight.Absences[0].SolarDate != date {
		t.Fatalf("cross-midnight daylight = %+v, window = %q", daylight, window.Category)
	}
}

func TestEvaluateThirdPointAbsenceDoesNotHideHeavyRain(t *testing.T) {
	first, second, third := completePoint(1), completePoint(2), completePoint(3)
	setValue(&first, hiking.VariablePrecipitation, hour(1), 3)
	removeValue(&third, hiking.VariableWindSpeed, hour(1))
	third.Absences = []hiking.Absence{{
		Scope: hiking.ScopeInstant, Variable: hiking.VariableWindSpeed,
		Instant: hour(1), Cause: hiking.CauseSourceAbsent,
	}}
	window := singleWindow(t, first, second, third)
	wind := indicator(window, hiking.IndicatorWind)
	if window.Category != hiking.CategoryUnfavorable ||
		indicator(window, hiking.IndicatorPrecipitation).Category != hiking.CategoryUnfavorable ||
		wind.Category != hiking.CategoryIncomplete || !reflect.DeepEqual(wind.Absences,
		[]hiking.ConditionAbsence{{Indicator: hiking.IndicatorWind, PointOrder: 2,
			Instant: hour(1), Cause: hiking.CauseSourceAbsent}}) {
		t.Fatalf("window = %+v, wind = %+v", window, wind)
	}
}

func TestEvaluateSnowAbsencePreservesCauseWithoutChangingCategory(t *testing.T) {
	point := completePoint(1)
	removeValue(&point, hiking.VariableSnowLevel, hour(0))
	point.Absences = []hiking.Absence{{Scope: hiking.ScopeVariable,
		Variable: hiking.VariableSnowLevel, Cause: hiking.CauseTargetError}}
	window := singleWindow(t, point)
	want := []hiking.ConditionAbsence{{Indicator: hiking.IndicatorSnowLevel,
		PointOrder: 0, Instant: hour(0), Cause: hiking.CauseTargetError}}
	if window.Category != hiking.CategoryFavorable || !reflect.DeepEqual(window.SnowAbsences, want) {
		t.Fatalf("window category = %q, snow absences = %+v, want %+v", window.Category, window.SnowAbsences, want)
	}
}

func TestEvaluatePresentValueOverridesExplicitAbsence(t *testing.T) {
	point := completePoint(1)
	point.Absences = []hiking.Absence{{Scope: hiking.ScopePoint, Cause: hiking.CauseAttemptFailed}}
	point.SolarAbsences = []hiking.SolarAbsence{{Scope: hiking.SolarScopeAll, Cause: hiking.CauseNotAttempted}}
	window := singleWindow(t, point)
	if window.Category != hiking.CategoryFavorable || len(window.SnowAbsences) != 0 {
		t.Fatalf("window category = %q, snow absences = %+v", window.Category, window.SnowAbsences)
	}
	for _, result := range window.Indicators {
		if result.Category != hiking.CategoryFavorable || len(result.Absences) != 0 {
			t.Errorf("indicator = %+v, want favorable without absences", result)
		}
	}
}

func TestEvaluateWindowPrecedenceAcrossIndicators(t *testing.T) {
	tests := []struct {
		name       string
		change     func(*hiking.PointForecast)
		wantWindow hiking.Category
	}{
		{name: "all indicators favorable", wantWindow: hiking.CategoryFavorable},
		{name: "mixed indicator makes window mixed", change: func(p *hiking.PointForecast) {
			setValue(p, hiking.VariablePrecipitation, hour(1), 0.5)
		}, wantWindow: hiking.CategoryMixed},
		{name: "incomplete indicator outranks mixed indicator", change: func(p *hiking.PointForecast) {
			setValue(p, hiking.VariablePrecipitation, hour(1), 0.5)
			removeValue(p, hiking.VariableTemperature, hour(0))
		}, wantWindow: hiking.CategoryIncomplete},
		{name: "unfavorable indicator outranks incomplete indicator", change: func(p *hiking.PointForecast) {
			setValue(p, hiking.VariablePrecipitation, hour(1), 3)
			removeValue(p, hiking.VariableTemperature, hour(0))
		}, wantWindow: hiking.CategoryUnfavorable},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			point := completePoint(1)
			if test.change != nil {
				test.change(&point)
			}
			window := singleWindow(t, point)
			if window.Category != test.wantWindow {
				t.Errorf("window category = %q, want %q", window.Category, test.wantWindow)
			}
		})
	}
}

func TestEvaluateUnexplainedAbsenceNamesExpectedPointAndInstant(t *testing.T) {
	first, second := completePoint(1), completePoint(2)
	removeValue(&second, hiking.VariablePrecipitation, hour(1))
	window := singleWindow(t, first, second)
	want := []hiking.ConditionAbsence{{Indicator: hiking.IndicatorPrecipitation,
		PointOrder: 1, Instant: hour(1), Cause: hiking.CauseMissing}}
	got := indicator(window, hiking.IndicatorPrecipitation)
	if got.Category != hiking.CategoryIncomplete || !reflect.DeepEqual(got.Absences, want) {
		t.Fatalf("precipitation = %+v, want absence %+v", got, want)
	}
}
