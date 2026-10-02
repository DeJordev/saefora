package targeteval

import (
	"context"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/DeJordev/saefora/internal/forecast"
	"github.com/DeJordev/saefora/internal/forecast/reads"
	"github.com/DeJordev/saefora/internal/hiking"
)

func TestUniqueTargetIDsKeepFirstOccurrenceOrder(t *testing.T) {
	for _, test := range []struct {
		name   string
		points []hiking.TargetRevisionID
		want   []forecast.TargetRevisionID
	}{
		{"distinct", []hiking.TargetRevisionID{5, 3, 1}, []forecast.TargetRevisionID{5, 3, 1}},
		{"repeated later", []hiking.TargetRevisionID{9, 2, 9}, []forecast.TargetRevisionID{9, 2}},
		{"all shared", []hiking.TargetRevisionID{7, 7, 7, 7, 7}, []forecast.TargetRevisionID{7}},
		{"interleaved", []hiking.TargetRevisionID{4, 1, 4, 2, 1}, []forecast.TargetRevisionID{4, 1, 2}},
	} {
		t.Run(test.name, func(t *testing.T) {
			points := make([]hiking.PointRequest, 0, len(test.points))
			for _, id := range test.points {
				points = append(points, targetPoint(id))
			}
			if got := uniqueTargetIDs(points); !reflect.DeepEqual(got, test.want) {
				t.Errorf("unique IDs = %v, want %v", got, test.want)
			}
		})
	}
}

func TestTranslateExpandsSharedSeriesIntoOriginalPointOrder(t *testing.T) {
	instant := time.Date(2026, 9, 25, 11, 0, 0, 0, time.UTC)
	run := instant.Add(-11 * time.Hour)
	low, high := 400.0, 1500.0
	shared := reads.Series{TargetRevision: 9, Model: "WRF", Grid: "1km", ModelRun: run,
		RequestedPoint: forecast.Point{Longitude: -8.7, Latitude: 42.4},
		Values: []forecast.NumericValue{{Variable: forecast.VariableSnowLevel, ValidInstant: instant, Value: 1000,
			EffectivePoint: forecast.Point{Longitude: -8.6, Latitude: 42.5}}},
		Absences: []forecast.NumericAbsence{{SourceField: "wind", ValidInstant: instant, Cause: forecast.CauseSourceAbsent}},
	}
	other := reads.Series{TargetRevision: 2, Model: "WRF", Grid: "1km", ModelRun: run,
		RequestedPoint: forecast.Point{Longitude: -7, Latitude: 43}}
	snapshot := reads.Snapshot{Model: "WRF", Grid: "1km", ModelRun: run, Series: []reads.Series{other, shared}}
	request := hiking.Request{Duration: 1, Points: []hiking.PointRequest{
		{Source: hiking.SourceTargetRevision, TargetRevision: 9, Altitude: &low},
		targetPoint(2),
		{Source: hiking.SourceTargetRevision, TargetRevision: 9, Altitude: &high},
		targetPoint(9),
	}}

	got, err := translate(snapshot, request)
	if err != nil {
		t.Fatal(err)
	}
	first, second := got.Points[0], got.Points[1]
	if first.Reference.TargetRevision != 9 || first.Altitude != &low || len(first.Values) != 1 || len(first.Absences) != 2 {
		t.Fatalf("first point = %+v", first)
	}
	if second.Reference.TargetRevision != 2 || second.Altitude != nil || len(second.Absences) != 0 {
		t.Fatalf("second point = %+v", second)
	}
	third, fourth := first, first
	third.Altitude, fourth.Altitude = &high, nil
	if want := []hiking.PointForecast{first, second, third, fourth}; !reflect.DeepEqual(got.Points, want) {
		t.Errorf("points = %+v, want %+v", got.Points, want)
	}
}

func TestTranslateRejectsInconsistentSnapshotForSharedTargets(t *testing.T) {
	run := time.Date(2026, 9, 25, 0, 0, 0, 0, time.UTC)
	series := func(id forecast.TargetRevisionID) reads.Series {
		return reads.Series{TargetRevision: id, Model: "WRF", Grid: "1km", ModelRun: run}
	}
	request := hiking.Request{Duration: 1, Points: []hiking.PointRequest{targetPoint(9), targetPoint(2), targetPoint(9)}}
	for _, test := range []struct {
		name   string
		series []reads.Series
	}{
		{"series per point", []reads.Series{series(9), series(2), series(9)}},
		{"missing target", []reads.Series{series(9)}},
		{"missing target with padding", []reads.Series{series(9), series(9)}},
		{"unexpected target", []reads.Series{series(9), series(3)}},
		{"different series run", []reads.Series{series(9), {TargetRevision: 2, Model: "WRF", Grid: "1km", ModelRun: run.Add(-time.Hour)}}},
	} {
		t.Run(test.name, func(t *testing.T) {
			snapshot := reads.Snapshot{Model: "WRF", Grid: "1km", ModelRun: run, Series: test.series}
			got, err := translate(snapshot, request)
			if err == nil || !strings.Contains(err.Error(), "snapshot") {
				t.Fatalf("error = %v, want snapshot error", err)
			}
			if len(got.Points) != 0 {
				t.Errorf("partial result = %+v", got)
			}
		})
	}
}

func sharedTargetSeries(id forecast.TargetRevisionID, now time.Time, temperature, snowLevel float64) reads.Series {
	run := now.Add(-10 * time.Hour)
	values := make([]forecast.NumericValue, 0, 7)
	for _, instant := range []time.Time{now, now.Add(time.Hour)} {
		values = append(values,
			forecast.NumericValue{Variable: forecast.VariableAirTemperature, ValidInstant: instant, Value: temperature},
			forecast.NumericValue{Variable: forecast.VariableWindSpeed, ValidInstant: instant, Value: 2},
			forecast.NumericValue{Variable: forecast.VariableSnowLevel, ValidInstant: instant, Value: snowLevel})
	}
	values = append(values, forecast.NumericValue{Variable: forecast.VariableHourlyPrecipitation, ValidInstant: now.Add(time.Hour), Value: 0})
	return reads.Series{TargetRevision: id, Model: "WRF", Grid: "1km", ModelRun: run, Values: values,
		SolarDays: []forecast.SolarDay{{Date: forecast.CivilDate{Year: now.Year(), Month: now.Month(), Day: now.Day()},
			Sunrise: now.Add(-4 * time.Hour), Sunset: now.Add(8 * time.Hour)}}}
}

func TestEvaluateSharedTargetsReadOnceAndKeepPointEvidence(t *testing.T) {
	now := time.Date(2026, 9, 25, 10, 0, 0, 0, time.UTC)
	low, high := 500.0, 1500.0
	reader := &fakeReader{snapshot: reads.Snapshot{Model: "WRF", Grid: "1km", ModelRun: now.Add(-10 * time.Hour),
		Series: []reads.Series{sharedTargetSeries(2, now, 12, 3000), sharedTargetSeries(9, now, 30, 1000)}}}
	request := hiking.Request{Duration: 1, Points: []hiking.PointRequest{
		{Source: hiking.SourceTargetRevision, TargetRevision: 9, Altitude: &low},
		targetPoint(2),
		{Source: hiking.SourceTargetRevision, TargetRevision: 9, Altitude: &high},
	}}

	result, err := Evaluate(context.Background(), request, reader, func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	if want := []forecast.TargetRevisionID{9, 2}; !reflect.DeepEqual(reader.ids, want) || reader.calls != 1 {
		t.Fatalf("read IDs = %v, calls = %d, want %v once", reader.ids, reader.calls, want)
	}
	type pointIdentity struct {
		order    int
		id       hiking.TargetRevisionID
		altitude *float64
	}
	var gotPoints []pointIdentity
	for _, point := range result.Points {
		gotPoints = append(gotPoints, pointIdentity{point.Order, point.Reference.TargetRevision, point.Altitude})
	}
	if want := []pointIdentity{{0, 9, &low}, {1, 2, nil}, {2, 9, &high}}; !reflect.DeepEqual(gotPoints, want) {
		t.Fatalf("points = %+v, want %+v", gotPoints, want)
	}
	window := result.Windows[0]
	if limit := window.LimitingCondition; limit == nil || limit.Indicator != hiking.IndicatorTemperature || limit.PointOrder != 0 {
		t.Errorf("limiting condition = %+v, want temperature at point 0", limit)
	}
	wantWarning := []hiking.WindowWarning{{Code: hiking.WarningSnowLevelNearPoint, PointOrder: 2, Instant: now, LowestLevel: 1000}}
	if !reflect.DeepEqual(window.Warnings, wantWarning) {
		t.Errorf("warnings = %+v, want %+v", window.Warnings, wantWarning)
	}
}

func TestEvaluateFivePointsSharingOneTargetReportEveryAbsence(t *testing.T) {
	now := time.Date(2026, 9, 25, 10, 0, 0, 0, time.UTC)
	series := sharedTargetSeries(7, now, 12, 3000)
	series.Absences = []forecast.NumericAbsence{{SourceField: "temperature", ValidInstant: now.Add(2 * time.Hour), Cause: forecast.CauseSourceAbsent}}
	series.Values = append(series.Values,
		forecast.NumericValue{Variable: forecast.VariableWindSpeed, ValidInstant: now.Add(2 * time.Hour), Value: 2},
		forecast.NumericValue{Variable: forecast.VariableHourlyPrecipitation, ValidInstant: now.Add(2 * time.Hour), Value: 0})
	reader := &fakeReader{snapshot: reads.Snapshot{Model: "WRF", Grid: "1km", ModelRun: series.ModelRun, Series: []reads.Series{series}}}
	request := hiking.Request{Duration: 2, Points: []hiking.PointRequest{targetPoint(7), targetPoint(7), targetPoint(7), targetPoint(7), targetPoint(7)}}

	result, err := Evaluate(context.Background(), request, reader, func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Points) != 5 || !reflect.DeepEqual(reader.ids, []forecast.TargetRevisionID{7}) {
		t.Fatalf("points = %d, read IDs = %v", len(result.Points), reader.ids)
	}
	temperature := result.Windows[0].Indicators[2]
	var want []hiking.ConditionAbsence
	for order := range 5 {
		want = append(want, hiking.ConditionAbsence{Indicator: hiking.IndicatorTemperature, PointOrder: order,
			Instant: now.Add(2 * time.Hour), Cause: hiking.AbsenceCause(forecast.CauseSourceAbsent)})
	}
	if temperature.Category != hiking.CategoryIncomplete || !reflect.DeepEqual(temperature.Absences, want) {
		t.Errorf("temperature = %+v, want incomplete with absences %+v", temperature, want)
	}
}

func TestEvaluateRejectsDuplicateSeriesForSharedTargetsWithoutResult(t *testing.T) {
	now := time.Date(2026, 9, 25, 10, 0, 0, 0, time.UTC)
	series := sharedTargetSeries(9, now, 12, 3000)
	reader := &fakeReader{snapshot: reads.Snapshot{Model: "WRF", Grid: "1km", ModelRun: series.ModelRun,
		Series: []reads.Series{series, series}}}
	request := hiking.Request{Duration: 1, Points: []hiking.PointRequest{targetPoint(9), targetPoint(2), targetPoint(9)}}

	result, err := Evaluate(context.Background(), request, reader, func() time.Time { t.Fatal("clock was read"); return now })
	if err == nil || !strings.Contains(err.Error(), "snapshot") || len(result.Points) != 0 {
		t.Fatalf("result = %+v, error = %v, want snapshot error without result", result, err)
	}
}
