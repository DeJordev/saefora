package windows

import (
	"reflect"
	"testing"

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
			setValue(&points[3], hiking.VariableWindSpeed, hour(2), 25.0/3.6)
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
			points := []hiking.PointForecast{completeHours(2), completeHours(2), completeHours(2), completeHours(2)}
			test.change(points)
			window := Evaluate(forecastOf(points...), 2, ten).Windows[0]
			assertNumericLimit(t, window, test.wantIndicator, test.wantCategory, test.wantPoint, test.wantInstant, test.wantValue)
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
