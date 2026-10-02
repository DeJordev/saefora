package targeteval

import (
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
