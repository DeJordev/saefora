package windows

import (
	"reflect"
	"testing"
	"time"

	"github.com/DeJordev/saefora/internal/hiking"
)

func TestNumericEvidenceAndLimitingCondition(t *testing.T) {
	tests := []struct {
		name          string
		change        func([]hiking.PointForecast)
		wantIndicator hiking.Indicator
		wantPoint     int
		wantInstant   int
		wantValue     float64
		wantCategory  hiking.Category
	}{
		{name: "earlier instant wins across indicators", change: func(points []hiking.PointForecast) {
			setValue(&points[1], hiking.VariablePrecipitation, hour(1), 0.5)
			setValue(&points[3], hiking.VariableWindSpeed, hour(3), 25.0/3.6)
		}, wantIndicator: hiking.IndicatorPrecipitation, wantPoint: 1, wantInstant: 1, wantValue: 0.5, wantCategory: hiking.CategoryMixed},
		{name: "indicator order breaks an equal instant", change: func(points []hiking.PointForecast) {
			setValue(&points[2], hiking.VariablePrecipitation, hour(1), 0.5)
			setValue(&points[0], hiking.VariableWindSpeed, hour(1), 25.0/3.6)
		}, wantIndicator: hiking.IndicatorPrecipitation, wantPoint: 2, wantInstant: 1, wantValue: 0.5, wantCategory: hiking.CategoryMixed},
		{name: "point order breaks an equal instant within one indicator", change: func(points []hiking.PointForecast) {
			setValue(&points[2], hiking.VariablePrecipitation, hour(1), 0.5)
			setValue(&points[0], hiking.VariablePrecipitation, hour(1), 0.5)
		}, wantIndicator: hiking.IndicatorPrecipitation, wantPoint: 0, wantInstant: 1, wantValue: 0.5, wantCategory: hiking.CategoryMixed},
		{name: "earlier instant wins within one indicator", change: func(points []hiking.PointForecast) {
			setValue(&points[0], hiking.VariableWindSpeed, hour(0), 25.0/3.6)
			setValue(&points[1], hiking.VariableWindSpeed, hour(1), 25.0/3.6)
		}, wantIndicator: hiking.IndicatorWind, wantPoint: 0, wantInstant: 0, wantValue: 25, wantCategory: hiking.CategoryMixed},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			points := []hiking.PointForecast{completeHours(3), completeHours(3), completeHours(3), completeHours(3)}
			test.change(points)
			window := Evaluate(forecastOf(points...), 3, ten).Windows[0]
			assertNumericLimit(t, window, test.wantIndicator, test.wantCategory, test.wantPoint, test.wantInstant, test.wantValue)
		})
	}
}

func TestDaylightEvidenceUsesViolatingBound(t *testing.T) {
	tests := []struct {
		name     string
		sunrise  time.Time
		sunset   time.Time
		wantAt   time.Time
		category hiking.Category
	}{
		{name: "mixed before sunrise", sunrise: ten.Add(15 * time.Minute), sunset: hour(8), wantAt: ten, category: hiking.CategoryMixed},
		{name: "mixed after sunset", sunrise: hour(-4), sunset: hour(1).Add(-15 * time.Minute), wantAt: hour(1), category: hiking.CategoryMixed},
		{name: "unfavorable before sunrise margin", sunrise: ten.Add(31 * time.Minute), sunset: hour(8), wantAt: ten, category: hiking.CategoryUnfavorable},
		{name: "unfavorable after sunset margin", sunrise: hour(-4), sunset: hour(1).Add(-31 * time.Minute), wantAt: hour(1), category: hiking.CategoryUnfavorable},
		{name: "start already beyond sunset margin", sunrise: hour(-4), sunset: hour(-1), wantAt: ten, category: hiking.CategoryUnfavorable},
		{name: "start within sunrise margin and end beyond sunset margin", sunrise: ten.Add(15 * time.Minute),
			sunset: ten.Add(20 * time.Minute), wantAt: hour(1), category: hiking.CategoryUnfavorable},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			point := completePoint(1)
			point.SolarDays[0].Sunrise, point.SolarDays[0].Sunset = test.sunrise, test.sunset
			window := singleWindow(t, point)
			want := &hiking.ConditionObservation{Indicator: hiking.IndicatorDaylight, Category: test.category,
				PointOrder: 0, Instant: test.wantAt, Sunrise: &test.sunrise, Sunset: &test.sunset}
			if got := indicator(window, hiking.IndicatorDaylight).WorstObservation; !reflect.DeepEqual(got, want) {
				t.Fatalf("daylight evidence = %+v, want %+v", got, want)
			}
			if !reflect.DeepEqual(window.LimitingCondition, want) {
				t.Fatalf("limiting condition = %+v, want %+v", window.LimitingCondition, want)
			}
		})
	}
}

func TestCrossMidnightDaylightEvidence(t *testing.T) {
	start := time.Date(2026, time.September, 25, 23, 0, 0, 0, time.UTC)
	end := start.Add(time.Hour)
	tests := []struct {
		name      string
		withSolar bool
	}{
		{name: "with solar times", withSolar: true},
		{name: "without solar times"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			point := completePoint(1)
			day := point.SolarDays[0]
			point.Values = []hiking.Value{{Variable: hiking.VariableTemperature, Instant: end, Value: 15}}
			want := &hiking.ConditionObservation{Indicator: hiking.IndicatorDaylight,
				Category: hiking.CategoryUnfavorable, Instant: end}
			wantAbsences := 0
			if !test.withSolar {
				point.SolarDays = nil
				point.SolarAbsences = []hiking.SolarAbsence{{Scope: hiking.SolarScopeAll, Cause: hiking.CauseUnprocessed}}
				wantAbsences = 1
			} else {
				want.Sunrise, want.Sunset = &day.Sunrise, &day.Sunset
			}
			window := Evaluate(forecastOf(point), 1, start).Windows[0]
			got := indicator(window, hiking.IndicatorDaylight)
			if !reflect.DeepEqual(got.WorstObservation, want) || !reflect.DeepEqual(window.LimitingCondition, want) {
				t.Fatalf("daylight = %+v, limit = %+v, want %+v", got.WorstObservation, window.LimitingCondition, want)
			}
			if len(got.Absences) != wantAbsences {
				t.Fatalf("solar absences = %+v", got.Absences)
			}
		})
	}
}

func TestWindLimitIncludesOnlyMatchingDirection(t *testing.T) {
	tests := []struct {
		name      string
		direction *float64
	}{
		{name: "matching direction", direction: floatPtr(270)},
		{name: "missing direction"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			point := completePoint(1)
			setValue(&point, hiking.VariableWindSpeed, hour(0), 25.04/3.6)
			point.Values = append(point.Values, hiking.Value{Variable: hiking.VariableWindDirection, Instant: hour(1), Value: 90})
			if test.direction != nil {
				point.Values = append(point.Values, hiking.Value{Variable: hiking.VariableWindDirection, Instant: hour(0), Value: *test.direction})
			}
			window := singleWindow(t, point)
			limit := window.LimitingCondition
			if limit == nil || limit.Indicator != hiking.IndicatorWind || limit.Value == nil || *limit.Value != 25 ||
				!reflect.DeepEqual(limit.WindDirection, test.direction) {
				t.Fatalf("wind limit = %+v, want 25 km/h and direction %v", limit, test.direction)
			}
			if evidence := indicator(window, hiking.IndicatorWind).WorstObservation; evidence == nil || evidence.WindDirection != nil {
				t.Fatalf("wind evidence = %+v, want direction only on the limiting condition", evidence)
			}
		})
	}
}

func floatPtr(value float64) *float64 { return &value }

func TestKnownEvidenceSurvivesAbsences(t *testing.T) {
	tests := []struct {
		name         string
		change       func(*hiking.PointForecast)
		wantCategory hiking.Category
		wantKnown    *hiking.ConditionObservation
		wantLimit    bool
		wantAbsences int
	}{
		{name: "favorable window has evidence without limit", wantCategory: hiking.CategoryFavorable,
			wantKnown: &hiking.ConditionObservation{Indicator: hiking.IndicatorWind, Category: hiking.CategoryFavorable,
				Instant: hour(0), Value: floatPtr(7.2)}},
		{name: "incomplete wind retains known evidence", change: func(p *hiking.PointForecast) {
			removeValue(p, hiking.VariableWindSpeed, hour(0))
		}, wantCategory: hiking.CategoryIncomplete, wantAbsences: 1,
			wantKnown: &hiking.ConditionObservation{Indicator: hiking.IndicatorWind, Category: hiking.CategoryFavorable,
				Instant: hour(1), Value: floatPtr(7.2)}},
		{name: "all wind values absent leaves no evidence", change: func(p *hiking.PointForecast) {
			removeValue(p, hiking.VariableWindSpeed, hour(0))
			removeValue(p, hiking.VariableWindSpeed, hour(1))
		}, wantCategory: hiking.CategoryIncomplete, wantAbsences: 2},
		{name: "unfavorable wind beside absence keeps limit", change: func(p *hiking.PointForecast) {
			setValue(p, hiking.VariableWindSpeed, hour(0), 10)
			removeValue(p, hiking.VariableWindSpeed, hour(1))
		}, wantCategory: hiking.CategoryUnfavorable, wantLimit: true, wantAbsences: 1,
			wantKnown: &hiking.ConditionObservation{Indicator: hiking.IndicatorWind, Category: hiking.CategoryUnfavorable,
				Instant: hour(0), Value: floatPtr(36)}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			point := completePoint(1)
			if test.change != nil {
				test.change(&point)
			}
			window := singleWindow(t, point)
			wind := indicator(window, hiking.IndicatorWind)
			if window.Category != test.wantCategory || len(wind.Absences) != test.wantAbsences ||
				(window.LimitingCondition != nil) != test.wantLimit || !reflect.DeepEqual(wind.WorstObservation, test.wantKnown) {
				t.Fatalf("window category = %s, limit = %+v, wind = %+v", window.Category, window.LimitingCondition, wind)
			}
		})
	}
}

func TestLimitingIndicatorOrderAtEqualInstant(t *testing.T) {
	tests := []struct {
		name   string
		remove []hiking.Variable
		want   hiking.Indicator
	}{
		{name: "precipitation before wind", want: hiking.IndicatorPrecipitation},
		{name: "wind before temperature", remove: []hiking.Variable{hiking.VariablePrecipitation}, want: hiking.IndicatorWind},
		{name: "temperature before daylight", remove: []hiking.Variable{hiking.VariablePrecipitation, hiking.VariableWindSpeed}, want: hiking.IndicatorTemperature},
		{name: "daylight last", remove: []hiking.Variable{hiking.VariablePrecipitation, hiking.VariableWindSpeed, hiking.VariableTemperature}, want: hiking.IndicatorDaylight},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			point := completePoint(1)
			setValue(&point, hiking.VariablePrecipitation, hour(1), 0.5)
			setValue(&point, hiking.VariableWindSpeed, hour(1), 25.0/3.6)
			setValue(&point, hiking.VariableTemperature, hour(1), 27)
			point.SolarDays[0].Sunset = hour(1).Add(-15 * time.Minute)
			for _, variable := range test.remove {
				switch variable {
				case hiking.VariablePrecipitation:
					setValue(&point, variable, hour(1), 0)
				case hiking.VariableWindSpeed:
					setValue(&point, variable, hour(1), 2)
				case hiking.VariableTemperature:
					setValue(&point, variable, hour(1), 15)
				}
			}
			limit := singleWindow(t, point).LimitingCondition
			if limit == nil || limit.Indicator != test.want || !limit.Instant.Equal(hour(1)) {
				t.Fatalf("limit = %+v, want %s at %v", limit, test.want, hour(1))
			}
		})
	}
}

func TestPrecipitationAtWindowStartIsNotEvidence(t *testing.T) {
	point := completePoint(1)
	point.Values = append(point.Values, hiking.Value{Variable: hiking.VariablePrecipitation, Instant: ten, Value: 3})
	setValue(&point, hiking.VariablePrecipitation, hour(1), 0.5)
	window := singleWindow(t, point)
	assertNumericLimit(t, window, hiking.IndicatorPrecipitation, hiking.CategoryMixed, 0, 1, 0.5)
}

func TestEachIndicatorReportsWorstKnownObservation(t *testing.T) {
	point := completeHours(2)
	setValue(&point, hiking.VariablePrecipitation, hour(1), 0.5)
	setValue(&point, hiking.VariablePrecipitation, hour(2), 2)
	setValue(&point, hiking.VariableWindSpeed, hour(0), 6)
	setValue(&point, hiking.VariableWindSpeed, hour(1), 10)
	setValue(&point, hiking.VariableWindSpeed, hour(2), 10)
	setValue(&point, hiking.VariableTemperature, hour(0), 27)
	setValue(&point, hiking.VariableTemperature, hour(1), -1)
	setValue(&point, hiking.VariableTemperature, hour(2), 31)
	window := Evaluate(forecastOf(point), 2, ten).Windows[0]
	tests := []struct {
		code     hiking.Indicator
		category hiking.Category
		instant  time.Time
		value    *float64
	}{
		{code: hiking.IndicatorPrecipitation, category: hiking.CategoryUnfavorable, instant: hour(2), value: floatPtr(2)},
		{code: hiking.IndicatorWind, category: hiking.CategoryUnfavorable, instant: hour(1), value: floatPtr(36)},
		{code: hiking.IndicatorTemperature, category: hiking.CategoryUnfavorable, instant: hour(1), value: floatPtr(-1)},
		{code: hiking.IndicatorDaylight, category: hiking.CategoryFavorable, instant: hour(2)},
	}
	for _, test := range tests {
		t.Run(string(test.code), func(t *testing.T) {
			got := indicator(window, test.code).WorstObservation
			if got == nil || got.Indicator != test.code || got.Category != test.category ||
				!got.Instant.Equal(test.instant) || !reflect.DeepEqual(got.Value, test.value) {
				t.Fatalf("worst observation = %+v, want %s at %v with value %v", got, test.category, test.instant, test.value)
			}
		})
	}
}

func assertNumericLimit(t *testing.T, window hiking.Window, code hiking.Indicator, category hiking.Category, point, instant int, value float64) {
	t.Helper()
	got := window.LimitingCondition
	want := &hiking.ConditionObservation{Indicator: code, Category: category, PointOrder: point,
		Instant: hour(instant), Value: &value}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("limiting condition = %+v, want %+v", got, want)
	}
	worst := indicator(window, code).WorstObservation
	if !reflect.DeepEqual(worst, want) {
		t.Fatalf("worst observation = %+v, want %+v", worst, want)
	}
}
