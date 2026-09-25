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

type fakeReader struct {
	snapshot reads.Snapshot
	err      error
	calls    int
	model    string
	grid     string
	ids      []forecast.TargetRevisionID
}

func (f *fakeReader) ReadCurrent(_ context.Context, model, grid string, ids []forecast.TargetRevisionID) (reads.Snapshot, error) {
	f.calls++
	f.model, f.grid = model, grid
	f.ids = append([]forecast.TargetRevisionID(nil), ids...)
	return f.snapshot, f.err
}

func TestEvaluateReadsOnePromotedRun(t *testing.T) {
	now := time.Date(2026, 9, 25, 10, 0, 0, 0, time.UTC)
	run := now.Add(-12 * time.Hour)
	reader := &fakeReader{snapshot: reads.Snapshot{
		Model: "WRF", Grid: "1km", ModelRun: run,
		Series: []reads.Series{{TargetRevision: 7, Model: "WRF", Grid: "1km", ModelRun: run,
			RequestedPoint: forecast.Point{Longitude: -8.5, Latitude: 42.5},
			Values:         []forecast.NumericValue{{Variable: forecast.VariableAirTemperature, ValidInstant: now.Add(time.Hour), Value: 12}}}},
	}}
	request := hiking.Request{Duration: 1, Points: []hiking.PointRequest{{Source: hiking.SourceTargetRevision, TargetRevision: 7}}}

	clockCalls := 0
	result, err := Evaluate(context.Background(), request, reader, func() time.Time { clockCalls++; return now })
	if err != nil {
		t.Fatal(err)
	}
	read := struct {
		calls int
		model string
		grid  string
		ids   []forecast.TargetRevisionID
	}{reader.calls, reader.model, reader.grid, reader.ids}
	wantRead := struct {
		calls int
		model string
		grid  string
		ids   []forecast.TargetRevisionID
	}{1, "WRF", "1km", []forecast.TargetRevisionID{7}}
	if !reflect.DeepEqual(read, wantRead) {
		t.Fatalf("read = %d %q/%q %v", reader.calls, reader.model, reader.grid, reader.ids)
	}
	type resultIdentity struct {
		model, grid string
		run         int64
		points      int
	}
	identity := resultIdentity{result.Model, result.Grid, result.ModelRun.Unix(), len(result.Points)}
	if identity != (resultIdentity{"WRF", "1km", run.Unix(), 1}) {
		t.Fatalf("result identity = %+v", result)
	}
	if result.Points[0].Reference.TargetRevision != 7 {
		t.Fatalf("point = %+v", result.Points[0])
	}
	if len(result.Windows) != 1 || result.EmptyReason != "" {
		t.Fatalf("windows = %d, empty reason = %q", len(result.Windows), result.EmptyReason)
	}
	if clockCalls != 1 {
		t.Fatalf("clock calls = %d", clockCalls)
	}
}
