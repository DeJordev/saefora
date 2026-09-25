package windows

import (
	"reflect"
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

// completeHours returns favorable values for every hour from 10:00 to the
// last offset, with precipitation starting one hour later.
func completeHours(last int) hiking.PointForecast {
	point := completePoint(1)
	point.Values = nil
	for n := 0; n <= last; n++ {
		point.Values = append(point.Values,
			hiking.Value{Variable: hiking.VariableTemperature, Instant: hour(n), Value: 15},
			hiking.Value{Variable: hiking.VariableWindSpeed, Instant: hour(n), Value: 2},
			hiking.Value{Variable: hiking.VariableSnowLevel, Instant: hour(n), Value: 2000})
		if n > 0 {
			point.Values = append(point.Values, hiking.Value{Variable: hiking.VariablePrecipitation, Instant: hour(n), Value: 0})
		}
	}
	return point
}

func TestEvaluateEveryInstantOfEachMultiHourWindow(t *testing.T) {
	tests := []struct {
		name        string
		change      func(*hiking.PointForecast)
		wantWindows []hiking.Category
		wantAbsent  []hiking.ConditionAbsence
	}{
		{name: "unfavorable interior wind", change: func(p *hiking.PointForecast) {
			setValue(p, hiking.VariableWindSpeed, hour(2), 10)
		}, wantWindows: []hiking.Category{hiking.CategoryUnfavorable, hiking.CategoryUnfavorable}},
		{name: "absent interior temperature", change: func(p *hiking.PointForecast) {
			removeValue(p, hiking.VariableTemperature, hour(2))
		}, wantWindows: []hiking.Category{hiking.CategoryIncomplete, hiking.CategoryIncomplete},
			wantAbsent: []hiking.ConditionAbsence{{Indicator: hiking.IndicatorTemperature,
				Instant: hour(2), Cause: hiking.CauseMissing}}},
		{name: "rain in the second hour belongs only to the first window", change: func(p *hiking.PointForecast) {
			setValue(p, hiking.VariablePrecipitation, hour(1), 3)
		}, wantWindows: []hiking.Category{hiking.CategoryUnfavorable, hiking.CategoryFavorable}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			point := completeHours(4)
			test.change(&point)
			result := Evaluate(forecastOf(point), 3, ten)
			if len(result.Windows) != len(test.wantWindows) {
				t.Fatalf("windows = %d, want %d", len(result.Windows), len(test.wantWindows))
			}
			for i, window := range result.Windows {
				if window.Category != test.wantWindows[i] {
					t.Errorf("window %d category = %q, want %q", i, window.Category, test.wantWindows[i])
				}
				if got := indicator(window, hiking.IndicatorTemperature).Absences; !reflect.DeepEqual(got, test.wantAbsent) {
					t.Errorf("window %d temperature absences = %+v, want %+v", i, got, test.wantAbsent)
				}
			}
		})
	}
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
			wantOrder := []hiking.Indicator{hiking.IndicatorPrecipitation, hiking.IndicatorWind,
				hiking.IndicatorTemperature, hiking.IndicatorDaylight}
			var order []hiking.Indicator
			for _, result := range window.Indicators {
				order = append(order, result.Indicator)
			}
			if !reflect.DeepEqual(order, wantOrder) {
				t.Fatalf("indicator order = %v, want %v", order, wantOrder)
			}
			if got := indicator(window, test.wantCode).Category; got != test.wantCategory {
				t.Errorf("%s category = %q, want %q", test.wantCode, got, test.wantCategory)
			}
		})
	}
}
