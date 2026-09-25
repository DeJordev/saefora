package pointeval

import (
	"reflect"
	"testing"
	"time"

	"github.com/DeJordev/saefora/internal/forecast"
	"github.com/DeJordev/saefora/internal/forecast/pointquery"
	"github.com/DeJordev/saefora/internal/hiking"
)

func TestTranslatePreservesPointQueryForecastAndAbsences(t *testing.T) {
	instant := time.Date(2026, 9, 25, 11, 0, 0, 0, time.UTC)
	date := forecast.CivilDate{Year: 2026, Month: 9, Day: 25}
	center := forecast.Point{Latitude: 42.701, Longitude: -8.701}
	request := coordinateRequest().Points[0]
	result := pointquery.Result{Model: "WRF", Grid: "1km", ModelRun: instant.Add(-11 * time.Hour), Center: center,
		Values: []forecast.NumericValue{
			{Variable: forecast.VariableWindDirection, ValidInstant: instant, Value: 210, EffectivePoint: center},
			{Variable: forecast.VariableCloudCover, ValidInstant: instant, Value: 20, EffectivePoint: center},
		},
		Absences: []forecast.NumericAbsence{
			{SourceField: "wind", ValidInstant: instant, Cause: forecast.CauseSourceAbsent},
			{SourceField: "temperature", Cause: forecast.CauseNormalizationRejected},
			{Cause: forecast.CauseTargetError},
			{SourceField: "cloud_cover", Cause: forecast.CauseSourceAbsent},
		},
		SolarDays:     []forecast.SolarDay{{Date: date, Sunrise: instant.Add(-4 * time.Hour), Sunset: instant.Add(8 * time.Hour)}},
		SolarAbsences: []forecast.SolarAbsence{{Date: date, Cause: forecast.CauseUnprocessed}, {Cause: forecast.CauseTargetError}},
	}
	got := translate(result, request)
	if got.Model != result.Model || got.Grid != result.Grid || got.ModelRun != result.ModelRun || len(got.Points) != 1 {
		t.Fatalf("forecast identity = %+v", got)
	}
	point := got.Points[0]
	if point.Reference != (hiking.PointReference{Source: hiking.SourceCoordinate, Coordinate: hiking.Coordinate{Latitude: center.Latitude, Longitude: center.Longitude}}) {
		t.Fatalf("point reference = %+v", point.Reference)
	}
	if !reflect.DeepEqual(point.Values, []hiking.Value{{Variable: hiking.VariableWindDirection, Instant: instant, Value: 210}}) {
		t.Fatalf("values = %+v", point.Values)
	}
	if !reflect.DeepEqual(point.Absences, []hiking.Absence{
		{Scope: hiking.ScopeInstant, Variable: hiking.VariableWindSpeed, Instant: instant, Cause: hiking.CauseSourceAbsent},
		{Scope: hiking.ScopeInstant, Variable: hiking.VariableWindDirection, Instant: instant, Cause: hiking.CauseSourceAbsent},
		{Scope: hiking.ScopeVariable, Variable: hiking.VariableTemperature, Cause: hiking.CauseNormalizationRejected},
		{Scope: hiking.ScopePoint, Cause: hiking.CauseTargetError},
	}) {
		t.Fatalf("absences = %+v", point.Absences)
	}
	if !reflect.DeepEqual(point.SolarDays, []hiking.SolarDay{{Date: hiking.CivilDate{Year: 2026, Month: 9, Day: 25}, Sunrise: instant.Add(-4 * time.Hour), Sunset: instant.Add(8 * time.Hour)}}) {
		t.Fatalf("solar days = %+v", point.SolarDays)
	}
	if !reflect.DeepEqual(point.SolarAbsences, []hiking.SolarAbsence{
		{Scope: hiking.SolarScopeDay, Date: hiking.CivilDate{Year: 2026, Month: 9, Day: 25}, Cause: hiking.CauseUnprocessed},
		{Scope: hiking.SolarScopeAll, Cause: hiking.CauseTargetError},
	}) {
		t.Fatalf("solar absences = %+v", point.SolarAbsences)
	}
}
