package publicroute_test

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/DeJordev/saefora/internal/routecatalog"
	"github.com/DeJordev/saefora/internal/routecatalog/publicroute"
)

var (
	requestInstant = time.Date(2026, 10, 1, 9, 30, 0, 0, time.UTC)
	routeID        = uuid.MustParse("6f1d2c1e-8a8c-4c47-9f61-5d1c8c2a6b10")
	reviewedOn     = time.Date(2026, 9, 20, 0, 0, 0, 0, time.UTC)
)

type fakeReader struct {
	record  publicroute.Record
	err     error
	gotID   uuid.UUID
	gotTime time.Time
}

func (f *fakeReader) ReadPublicRoute(_ context.Context, id uuid.UUID, at time.Time) (publicroute.Record, error) {
	f.gotID, f.gotTime = id, at
	return f.record, f.err
}

func ptr[T any](v T) *T { return &v }

// publishedRecord is a complete eligible revision with a three-vertex track,
// no Spanish and no altitude.
func publishedRecord() publicroute.Record {
	return publicroute.Record{
		RouteID:                 routeID,
		NameGL:                  "Ruta do Tambre",
		ShortDescriptionGL:      "Ruta pola beira do río.",
		DistanceMeters:          1234.5,
		CalculatedAscentMeters:  ptr(120.0),
		IntendedDurationMinutes: 185,
		Author:                  "Comunidade de Montes",
		Source:                  "Federación Galega",
		RightsBasis:             "license",
		PublicAttribution:       "Comunidade de Montes (CC-BY-SA 4.0)",
		AccessReviewedOn:        reviewedOn,
		Points: []publicroute.RecordPoint{
			{Ordinal: 0, GPXIndex: 0},
			{Ordinal: 1, GPXIndex: 1},
			{Ordinal: 2, GPXIndex: 2},
		},
		Track: []routecatalog.Coordinate{
			{Latitude: 42.60, Longitude: -8.20},
			{Latitude: 42.61, Longitude: -8.21},
			{Latitude: 42.62, Longitude: -8.22},
		},
	}
}

func get(t *testing.T, record publicroute.Record) (publicroute.Route, error) {
	t.Helper()
	reader := &fakeReader{record: record}
	return publicroute.NewUseCase(reader, func() time.Time { return requestInstant }).Get(context.Background(), routeID)
}

func TestGetReturnsThePublicViewOfAnEligibleRevision(t *testing.T) {
	got, err := get(t, publishedRecord())
	if err != nil {
		t.Fatalf("get: %v", err)
	}

	want := publicroute.Route{
		ID:                      routeID,
		Name:                    publicroute.Text{GL: "Ruta do Tambre"},
		ShortDescription:        publicroute.Text{GL: "Ruta pola beira do río."},
		DistanceMeters:          1234.5,
		AscentMeters:            120,
		IntendedDurationMinutes: 185,
		Rights: publicroute.Rights{
			Author:            "Comunidade de Montes",
			Source:            "Federación Galega",
			Basis:             "license",
			PublicAttribution: "Comunidade de Montes (CC-BY-SA 4.0)",
		},
		AccessReviewedOn: reviewedOn,
		Points: []publicroute.Point{
			{Order: 1, Coordinate: routecatalog.Coordinate{Latitude: 42.60, Longitude: -8.20}},
			{Order: 2, Coordinate: routecatalog.Coordinate{Latitude: 42.61, Longitude: -8.21}},
			{Order: 3, Coordinate: routecatalog.Coordinate{Latitude: 42.62, Longitude: -8.22}},
		},
		Track: publishedRecord().Track,
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("route =\n%+v\nwant\n%+v", got, want)
	}
}

func TestGetAsksForEligibilityAtOneInjectedInstant(t *testing.T) {
	reader := &fakeReader{record: publishedRecord()}
	calls := 0
	clock := func() time.Time { calls++; return requestInstant }

	if _, err := publicroute.NewUseCase(reader, clock).Get(context.Background(), routeID); err != nil {
		t.Fatalf("get: %v", err)
	}
	if calls != 1 || !reader.gotTime.Equal(requestInstant) || reader.gotID != routeID {
		t.Fatalf("clock calls %d, reader asked for %s at %v", calls, reader.gotID, reader.gotTime)
	}
}

func TestGetPassesNotFoundThrough(t *testing.T) {
	reader := &fakeReader{err: publicroute.ErrNotFound}
	_, err := publicroute.NewUseCase(reader, func() time.Time { return requestInstant }).Get(context.Background(), routeID)
	if !errors.Is(err, publicroute.ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
}

func TestGetReportsStorageFailureWithoutNotFound(t *testing.T) {
	reader := &fakeReader{err: errors.New("connection reset")}
	_, err := publicroute.NewUseCase(reader, func() time.Time { return requestInstant }).Get(context.Background(), routeID)
	if !errors.Is(err, publicroute.ErrStorageFailure) || errors.Is(err, publicroute.ErrNotFound) {
		t.Fatalf("err = %v, want ErrStorageFailure only", err)
	}
}

func TestGetShowsSpanishOnlyWhenCompleteAndReviewed(t *testing.T) {
	cases := []struct {
		name     string
		nameES   *string
		descES   *string
		status   *string
		wantName *string
		wantDesc *string
	}{
		{name: "reviewed and complete", nameES: ptr("Ruta del Tambre"), descES: ptr("Ruta por la orilla."), status: ptr("reviewed"),
			wantName: ptr("Ruta del Tambre"), wantDesc: ptr("Ruta por la orilla.")},
		{name: "pending review", nameES: ptr("Ruta del Tambre"), descES: ptr("Ruta por la orilla."), status: ptr("pending")},
		{name: "no review status", nameES: ptr("Ruta del Tambre"), descES: ptr("Ruta por la orilla.")},
		{name: "reviewed name only", nameES: ptr("Ruta del Tambre"), status: ptr("reviewed")},
		{name: "reviewed description only", descES: ptr("Ruta por la orilla."), status: ptr("reviewed")},
		{name: "absent", status: ptr("reviewed")},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			record := publishedRecord()
			record.NameES, record.ShortDescriptionES, record.SpanishReviewStatus = tc.nameES, tc.descES, tc.status

			got, err := get(t, record)
			if err != nil {
				t.Fatalf("get: %v", err)
			}
			if !reflect.DeepEqual(got.Name.ES, tc.wantName) || !reflect.DeepEqual(got.ShortDescription.ES, tc.wantDesc) {
				t.Fatalf("spanish = %v / %v, want %v / %v", got.Name.ES, got.ShortDescription.ES, tc.wantName, tc.wantDesc)
			}
		})
	}
}

func TestGetPrefersCalculatedAscentOverEditorialAscent(t *testing.T) {
	cases := []struct {
		name                  string
		calculated, editorial *float64
		want                  float64
	}{
		{name: "calculated only", calculated: ptr(120.0), want: 120},
		{name: "both", calculated: ptr(120.0), editorial: ptr(300.0), want: 120},
		{name: "editorial only", editorial: ptr(300.0), want: 300},
		{name: "calculated zero", calculated: ptr(0.0), editorial: ptr(300.0), want: 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			record := publishedRecord()
			record.CalculatedAscentMeters, record.EditorialAscentMeters = tc.calculated, tc.editorial

			got, err := get(t, record)
			if err != nil {
				t.Fatalf("get: %v", err)
			}
			if got.AscentMeters != tc.want {
				t.Fatalf("ascent = %v, want %v", got.AscentMeters, tc.want)
			}
		})
	}
}

func TestGetPrefersEditorialAltitudeOverGPXElevation(t *testing.T) {
	record := publishedRecord()
	record.Points[0].GPXElevationMeters = ptr(300.0)
	record.Points[1].GPXElevationMeters, record.Points[1].EditorialAltitudeMeters = ptr(310.0), ptr(315.0)
	record.Points[2].EditorialAltitudeMeters = ptr(-2.5)

	got, err := get(t, record)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	want := []*float64{ptr(300.0), ptr(315.0), ptr(-2.5)}
	for i, p := range got.Points {
		if !reflect.DeepEqual(p.AltitudeMeters, want[i]) {
			t.Fatalf("point %d altitude = %v, want %v", i+1, p.AltitudeMeters, *want[i])
		}
	}
}

func TestGetRejectsARecordThatBreaksPublicationInvariants(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*publicroute.Record)
	}{
		{name: "no ascent", mutate: func(r *publicroute.Record) { r.CalculatedAscentMeters = nil }},
		{name: "point beyond the track", mutate: func(r *publicroute.Record) { r.Points[2].GPXIndex = 3 }},
		{name: "two points", mutate: func(r *publicroute.Record) { r.Points = r.Points[:2] }},
		{name: "points out of order", mutate: func(r *publicroute.Record) { r.Points[0], r.Points[1] = r.Points[1], r.Points[0] }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			record := publishedRecord()
			tc.mutate(&record)

			_, err := get(t, record)
			if !errors.Is(err, publicroute.ErrCorruptData) || errors.Is(err, publicroute.ErrNotFound) {
				t.Fatalf("err = %v, want ErrCorruptData", err)
			}
		})
	}
}
