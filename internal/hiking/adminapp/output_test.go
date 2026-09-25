package adminapp

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/DeJordev/saefora/internal/hiking"
)

func TestWriteResultExplainsWindowWithoutChangingCategory(t *testing.T) {
	start := time.Date(2026, 9, 25, 10, 0, 0, 0, time.UTC)
	end := start.Add(time.Hour)
	value, direction, altitude := 25.0, 210.0, 900.0
	result := hiking.Result{PolicyVersion: "hiking-v1", Model: "WRF", Grid: "1km", ModelRun: start.Add(-40 * time.Hour), RunAge: 40 * time.Hour,
		Warnings: []hiking.ResultWarning{{Code: hiking.WarningStaleRun, Age: 40 * time.Hour}},
		Points: []hiking.PointResult{{Order: 0, Reference: hiking.PointReference{TargetRevision: 7, Coordinate: hiking.Coordinate{Latitude: 42, Longitude: -8}}, Altitude: &altitude,
			EffectivePoints: []hiking.EffectivePoint{{Variable: hiking.VariableWindSpeed, Coordinate: hiking.Coordinate{Latitude: 42.1, Longitude: -8.1}}}}},
		Windows: []hiking.Window{{Start: start, End: end, Category: hiking.CategoryMixed,
			Indicators: []hiking.IndicatorResult{
				{Indicator: hiking.IndicatorPrecipitation, Category: hiking.CategoryFavorable},
				{Indicator: hiking.IndicatorWind, Category: hiking.CategoryMixed, Absences: []hiking.ConditionAbsence{{Indicator: hiking.IndicatorWind, PointOrder: 0, Instant: end, Cause: hiking.CauseSourceAbsent}}},
				{Indicator: hiking.IndicatorTemperature, Category: hiking.CategoryFavorable},
				{Indicator: hiking.IndicatorDaylight, Category: hiking.CategoryFavorable},
			},
			LimitingCondition: &hiking.ConditionObservation{Indicator: hiking.IndicatorWind, PointOrder: 0, Instant: start, Value: &value, WindDirection: &direction},
			SnowAbsences:      []hiking.ConditionAbsence{{Indicator: hiking.IndicatorSnowLevel, PointOrder: 0, Instant: end, Cause: hiking.CauseMissing}},
			Warnings:          []hiking.WindowWarning{{Code: hiking.WarningSnowLevelNearPoint, PointOrder: 0, Instant: start, LowestLevel: 1000}},
		}},
	}
	var output bytes.Buffer
	writeResult(&output, result)
	for _, expected := range []string{"policy=hiking-v1", "model=WRF", "grid=1km", "age=40h0m0s", "revision=7", "altitude=900 m", "effective_point:", "window: start=2026-09-25T10:00:00Z end=2026-09-25T11:00:00Z category=mixed", "precipitation=favorable,wind=mixed,temperature=favorable,daylight=favorable", "wind:point=1:instant=2026-09-25T10:00:00Z:value=25km/h:direction=210°", "cause=source_absent", "indicator=snow_level", "cause=missing", "code=stale_run", "code=snow_level_near_point", "lowest_level=1000 m"} {
		if !strings.Contains(output.String(), expected) {
			t.Errorf("missing %q in %s", expected, output.String())
		}
	}
}

func TestWriteResultKeepsPointAndWindowOrder(t *testing.T) {
	start := time.Date(2026, 9, 25, 10, 0, 0, 0, time.UTC)
	altitude := 500.0
	window := func(offset int, category hiking.Category) hiking.Window {
		begin := start.Add(time.Duration(offset) * time.Hour)
		return hiking.Window{Start: begin, End: begin.Add(time.Hour), Category: category}
	}
	result := hiking.Result{PolicyVersion: "hiking-v1", Model: "WRF", Grid: "1km", ModelRun: start.Add(-10 * time.Hour),
		Points: []hiking.PointResult{
			{Order: 0, Reference: hiking.PointReference{TargetRevision: 9}, Altitude: &altitude},
			{Order: 1, Reference: hiking.PointReference{TargetRevision: 4}},
		},
		Windows: []hiking.Window{window(0, hiking.CategoryMixed), window(1, hiking.CategoryUnfavorable), window(2, hiking.CategoryIncomplete)},
	}
	var output bytes.Buffer
	writeResult(&output, result)
	lines := strings.Split(strings.TrimSpace(output.String()), "\n")
	want := []string{
		"point: order=1 revision=9 requested=0,0 altitude=500 m",
		"point: order=2 revision=4 requested=0,0 altitude=-",
		"window: start=2026-09-25T10:00:00Z end=2026-09-25T11:00:00Z category=mixed",
		"window: start=2026-09-25T11:00:00Z end=2026-09-25T12:00:00Z category=unfavorable",
		"window: start=2026-09-25T12:00:00Z end=2026-09-25T13:00:00Z category=incomplete",
	}
	if len(lines) != len(want)+1 {
		t.Fatalf("got %d lines, want %d:\n%s", len(lines), len(want)+1, output.String())
	}
	for i, prefix := range want {
		if !strings.HasPrefix(lines[i+1], prefix) {
			t.Errorf("line %d = %q, want prefix %q", i+1, lines[i+1], prefix)
		}
	}
}

func TestWriteResultReportsEmptyReasonWithoutWindow(t *testing.T) {
	var output bytes.Buffer
	writeResult(&output, hiking.Result{EmptyReason: hiking.EmptyNoHorizon})
	if !strings.Contains(output.String(), "empty: no_horizon") || strings.Contains(output.String(), "window:") {
		t.Fatal(output.String())
	}
}

func TestWriteResultShowsCellCenterOnlyForCoordinate(t *testing.T) {
	var output bytes.Buffer
	writeResult(&output, hiking.Result{Points: []hiking.PointResult{{Reference: hiking.PointReference{
		Source: hiking.SourceCoordinate, Coordinate: hiking.Coordinate{Latitude: 42.701, Longitude: -8.701},
	}}}})
	if !strings.Contains(output.String(), "point: order=1 cell_center=42.701,-8.701 altitude=-") || strings.Contains(output.String(), "requested=") || strings.Contains(output.String(), "revision=") {
		t.Fatal(output.String())
	}
}
