package windows

import (
	"reflect"
	"testing"
	"time"

	"github.com/DeJordev/saefora/internal/hiking"
)

func TestSnowReadingsAndWarningBoundary(t *testing.T) {
	tests := []struct {
		name     string
		level    float64
		altitude *float64
		warn     bool
	}{
		{"exact margin", 1200, floatPtr(1000), false},
		{"just below margin", 1199.9, floatPtr(1000), true},
		{"just above margin", 1200.1, floatPtr(1000), false},
		{"no altitude", 100, nil, false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			point := completePoint(1)
			point.Altitude = test.altitude
			setValue(&point, hiking.VariableSnowLevel, hour(0), test.level)
			result := singleWindow(t, point)
			want := []hiking.SnowReading{{PointOrder: 0, Instant: hour(0), Level: test.level},
				{PointOrder: 0, Instant: hour(1), Level: 2000}}
			if !reflect.DeepEqual(result.SnowReadings, want) {
				t.Fatalf("readings = %+v, want %+v", result.SnowReadings, want)
			}
			if got := len(result.Warnings); got != boolCount(test.warn) {
				t.Fatalf("warnings = %+v, want count %d", result.Warnings, boolCount(test.warn))
			}
			if test.warn && (result.Warnings[0].Code != hiking.WarningSnowLevelNearPoint ||
				result.Warnings[0].PointOrder != 0 || !result.Warnings[0].Instant.Equal(hour(0)) ||
				result.Warnings[0].LowestLevel != test.level) {
				t.Fatalf("warning = %+v", result.Warnings[0])
			}
		})
	}
}

func TestSnowWarningSelectsPointThenInstantAndLowestQualifyingLevel(t *testing.T) {
	first := completePoint(1)
	first.Altitude = floatPtr(1000)
	setValue(&first, hiking.VariableSnowLevel, hour(0), 1190)
	setValue(&first, hiking.VariableSnowLevel, hour(1), 1180)
	second := completePoint(2)
	second.Altitude = floatPtr(2000)
	setValue(&second, hiking.VariableSnowLevel, hour(0), 2100)
	setValue(&second, hiking.VariableSnowLevel, hour(1), 900)
	third := completePoint(3)
	third.Altitude = floatPtr(-500)
	setValue(&third, hiking.VariableSnowLevel, hour(0), 100) // Lower, but not qualifying.
	window := singleWindow(t, first, second, third)
	if len(window.Warnings) != 1 || window.Warnings[0].PointOrder != 0 ||
		!window.Warnings[0].Instant.Equal(hour(0)) || window.Warnings[0].LowestLevel != 900 {
		t.Fatalf("warnings = %+v", window.Warnings)
	}
	if len(window.SnowReadings) != 6 {
		t.Fatalf("readings = %+v", window.SnowReadings)
	}
}

func TestSnowWarningIgnoresLevelsOfPointsWithoutAltitude(t *testing.T) {
	qualifying := completePoint(1)
	qualifying.Altitude = floatPtr(1000)
	setValue(&qualifying, hiking.VariableSnowLevel, hour(1), 1100)
	withoutAltitude := completePoint(2)
	setValue(&withoutAltitude, hiking.VariableSnowLevel, hour(0), 100)
	window := singleWindow(t, qualifying, withoutAltitude)
	if len(window.Warnings) != 1 || window.Warnings[0].PointOrder != 0 ||
		!window.Warnings[0].Instant.Equal(hour(1)) || window.Warnings[0].LowestLevel != 1100 {
		t.Fatalf("warnings = %+v", window.Warnings)
	}
}

func TestSnowAbsenceAndWarningDoNotChangeEvaluation(t *testing.T) {
	base := completePoint(1)
	base.Altitude = floatPtr(1000)
	before := singleWindow(t, base)
	setValue(&base, hiking.VariableSnowLevel, hour(0), 1100)
	removeValue(&base, hiking.VariableSnowLevel, hour(1))
	after := singleWindow(t, base)
	if len(after.Warnings) != 1 || len(after.SnowAbsences) != 1 ||
		!reflect.DeepEqual(after.Indicators, before.Indicators) ||
		after.Category != before.Category || !reflect.DeepEqual(after.LimitingCondition, before.LimitingCondition) {
		t.Fatalf("before = %+v, after = %+v", before, after)
	}
}

func TestSnowAbsenceAloneCreatesNoWarning(t *testing.T) {
	complete := completePoint(1)
	complete.Altitude = floatPtr(1000)
	before := singleWindow(t, complete)
	missing := completePoint(1)
	missing.Altitude = floatPtr(1000)
	removeValue(&missing, hiking.VariableSnowLevel, hour(1))
	after := singleWindow(t, missing)
	wantAbsences := []hiking.ConditionAbsence{{
		Indicator: hiking.IndicatorSnowLevel, PointOrder: 0, Instant: hour(1), Cause: hiking.CauseMissing,
	}}
	if len(after.Warnings) != 0 || !reflect.DeepEqual(after.SnowAbsences, wantAbsences) {
		t.Fatalf("warnings = %+v, snow absences = %+v", after.Warnings, after.SnowAbsences)
	}
	if after.Category != before.Category || !reflect.DeepEqual(after.Indicators, before.Indicators) ||
		!reflect.DeepEqual(after.LimitingCondition, before.LimitingCondition) {
		t.Fatalf("before = %+v, after = %+v", before, after)
	}
}

func TestSnowWarningsBelongToTheirWindow(t *testing.T) {
	point := completeHours(2)
	point.Altitude = floatPtr(1000)
	setValue(&point, hiking.VariableSnowLevel, hour(0), 1100)
	result := Evaluate(forecastOf(point), 1, ten)
	if len(result.Windows) != 2 || len(result.Windows[0].Warnings) != 1 ||
		len(result.Windows[1].Warnings) != 0 {
		t.Fatalf("windows = %+v", result.Windows)
	}
}

func TestStaleRunThresholdAndEmptyResult(t *testing.T) {
	tests := []struct {
		name        string
		age         time.Duration
		withWindow  bool
		wantWarning bool
	}{
		{"exactly 36 hours", 36 * time.Hour, true, false},
		{"36 hours and one minute", 36*time.Hour + time.Minute, true, true},
		{"old run without windows", 37 * time.Hour, false, true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			forecast := forecastOf(completePoint(1))
			if !test.withWindow {
				forecast.Points = nil
			}
			forecast.ModelRun = ten.Add(-test.age)
			result := Evaluate(forecast, 1, ten)
			if result.RunAge != test.age || len(result.Warnings) != boolCount(test.wantWarning) {
				t.Fatalf("age = %v, warnings = %+v", result.RunAge, result.Warnings)
			}
			if test.wantWarning && (result.Warnings[0].Code != hiking.WarningStaleRun || result.Warnings[0].Age != test.age) {
				t.Fatalf("warning = %+v", result.Warnings[0])
			}
		})
	}
}

func TestStaleWarningDoesNotChangeWindows(t *testing.T) {
	forecast := forecastOf(completeHours(2))
	current := Evaluate(forecast, 1, ten)
	forecast.ModelRun = ten.Add(-37 * time.Hour)
	stale := Evaluate(forecast, 1, ten)
	if len(stale.Warnings) != 1 || !reflect.DeepEqual(stale.Windows, current.Windows) || stale.EmptyReason != current.EmptyReason {
		t.Fatalf("current = %+v, stale = %+v", current, stale)
	}
}

func boolCount(value bool) int {
	if value {
		return 1
	}
	return 0
}
