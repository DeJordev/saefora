package publicroute_test

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/DeJordev/saefora/internal/forecast"
	"github.com/DeJordev/saefora/internal/routecatalog"
	"github.com/DeJordev/saefora/internal/routecatalog/publicroute"
)

type fakeEvaluationReader struct {
	record  publicroute.EvaluationRecord
	err     error
	gotID   uuid.UUID
	gotTime time.Time
}

func (f *fakeEvaluationReader) ReadEvaluationInput(_ context.Context, id uuid.UUID, at time.Time) (publicroute.EvaluationRecord, error) {
	f.gotID, f.gotTime = id, at
	return f.record, f.err
}

// stagedRecord is publishedRecord with confirmed targets 71-73 at its
// evaluation point vertices.
func stagedRecord() publicroute.EvaluationRecord {
	record := publishedRecord()
	targets := make([]publicroute.RecordTarget, len(record.Points))
	for i, p := range record.Points {
		targets[i] = publicroute.RecordTarget{
			Ordinal:          p.Ordinal,
			Coordinate:       record.Track[p.GPXIndex],
			TargetRevisionID: ptr(forecast.TargetRevisionID(71 + i)),
		}
	}
	return publicroute.EvaluationRecord{Record: record, RevisionID: 42, Targets: targets}
}

func getEvaluationInput(t *testing.T, record publicroute.EvaluationRecord) (publicroute.EvaluationInput, error) {
	t.Helper()
	reader := &fakeEvaluationReader{record: record}
	return publicroute.NewEvaluationUseCase(reader, func() time.Time { return requestInstant }).GetEvaluationInput(context.Background(), routeID)
}

func TestGetEvaluationInputReturnsTheRouteRevisionAndOrderedTargets(t *testing.T) {
	reader := &fakeEvaluationReader{record: stagedRecord()}

	got, err := publicroute.NewEvaluationUseCase(reader, func() time.Time { return requestInstant }).GetEvaluationInput(context.Background(), routeID)
	if err != nil {
		t.Fatalf("get evaluation input: %v", err)
	}

	want, err := get(t, publishedRecord())
	if err != nil {
		t.Fatalf("get public route: %v", err)
	}
	if !reflect.DeepEqual(got.Route, want) {
		t.Errorf("route = %+v, want the public detail %+v", got.Route, want)
	}
	if got.RevisionID != 42 {
		t.Errorf("revision = %d, want 42", got.RevisionID)
	}
	if !reflect.DeepEqual(got.Targets, []forecast.TargetRevisionID{71, 72, 73}) {
		t.Errorf("targets = %v, want 71, 72, 73 in editorial order", got.Targets)
	}
	if reader.gotID != routeID || !reader.gotTime.Equal(requestInstant) {
		t.Errorf("read %s at %s, want %s at %s", reader.gotID, reader.gotTime, routeID, requestInstant)
	}
}

func TestGetEvaluationInputKeepsDurationUnrounded(t *testing.T) {
	for _, minutes := range []int{721, 2147483647} {
		record := stagedRecord()
		record.IntendedDurationMinutes = minutes

		got, err := getEvaluationInput(t, record)
		if err != nil || got.Route.IntendedDurationMinutes != minutes {
			t.Errorf("duration = %d, %v; want %d unchanged", got.Route.IntendedDurationMinutes, err, minutes)
		}
	}
}

func TestGetEvaluationInputAcceptsATargetSharedByTwoPoints(t *testing.T) {
	record := stagedRecord()
	record.Targets[2].TargetRevisionID = ptr(forecast.TargetRevisionID(71))

	got, err := getEvaluationInput(t, record)
	if err != nil || !reflect.DeepEqual(got.Targets, []forecast.TargetRevisionID{71, 72, 71}) {
		t.Fatalf("targets = %v, %v; want the shared target accepted", got.Targets, err)
	}
}

func TestGetEvaluationInputRejectsBrokenAssociations(t *testing.T) {
	for _, tc := range []struct {
		name    string
		corrupt func(*publicroute.EvaluationRecord)
	}{
		{"no staged targets", func(r *publicroute.EvaluationRecord) { r.Targets = nil }},
		{"missing target", func(r *publicroute.EvaluationRecord) { r.Targets = r.Targets[:2] }},
		{"extra target", func(r *publicroute.EvaluationRecord) {
			r.Targets = append(r.Targets, publicroute.RecordTarget{Ordinal: 3, TargetRevisionID: ptr(forecast.TargetRevisionID(74))})
		}},
		{"unconfirmed target", func(r *publicroute.EvaluationRecord) { r.Targets[1].TargetRevisionID = nil }},
		{"non-positive target", func(r *publicroute.EvaluationRecord) {
			r.Targets[1].TargetRevisionID = ptr(forecast.TargetRevisionID(0))
		}},
		{"retired target", func(r *publicroute.EvaluationRecord) { r.Targets[0].Retired = true }},
		{"target of another ordinal", func(r *publicroute.EvaluationRecord) { r.Targets[1].Ordinal = 2 }},
		{"target off its point", func(r *publicroute.EvaluationRecord) {
			r.Targets[2].Coordinate = routecatalog.Coordinate{Latitude: 42.63, Longitude: -8.23}
		}},
		{"missing revision identity", func(r *publicroute.EvaluationRecord) { r.RevisionID = 0 }},
		{"broken public detail", func(r *publicroute.EvaluationRecord) { r.CalculatedAscentMeters = nil }},
	} {
		record := stagedRecord()
		tc.corrupt(&record)

		got, err := getEvaluationInput(t, record)
		if !errors.Is(err, publicroute.ErrCorruptData) {
			t.Errorf("%s: err = %v, want ErrCorruptData", tc.name, err)
		}
		if !reflect.DeepEqual(got, publicroute.EvaluationInput{}) {
			t.Errorf("%s: returned partial input %+v", tc.name, got)
		}
	}
}

func TestGetEvaluationInputSeparatesAbsenceFromStorageFailure(t *testing.T) {
	cause := context.DeadlineExceeded
	for _, tc := range []struct {
		name      string
		readerErr error
		want      []error
	}{
		{"not eligible", publicroute.ErrNotFound, []error{publicroute.ErrNotFound}},
		{"storage", cause, []error{publicroute.ErrStorageFailure, cause}},
	} {
		reader := &fakeEvaluationReader{err: tc.readerErr}

		got, err := publicroute.NewEvaluationUseCase(reader, func() time.Time { return requestInstant }).GetEvaluationInput(context.Background(), routeID)
		for _, want := range tc.want {
			if !errors.Is(err, want) {
				t.Errorf("%s: err = %v, want %v", tc.name, err, want)
			}
		}
		if !reflect.DeepEqual(got, publicroute.EvaluationInput{}) {
			t.Errorf("%s: returned input %+v", tc.name, got)
		}
	}
}
