package targeteval

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/DeJordev/saefora/internal/forecast"
	"github.com/DeJordev/saefora/internal/forecast/reads"
	"github.com/DeJordev/saefora/internal/hiking"
)

func TestTranslateKeepsCallerOrderAndSupportedForecastData(t *testing.T) {
	instant := time.Date(2026, 9, 25, 11, 0, 0, 0, time.UTC)
	run := instant.Add(-11 * time.Hour)
	registered := forecast.Point{Longitude: -8.7, Latitude: 42.4}
	effective := forecast.Point{Longitude: -8.6, Latitude: 42.5}
	date := forecast.CivilDate{Year: 2026, Month: 9, Day: 25}
	altitude := 900.0
	request := hiking.Request{Duration: 1, Points: []hiking.PointRequest{
		{Source: hiking.SourceTargetRevision, TargetRevision: 9, Altitude: &altitude},
		{Source: hiking.SourceTargetRevision, TargetRevision: 2},
	}}
	variables := []forecast.CanonicalVariable{
		forecast.VariableAirTemperature, forecast.VariableHourlyPrecipitation,
		forecast.VariableWindSpeed, forecast.VariableWindDirection, forecast.VariableSnowLevel,
		forecast.VariableCloudCover,
	}
	values := make([]forecast.NumericValue, 0, len(variables))
	for i, variable := range variables {
		values = append(values, forecast.NumericValue{Variable: variable, ValidInstant: instant,
			Value: float64(i + 1), EffectivePoint: effective})
	}
	values = append(values, forecast.NumericValue{Variable: forecast.VariableAirTemperature,
		ValidInstant: instant.Add(time.Hour), Value: 11,
		EffectivePoint: forecast.Point{Longitude: -8.4, Latitude: 42.6}})
	snapshot := reads.Snapshot{Model: "WRF", Grid: "1km", ModelRun: run, Series: []reads.Series{
		{TargetRevision: 2, Model: "WRF", Grid: "1km", ModelRun: run,
			RequestedPoint: forecast.Point{Longitude: -7, Latitude: 43}},
		{TargetRevision: 9, Model: "WRF", Grid: "1km", ModelRun: run,
			RequestedPoint: registered, Values: values,
			SkyConditions: []forecast.SkyCondition{{Code: "clear"}},
			Absences: []forecast.NumericAbsence{
				{SourceField: "wind", ValidInstant: instant, Cause: forecast.CauseSourceAbsent},
				{SourceField: "temperature", Cause: forecast.CauseNormalizationRejected},
				{SourceField: "precipitation_amount", ValidInstant: instant, Cause: forecast.CauseUnprocessed},
				{SourceField: "snow_level", Cause: forecast.CauseSourceAbsent},
				{SourceField: "", Cause: forecast.CauseTargetError},
				{SourceField: "cloud_cover", Cause: forecast.CauseSourceAbsent},
			},
			SolarDays: []forecast.SolarDay{{Date: date, Sunrise: instant.Add(-5 * time.Hour), Sunset: instant.Add(7 * time.Hour)}},
			SolarAbsences: []forecast.SolarAbsence{{Date: date, Cause: forecast.CauseSourceAbsent},
				{Cause: forecast.CauseTargetError}},
		},
	}}

	got, err := translate(snapshot, request)
	if err != nil {
		t.Fatal(err)
	}
	want := hiking.Forecast{Model: "WRF", Grid: "1km", ModelRun: run, Points: []hiking.PointForecast{
		{Reference: hiking.PointReference{Source: hiking.SourceTargetRevision, TargetRevision: 9,
			Coordinate: hiking.Coordinate{Latitude: 42.4, Longitude: -8.7}}, Altitude: &altitude,
			EffectivePoints: []hiking.EffectivePoint{
				{Variable: hiking.VariableTemperature, Coordinate: hiking.Coordinate{Latitude: 42.5, Longitude: -8.6}},
				{Variable: hiking.VariablePrecipitation, Coordinate: hiking.Coordinate{Latitude: 42.5, Longitude: -8.6}},
				{Variable: hiking.VariableWindSpeed, Coordinate: hiking.Coordinate{Latitude: 42.5, Longitude: -8.6}},
				{Variable: hiking.VariableWindDirection, Coordinate: hiking.Coordinate{Latitude: 42.5, Longitude: -8.6}},
				{Variable: hiking.VariableSnowLevel, Coordinate: hiking.Coordinate{Latitude: 42.5, Longitude: -8.6}},
				{Variable: hiking.VariableTemperature, Coordinate: hiking.Coordinate{Latitude: 42.6, Longitude: -8.4}},
			},
			Values: []hiking.Value{
				{Variable: hiking.VariableTemperature, Instant: instant, Value: 1},
				{Variable: hiking.VariablePrecipitation, Instant: instant, Value: 2},
				{Variable: hiking.VariableWindSpeed, Instant: instant, Value: 3},
				{Variable: hiking.VariableWindDirection, Instant: instant, Value: 4},
				{Variable: hiking.VariableSnowLevel, Instant: instant, Value: 5},
				{Variable: hiking.VariableTemperature, Instant: instant.Add(time.Hour), Value: 11},
			},
			Absences: []hiking.Absence{
				{Scope: hiking.ScopeInstant, Variable: hiking.VariableWindSpeed, Instant: instant, Cause: hiking.CauseSourceAbsent},
				{Scope: hiking.ScopeInstant, Variable: hiking.VariableWindDirection, Instant: instant, Cause: hiking.CauseSourceAbsent},
				{Scope: hiking.ScopeVariable, Variable: hiking.VariableTemperature, Cause: hiking.CauseNormalizationRejected},
				{Scope: hiking.ScopeInstant, Variable: hiking.VariablePrecipitation, Instant: instant, Cause: hiking.CauseUnprocessed},
				{Scope: hiking.ScopeVariable, Variable: hiking.VariableSnowLevel, Cause: hiking.CauseSourceAbsent},
				{Scope: hiking.ScopePoint, Cause: hiking.CauseTargetError},
			},
			SolarDays: []hiking.SolarDay{{Date: hiking.CivilDate{Year: 2026, Month: 9, Day: 25},
				Sunrise: instant.Add(-5 * time.Hour), Sunset: instant.Add(7 * time.Hour)}},
			SolarAbsences: []hiking.SolarAbsence{
				{Scope: hiking.SolarScopeDay, Date: hiking.CivilDate{Year: 2026, Month: 9, Day: 25}, Cause: hiking.CauseSourceAbsent},
				{Scope: hiking.SolarScopeAll, Cause: hiking.CauseTargetError},
			},
		},
		{Reference: hiking.PointReference{Source: hiking.SourceTargetRevision, TargetRevision: 2,
			Coordinate: hiking.Coordinate{Latitude: 43, Longitude: -7}}},
	}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("translated forecast differs:\n got: %+v\nwant: %+v", got, want)
	}
}

func TestEvaluateCoverageExplainsGapsWithoutDiscardingValues(t *testing.T) {
	now := time.Date(2026, 9, 25, 10, 0, 0, 0, time.UTC)
	date := forecast.CivilDate{Year: 2026, Month: 9, Day: 25}
	for _, test := range []struct {
		name            string
		coverage        reads.Coverage
		rain            float64
		wantCategory    hiking.Category
		wantWindCause   hiking.AbsenceCause
		wantSolarCauses []hiking.AbsenceCause
	}{
		{"attempt failed with specific wind gap", reads.CoverageAttemptFailed, 0, hiking.CategoryIncomplete, hiking.CauseSourceAbsent, nil},
		{"not attempted with known heavy rain", reads.CoverageNotAttempted, 3, hiking.CategoryUnfavorable, hiking.CauseNotAttempted, []hiking.AbsenceCause{hiking.CauseSourceAbsent}},
	} {
		t.Run(test.name, func(t *testing.T) {
			series := reads.Series{TargetRevision: 4, Model: "WRF", Grid: "1km", ModelRun: now.Add(-12 * time.Hour),
				Coverage: test.coverage,
				Values: []forecast.NumericValue{
					{Variable: forecast.VariableAirTemperature, ValidInstant: now, Value: 12},
					{Variable: forecast.VariableAirTemperature, ValidInstant: now.Add(time.Hour), Value: 12},
					{Variable: forecast.VariableWindSpeed, ValidInstant: now, Value: 2},
					{Variable: forecast.VariableHourlyPrecipitation, ValidInstant: now.Add(time.Hour), Value: test.rain},
					{Variable: forecast.VariableSnowLevel, ValidInstant: now, Value: 1500},
				},
			}
			if test.coverage == reads.CoverageAttemptFailed {
				series.Absences = []forecast.NumericAbsence{{SourceField: "wind", ValidInstant: now.Add(time.Hour), Cause: forecast.CauseSourceAbsent}}
				series.SolarDays = []forecast.SolarDay{{Date: date, Sunrise: now.Add(-4 * time.Hour), Sunset: now.Add(8 * time.Hour)}}
			} else {
				series.SolarAbsences = []forecast.SolarAbsence{{Date: date, Cause: forecast.CauseSourceAbsent}}
			}
			reader := &fakeReader{snapshot: reads.Snapshot{Model: "WRF", Grid: "1km", ModelRun: series.ModelRun, Series: []reads.Series{series}}}
			request := hiking.Request{Duration: 1, Points: []hiking.PointRequest{{Source: hiking.SourceTargetRevision, TargetRevision: 4}}}
			result, err := Evaluate(context.Background(), request, reader, func() time.Time { return now })
			if err != nil {
				t.Fatal(err)
			}
			if len(result.Windows) != 1 || result.Windows[0].Category != test.wantCategory {
				t.Fatalf("windows = %+v", result.Windows)
			}
			window := result.Windows[0]
			if got := window.Indicators[1].Absences[0].Cause; got != test.wantWindCause {
				t.Errorf("wind gap cause = %q, want %q", got, test.wantWindCause)
			}
			if got := window.SnowAbsences[0].Cause; got != hiking.AbsenceCause(test.coverage) {
				t.Errorf("snow gap cause = %q", got)
			}
			var solarCauses []hiking.AbsenceCause
			for _, absence := range window.Indicators[3].Absences {
				solarCauses = append(solarCauses, absence.Cause)
			}
			if !reflect.DeepEqual(solarCauses, test.wantSolarCauses) {
				t.Errorf("solar gap causes = %v, want %v", solarCauses, test.wantSolarCauses)
			}
		})
	}
}
