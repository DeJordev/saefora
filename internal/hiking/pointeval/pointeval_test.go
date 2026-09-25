package pointeval

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/DeJordev/saefora/internal/forecast"
	"github.com/DeJordev/saefora/internal/forecast/pointquery"
	"github.com/DeJordev/saefora/internal/hiking"
)

type fakeQuery struct {
	result pointquery.Result
	err    error
	calls  int
}

func (f *fakeQuery) Query(context.Context, forecast.Point) (pointquery.Result, error) {
	f.calls++
	return f.result, f.err
}

func coordinateRequest() hiking.Request {
	return hiking.Request{Duration: 1, Points: []hiking.PointRequest{{
		Source: hiking.SourceCoordinate, Coordinate: hiking.Coordinate{Latitude: 42.7, Longitude: -8.7},
	}}}
}

func TestEvaluateTranslatesOnePointQueryWithoutInputCoordinate(t *testing.T) {
	now := time.Date(2026, 9, 25, 10, 0, 0, 0, time.UTC)
	center := forecast.Point{Latitude: 42.701, Longitude: -8.701}
	effective := forecast.Point{Latitude: 42.702, Longitude: -8.702}
	altitude := 600.0
	request := coordinateRequest()
	request.Points[0].Altitude = &altitude
	q := &fakeQuery{result: pointquery.Result{Model: "WRF", Grid: "1km", ModelRun: now.Add(-time.Hour), Center: center,
		Values: []forecast.NumericValue{
			{Variable: forecast.VariableAirTemperature, ValidInstant: now, Value: 12, EffectivePoint: effective},
			{Variable: forecast.VariableHourlyPrecipitation, ValidInstant: now.Add(time.Hour), Value: 0, EffectivePoint: effective},
			{Variable: forecast.VariableWindSpeed, ValidInstant: now, Value: 2, EffectivePoint: effective},
			{Variable: forecast.VariableAirTemperature, ValidInstant: now.Add(time.Hour), Value: 12, EffectivePoint: effective},
			{Variable: forecast.VariableWindSpeed, ValidInstant: now.Add(time.Hour), Value: 2, EffectivePoint: effective},
		},
		Absences:      []forecast.NumericAbsence{{SourceField: "snow_level", Cause: forecast.CauseSourceAbsent}},
		SolarDays:     []forecast.SolarDay{{Date: forecast.CivilDate{Year: 2026, Month: 9, Day: 25}, Sunrise: now.Add(-4 * time.Hour), Sunset: now.Add(8 * time.Hour)}},
		SolarAbsences: []forecast.SolarAbsence{{Date: forecast.CivilDate{Year: 2026, Month: 9, Day: 26}, Cause: forecast.CauseUnprocessed}},
	}}
	got, err := Evaluate(context.Background(), request, q, func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	assertTranslatedResult(t, got, q, center, effective, altitude)
}

func assertTranslatedResult(t *testing.T, got hiking.Result, q *fakeQuery, center, effective forecast.Point, altitude float64) {
	t.Helper()
	if q.calls != 1 || len(got.Points) != 1 || len(got.Windows) != 1 {
		t.Fatalf("calls=%d result=%+v", q.calls, got)
	}
	point := got.Points[0]
	if point.Reference.Source != hiking.SourceCoordinate || point.Reference.Coordinate != (hiking.Coordinate{Latitude: center.Latitude, Longitude: center.Longitude}) || point.Altitude == nil || *point.Altitude != altitude {
		t.Fatalf("point identity = %+v", point)
	}
	assertEffectivePoints(t, point, effective)
	if len(got.Windows[0].Indicators) != 4 || got.ModelRun != q.result.ModelRun {
		t.Fatalf("evaluation = %+v", got)
	}
}

func assertEffectivePoints(t *testing.T, point hiking.PointResult, effective forecast.Point) {
	t.Helper()
	if !reflect.DeepEqual(point.EffectivePoints, []hiking.EffectivePoint{
		{Variable: hiking.VariableTemperature, Coordinate: hiking.Coordinate{Latitude: effective.Latitude, Longitude: effective.Longitude}},
		{Variable: hiking.VariablePrecipitation, Coordinate: hiking.Coordinate{Latitude: effective.Latitude, Longitude: effective.Longitude}},
		{Variable: hiking.VariableWindSpeed, Coordinate: hiking.Coordinate{Latitude: effective.Latitude, Longitude: effective.Longitude}},
	}) {
		t.Fatalf("effective points = %+v", point.EffectivePoints)
	}
}

func TestEvaluateRejectsInvalidInputBeforeQuery(t *testing.T) {
	for _, change := range []func(*hiking.Request){
		func(r *hiking.Request) { r.Duration = 0 },
		func(r *hiking.Request) {
			r.Points[0].Source = hiking.SourceTargetRevision
			r.Points[0].TargetRevision = 1
		},
		func(r *hiking.Request) { r.Points[0].Coordinate.Latitude = 91 },
		func(r *hiking.Request) { altitude := 9001.0; r.Points[0].Altitude = &altitude },
	} {
		request := coordinateRequest()
		change(&request)
		q := &fakeQuery{}
		_, err := Evaluate(context.Background(), request, q, time.Now)
		var validation hiking.ValidationError
		if !errors.As(err, &validation) || q.calls != 0 {
			t.Fatalf("error=%v calls=%d", err, q.calls)
		}
	}
}

func TestEvaluateAcceptsValueBearingOutcomes(t *testing.T) {
	now := time.Date(2026, 9, 25, 10, 0, 0, 0, time.UTC)
	for _, outcome := range []pointquery.Outcome{pointquery.OutcomeCacheHit, pointquery.OutcomeCacheFilled, pointquery.OutcomeUncachedNoRun, pointquery.OutcomeUncachedStaleRun, pointquery.OutcomeUncachedSolarFail} {
		q := &fakeQuery{result: pointquery.Result{Model: "WRF", Grid: "1km", ModelRun: now, Summary: pointquery.Summary{Outcome: outcome}, Values: []forecast.NumericValue{{Variable: forecast.VariableAirTemperature, ValidInstant: now, Value: 12}}}}
		got, err := Evaluate(context.Background(), coordinateRequest(), q, func() time.Time { return now })
		if err != nil || got.EmptyReason != hiking.EmptyHorizonShorterThanDuration || q.calls != 1 {
			t.Fatalf("outcome=%s result=%+v error=%v", outcome, got, err)
		}
	}
}

func TestEvaluateMapsNoValuesAndQueryErrors(t *testing.T) {
	now := time.Date(2026, 9, 25, 10, 0, 0, 0, time.UTC)
	q := &fakeQuery{}
	for _, outcome := range []pointquery.Outcome{pointquery.OutcomeCacheHit, pointquery.OutcomeCacheFilled, pointquery.OutcomeUncachedNoRun, pointquery.OutcomeUncachedStaleRun, pointquery.OutcomeUncachedSolarFail} {
		q.result = pointquery.Result{Model: "WRF", Grid: "1km", ModelRun: now, Summary: pointquery.Summary{Outcome: outcome}, Absences: []forecast.NumericAbsence{{Cause: forecast.CauseTargetError}}}
		_, err := Evaluate(context.Background(), coordinateRequest(), q, func() time.Time { return now })
		var known *Error
		if !errors.As(err, &known) || known.Code != CodeNoUsableRun {
			t.Fatalf("outcome=%s no values error=%v", outcome, err)
		}
	}
	q.err = errors.Join(forecast.ErrInvalidPoint, errors.New("42.7,-8.7 secret"))
	_, err := Evaluate(context.Background(), coordinateRequest(), q, func() time.Time { return now })
	var validation hiking.ValidationError
	if !errors.As(err, &validation) || strings.Contains(err.Error(), "42.7") {
		t.Fatalf("invalid point error = %v", err)
	}
	q.err = errors.New("provider secret 42.7,-8.7")
	_, err = Evaluate(context.Background(), coordinateRequest(), q, func() time.Time { return now })
	if !errors.Is(err, q.err) || strings.Contains(err.Error(), "42.7") {
		t.Fatalf("operational error = %v", err)
	}
}
