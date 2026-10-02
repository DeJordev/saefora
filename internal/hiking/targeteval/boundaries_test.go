package targeteval

import (
	"context"
	"errors"
	"fmt"
	"math"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/DeJordev/saefora/internal/forecast"
	"github.com/DeJordev/saefora/internal/forecast/reads"
	"github.com/DeJordev/saefora/internal/hiking"
)

func targetPoint(id hiking.TargetRevisionID) hiking.PointRequest {
	return hiking.PointRequest{Source: hiking.SourceTargetRevision, TargetRevision: id}
}

func TestEvaluateValidatesBeforeReadingOrCheckingClock(t *testing.T) {
	altitude := math.NaN()
	tooHigh := 9001.0
	for _, test := range []struct {
		name    string
		request hiking.Request
		field   hiking.ValidationField
		reason  hiking.ValidationReason
		index   int
	}{
		{"duration", hiking.Request{Duration: 0, Points: []hiking.PointRequest{targetPoint(1)}}, hiking.FieldDuration, hiking.ReasonOutOfRange, -1},
		{"no points", hiking.Request{Duration: 1}, hiking.FieldPoints, hiking.ReasonOutOfRange, -1},
		{"too many points", hiking.Request{Duration: 1, Points: []hiking.PointRequest{targetPoint(1), targetPoint(2), targetPoint(3), targetPoint(4), targetPoint(5), targetPoint(6)}}, hiking.FieldPoints, hiking.ReasonOutOfRange, -1},
		{"invalid revision", hiking.Request{Duration: 1, Points: []hiking.PointRequest{targetPoint(0)}}, hiking.FieldPoint, hiking.ReasonInvalidTargetRevision, 0},
		{"invalid altitude", hiking.Request{Duration: 1, Points: []hiking.PointRequest{{Source: hiking.SourceTargetRevision, TargetRevision: 1, Altitude: &altitude}}}, hiking.FieldAltitude, hiking.ReasonNotFinite, 0},
		{"altitude out of range", hiking.Request{Duration: 1, Points: []hiking.PointRequest{{Source: hiking.SourceTargetRevision, TargetRevision: 1, Altitude: &tooHigh}}}, hiking.FieldAltitude, hiking.ReasonOutOfRange, 0},
		{"six points sharing one revision", hiking.Request{Duration: 1, Points: []hiking.PointRequest{targetPoint(1), targetPoint(1), targetPoint(1), targetPoint(1), targetPoint(1), targetPoint(1)}}, hiking.FieldPoints, hiking.ReasonOutOfRange, -1},
		{"repeated revision with invalid altitude", hiking.Request{Duration: 1, Points: []hiking.PointRequest{targetPoint(1), {Source: hiking.SourceTargetRevision, TargetRevision: 1, Altitude: &tooHigh}}}, hiking.FieldAltitude, hiking.ReasonOutOfRange, 1},
		{"repeated revision with too long duration", hiking.Request{Duration: 13, Points: []hiking.PointRequest{targetPoint(1), targetPoint(1)}}, hiking.FieldDuration, hiking.ReasonOutOfRange, -1},
		{"repeated revision with coordinate", hiking.Request{Duration: 1, Points: []hiking.PointRequest{targetPoint(1), targetPoint(1), {Source: hiking.SourceCoordinate}}}, hiking.FieldPoints, hiking.ReasonMixedSources, -1},
		{"mixed sources", hiking.Request{Duration: 1, Points: []hiking.PointRequest{targetPoint(1), {Source: hiking.SourceCoordinate}}}, hiking.FieldPoints, hiking.ReasonMixedSources, -1},
		{"coordinate only", hiking.Request{Duration: 1, Points: []hiking.PointRequest{{Source: hiking.SourceCoordinate}}}, hiking.FieldPoint, hiking.ReasonWrongSource, 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			reader := &fakeReader{}
			clockCalls := 0
			_, err := Evaluate(context.Background(), test.request, reader, func() time.Time { clockCalls++; return time.Time{} })
			var validation hiking.ValidationError
			if !errors.As(err, &validation) {
				t.Fatalf("error = %v, want ValidationError", err)
			}
			if validation != (hiking.ValidationError{Field: test.field, Reason: test.reason, Index: test.index}) {
				t.Errorf("validation = %+v", validation)
			}
			if reader.calls != 0 || clockCalls != 0 {
				t.Errorf("reader calls = %d, clock calls = %d", reader.calls, clockCalls)
			}
		})
	}
}

func TestEvaluateMapsReadErrorsAndPreservesCauses(t *testing.T) {
	other := errors.New("read failed")
	for _, test := range []struct {
		name  string
		cause error
		code  ErrorCode
	}{
		{"no promoted run", reads.ErrNoPromotedRun, CodeNoPromotedRun},
		{"unknown revision", reads.ErrUnknownTargetRevision, CodeUnknownTargetRevision},
		{"other failure", other, ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			reader := &fakeReader{err: fmt.Errorf("read: %w", test.cause)}
			request := hiking.Request{Duration: 1, Points: []hiking.PointRequest{targetPoint(1)}}
			_, err := Evaluate(context.Background(), request, reader, func() time.Time { t.Fatal("clock was read"); return time.Time{} })
			if !errors.Is(err, test.cause) || reader.calls != 1 {
				t.Fatalf("error = %v, read count = %d", err, reader.calls)
			}
			var typed *Error
			if gotTyped := errors.As(err, &typed); gotTyped != (test.code != "") {
				t.Fatalf("typed error = %v, want code %q", gotTyped, test.code)
			}
			if typed != nil && typed.Code != test.code {
				t.Errorf("code = %q, want %q", typed.Code, test.code)
			}
		})
	}
}

func TestEvaluateReadsFiveRevisionsInCallerOrder(t *testing.T) {
	now := time.Date(2026, 9, 25, 10, 0, 0, 0, time.UTC)
	ids := []hiking.TargetRevisionID{5, 3, 1, 4, 2}
	request := hiking.Request{Duration: 1}
	reader := &fakeReader{snapshot: reads.Snapshot{Model: "WRF", Grid: "1km", ModelRun: now.Add(-10 * time.Hour)}}
	for _, id := range ids {
		request.Points = append(request.Points, targetPoint(id))
		reader.snapshot.Series = append(reader.snapshot.Series, reads.Series{TargetRevision: forecast.TargetRevisionID(id),
			Model: "WRF", Grid: "1km", ModelRun: reader.snapshot.ModelRun})
	}
	result, err := Evaluate(context.Background(), request, reader, func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	wantRead := []forecast.TargetRevisionID{5, 3, 1, 4, 2}
	if !reflect.DeepEqual(reader.ids, wantRead) || reader.calls != 1 {
		t.Fatalf("read IDs = %v, calls = %d", reader.ids, reader.calls)
	}
	var got []hiking.TargetRevisionID
	for _, point := range result.Points {
		got = append(got, point.Reference.TargetRevision)
	}
	if !reflect.DeepEqual(got, ids) || result.EmptyReason != hiking.EmptyNoHorizon {
		t.Fatalf("result IDs = %v, reason = %q", got, result.EmptyReason)
	}
}

func TestEvaluateConditionPointOrderFollowsCallerNotSnapshot(t *testing.T) {
	now := time.Date(2026, 9, 25, 10, 0, 0, 0, time.UTC)
	run := now.Add(-10 * time.Hour)
	date := forecast.CivilDate{Year: 2026, Month: 9, Day: 25}
	makeSeries := func(id forecast.TargetRevisionID, temperature float64) reads.Series {
		return reads.Series{TargetRevision: id, Model: "WRF", Grid: "1km", ModelRun: run,
			Values: []forecast.NumericValue{
				{Variable: forecast.VariableAirTemperature, ValidInstant: now, Value: temperature},
				{Variable: forecast.VariableAirTemperature, ValidInstant: now.Add(time.Hour), Value: 12},
				{Variable: forecast.VariableWindSpeed, ValidInstant: now, Value: 2},
				{Variable: forecast.VariableWindSpeed, ValidInstant: now.Add(time.Hour), Value: 2},
				{Variable: forecast.VariableHourlyPrecipitation, ValidInstant: now.Add(time.Hour), Value: 0},
			},
			SolarDays: []forecast.SolarDay{{Date: date, Sunrise: now.Add(-4 * time.Hour), Sunset: now.Add(8 * time.Hour)}},
		}
	}
	altitude := 800.0
	reader := &fakeReader{snapshot: reads.Snapshot{Model: "WRF", Grid: "1km", ModelRun: run,
		Series: []reads.Series{makeSeries(2, 12), makeSeries(9, 30)}}}
	request := hiking.Request{Duration: 1, Points: []hiking.PointRequest{
		{Source: hiking.SourceTargetRevision, TargetRevision: 9, Altitude: &altitude}, targetPoint(2),
	}}
	result, err := Evaluate(context.Background(), request, reader, func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	if result.Points[0].Reference.TargetRevision != 9 || result.Points[0].Altitude == nil || *result.Points[0].Altitude != 800 {
		t.Fatalf("first point = %+v", result.Points[0])
	}
	if result.Points[1].Reference.TargetRevision != 2 || result.Windows[0].Category != hiking.CategoryUnfavorable {
		t.Fatalf("point order and category = %+v", result)
	}
	if limit := result.Windows[0].LimitingCondition; limit == nil || limit.PointOrder != 0 || limit.Indicator != hiking.IndicatorTemperature {
		t.Fatalf("limiting condition = %+v", limit)
	}
}

func TestEvaluateRejectsIncompleteOrInconsistentSnapshot(t *testing.T) {
	now := time.Date(2026, 9, 25, 10, 0, 0, 0, time.UTC)
	run := now.Add(-10 * time.Hour)
	first := reads.Series{TargetRevision: 1, Model: "WRF", Grid: "1km", ModelRun: run}
	second := reads.Series{TargetRevision: 2, Model: "WRF", Grid: "1km", ModelRun: run}
	for _, test := range []struct {
		name   string
		change func(*reads.Snapshot)
	}{
		{"missing revision", func(s *reads.Snapshot) { s.Series = s.Series[:1] }},
		{"duplicate revision", func(s *reads.Snapshot) { s.Series[1].TargetRevision = 1 }},
		{"unexpected revision", func(s *reads.Snapshot) { s.Series[1].TargetRevision = 3 }},
		{"wrong snapshot model", func(s *reads.Snapshot) { s.Model = "other" }},
		{"wrong snapshot grid", func(s *reads.Snapshot) { s.Grid = "other" }},
		{"zero snapshot run", func(s *reads.Snapshot) { s.ModelRun = time.Time{} }},
		{"different series model", func(s *reads.Snapshot) { s.Series[1].Model = "other" }},
		{"different series grid", func(s *reads.Snapshot) { s.Series[1].Grid = "other" }},
		{"different series run", func(s *reads.Snapshot) { s.Series[1].ModelRun = run.Add(-24 * time.Hour) }},
	} {
		t.Run(test.name, func(t *testing.T) {
			snapshot := reads.Snapshot{Model: "WRF", Grid: "1km", ModelRun: run, Series: []reads.Series{first, second}}
			test.change(&snapshot)
			reader := &fakeReader{snapshot: snapshot}
			request := hiking.Request{Duration: 1, Points: []hiking.PointRequest{targetPoint(1), targetPoint(2)}}
			clockCalls := 0
			result, err := Evaluate(context.Background(), request, reader, func() time.Time { clockCalls++; return now })
			if err == nil || !strings.Contains(err.Error(), "snapshot") {
				t.Fatalf("error = %v, want snapshot error", err)
			}
			if reader.calls != 1 || clockCalls != 0 || len(result.Points) != 0 {
				t.Errorf("read %d times, clock %d times, result %+v", reader.calls, clockCalls, result)
			}
		})
	}
}
