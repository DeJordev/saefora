package windows

import (
	"testing"
	"time"

	"github.com/DeJordev/saefora/internal/hiking"
)

func completePoint(id hiking.TargetRevisionID) hiking.PointForecast {
	point := revisionPoint(id, []hiking.Value{
		{Variable: hiking.VariableTemperature, Instant: hour(0), Value: 15},
		{Variable: hiking.VariableTemperature, Instant: hour(1), Value: 15},
		{Variable: hiking.VariableWindSpeed, Instant: hour(0), Value: 2},
		{Variable: hiking.VariableWindSpeed, Instant: hour(1), Value: 2},
		{Variable: hiking.VariablePrecipitation, Instant: hour(1), Value: 0},
		{Variable: hiking.VariableSnowLevel, Instant: hour(0), Value: 2000},
		{Variable: hiking.VariableSnowLevel, Instant: hour(1), Value: 2000},
	})
	point.SolarDays = []hiking.SolarDay{{
		Date:    hiking.CivilDate{Year: 2026, Month: time.September, Day: 25},
		Sunrise: hour(-4), Sunset: hour(8),
	}}
	return point
}

func setValue(point *hiking.PointForecast, variable hiking.Variable, instant time.Time, value float64) {
	for i := range point.Values {
		if point.Values[i].Variable == variable && point.Values[i].Instant.Equal(instant) {
			point.Values[i].Value = value
			return
		}
	}
}

func indicator(result hiking.Window, code hiking.Indicator) hiking.IndicatorResult {
	for _, item := range result.Indicators {
		if item.Indicator == code {
			return item
		}
	}
	return hiking.IndicatorResult{}
}

func TestEvaluateIndicatorAndWindowCategories(t *testing.T) {
	tests := []struct {
		name         string
		change       func(*hiking.PointForecast, *hiking.PointForecast)
		wantWindow   hiking.Category
		wantCode     hiking.Indicator
		wantCategory hiking.Category
	}{
		{name: "complete values are favorable", wantWindow: hiking.CategoryFavorable,
			wantCode: hiking.IndicatorPrecipitation, wantCategory: hiking.CategoryFavorable},
		{name: "temperature at the end is mixed", change: func(_, last *hiking.PointForecast) {
			setValue(last, hiking.VariableTemperature, hour(1), 27)
		}, wantWindow: hiking.CategoryMixed, wantCode: hiking.IndicatorTemperature, wantCategory: hiking.CategoryMixed},
		{name: "wind at the start of the last point is unfavorable", change: func(_, last *hiking.PointForecast) {
			setValue(last, hiking.VariableWindSpeed, hour(0), 10)
		}, wantWindow: hiking.CategoryUnfavorable, wantCode: hiking.IndicatorWind, wantCategory: hiking.CategoryUnfavorable},
		{name: "precipitation at the end of the first point is unfavorable", change: func(first, _ *hiking.PointForecast) {
			setValue(first, hiking.VariablePrecipitation, hour(1), 2)
		}, wantWindow: hiking.CategoryUnfavorable, wantCode: hiking.IndicatorPrecipitation, wantCategory: hiking.CategoryUnfavorable},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			first, last := completePoint(1), completePoint(2)
			if test.change != nil {
				test.change(&first, &last)
			}
			result := Evaluate(forecastOf(first, last), 1, ten)
			if len(result.Windows) != 1 {
				t.Fatalf("windows = %d, want 1", len(result.Windows))
			}
			window := result.Windows[0]
			if window.Category != test.wantWindow {
				t.Errorf("window category = %q, want %q", window.Category, test.wantWindow)
			}
			if len(window.Indicators) != 4 {
				t.Fatalf("indicators = %d, want 4", len(window.Indicators))
			}
			if got := indicator(window, test.wantCode).Category; got != test.wantCategory {
				t.Errorf("%s category = %q, want %q", test.wantCode, got, test.wantCategory)
			}
		})
	}
}
