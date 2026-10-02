package hiking

import (
	"errors"
	"math"
	"strings"
	"testing"
)

func altitude(metres float64) *float64 { return &metres }

func revisionPoints(ids ...TargetRevisionID) []PointRequest {
	points := make([]PointRequest, len(ids))
	for i, id := range ids {
		points[i] = PointRequest{Source: SourceTargetRevision, TargetRevision: id}
	}
	return points
}

func coordinatePoint() PointRequest {
	return PointRequest{Source: SourceCoordinate, Coordinate: Coordinate{Latitude: 42.88, Longitude: -8.54}}
}

func validRequest() Request {
	return Request{Duration: 4, Points: revisionPoints(1, 2, 3)}
}

func TestRequestValidate(t *testing.T) {
	tests := []struct {
		name string
		edit func(*Request)
		want *ValidationError
	}{
		{name: "valid monitored request", edit: func(*Request) {}},
		{name: "duration 1", edit: func(r *Request) { r.Duration = 1 }},
		{name: "duration 12", edit: func(r *Request) { r.Duration = 12 }},
		{name: "duration 0", edit: func(r *Request) { r.Duration = 0 },
			want: &ValidationError{Field: FieldDuration, Index: -1, Reason: ReasonOutOfRange}},
		{name: "duration 13", edit: func(r *Request) { r.Duration = 13 },
			want: &ValidationError{Field: FieldDuration, Index: -1, Reason: ReasonOutOfRange}},
		{name: "duration -1", edit: func(r *Request) { r.Duration = -1 },
			want: &ValidationError{Field: FieldDuration, Index: -1, Reason: ReasonOutOfRange}},
		{name: "one target revision", edit: func(r *Request) { r.Points = revisionPoints(1) }},
		{name: "five target revisions", edit: func(r *Request) { r.Points = revisionPoints(1, 2, 3, 4, 5) }},
		{name: "no points", edit: func(r *Request) { r.Points = nil },
			want: &ValidationError{Field: FieldPoints, Index: -1, Reason: ReasonOutOfRange}},
		{name: "six points", edit: func(r *Request) { r.Points = revisionPoints(1, 2, 3, 4, 5, 6) },
			want: &ValidationError{Field: FieldPoints, Index: -1, Reason: ReasonOutOfRange}},
		{name: "one coordinate point", edit: func(r *Request) { r.Points = []PointRequest{coordinatePoint()} }},
		{name: "unknown source at index 2", edit: func(r *Request) { r.Points[2].Source = "station" },
			want: &ValidationError{Field: FieldPoint, Index: 2, Reason: ReasonUnknownSource}},
		{name: "empty source at index 2", edit: func(r *Request) { r.Points[2].Source = "" },
			want: &ValidationError{Field: FieldPoint, Index: 2, Reason: ReasonUnknownSource}},
		{name: "target revision 0", edit: func(r *Request) { r.Points[1].TargetRevision = 0 },
			want: &ValidationError{Field: FieldPoint, Index: 1, Reason: ReasonInvalidTargetRevision}},
		{name: "negative target revision", edit: func(r *Request) { r.Points[1].TargetRevision = -4 },
			want: &ValidationError{Field: FieldPoint, Index: 1, Reason: ReasonInvalidTargetRevision}},
		{name: "altitude NaN", edit: func(r *Request) { r.Points[0].Altitude = altitude(math.NaN()) },
			want: &ValidationError{Field: FieldAltitude, Index: 0, Reason: ReasonNotFinite}},
		{name: "altitude +Inf", edit: func(r *Request) { r.Points[0].Altitude = altitude(math.Inf(1)) },
			want: &ValidationError{Field: FieldAltitude, Index: 0, Reason: ReasonNotFinite}},
		{name: "altitude -Inf", edit: func(r *Request) { r.Points[0].Altitude = altitude(math.Inf(-1)) },
			want: &ValidationError{Field: FieldAltitude, Index: 0, Reason: ReasonNotFinite}},
		{name: "altitude -500", edit: func(r *Request) { r.Points[0].Altitude = altitude(-500) }},
		{name: "altitude 9000", edit: func(r *Request) { r.Points[0].Altitude = altitude(9000) }},
		{name: "altitude -500.1", edit: func(r *Request) { r.Points[2].Altitude = altitude(-500.1) },
			want: &ValidationError{Field: FieldAltitude, Index: 2, Reason: ReasonOutOfRange}},
		{name: "altitude 9000.1", edit: func(r *Request) { r.Points[2].Altitude = altitude(9000.1) },
			want: &ValidationError{Field: FieldAltitude, Index: 2, Reason: ReasonOutOfRange}},
		{name: "altitude nil", edit: func(r *Request) { r.Points[0].Altitude = nil }},
		{name: "revision and coordinate points", edit: func(r *Request) { r.Points = []PointRequest{revisionPoints(1)[0], coordinatePoint()} },
			want: &ValidationError{Field: FieldPoints, Index: -1, Reason: ReasonMixedSources}},
		{name: "two coordinate points", edit: func(r *Request) { r.Points = []PointRequest{coordinatePoint(), coordinatePoint()} },
			want: &ValidationError{Field: FieldPoints, Index: -1, Reason: ReasonTooManyCoordinates}},
		{name: "same revision twice", edit: func(r *Request) { r.Points = revisionPoints(3, 1, 3) }},
		{name: "five points sharing one revision", edit: func(r *Request) { r.Points = revisionPoints(7, 7, 7, 7, 7) }},
		{name: "shared revision with distinct and absent altitudes", edit: func(r *Request) {
			r.Points = revisionPoints(4, 4, 4)
			r.Points[0].Altitude = altitude(300)
			r.Points[1].Altitude = altitude(1800)
		}},
		{name: "six points sharing one revision", edit: func(r *Request) { r.Points = revisionPoints(7, 7, 7, 7, 7, 7) },
			want: &ValidationError{Field: FieldPoints, Index: -1, Reason: ReasonOutOfRange}},
		{name: "duration reported before points", edit: func(r *Request) { r.Duration = 0; r.Points = nil },
			want: &ValidationError{Field: FieldDuration, Index: -1, Reason: ReasonOutOfRange}},
		{name: "point count reported before point rules", edit: func(r *Request) {
			r.Points = revisionPoints(0, 2, 3, 4, 5, 6)
		}, want: &ValidationError{Field: FieldPoints, Index: -1, Reason: ReasonOutOfRange}},
		{name: "earlier point reported first", edit: func(r *Request) {
			r.Points[0].Altitude = altitude(9001)
			r.Points[1].Source = ""
		}, want: &ValidationError{Field: FieldAltitude, Index: 0, Reason: ReasonOutOfRange}},
		{name: "invalid revision reported before its altitude", edit: func(r *Request) {
			r.Points[1].TargetRevision = 0
			r.Points[1].Altitude = altitude(math.NaN())
		}, want: &ValidationError{Field: FieldPoint, Index: 1, Reason: ReasonInvalidTargetRevision}},
		{name: "point rules reported before mixed sources", edit: func(r *Request) {
			r.Points = []PointRequest{revisionPoints(1)[0], coordinatePoint()}
			r.Points[1].Altitude = altitude(-600)
		}, want: &ValidationError{Field: FieldAltitude, Index: 1, Reason: ReasonOutOfRange}},
		{name: "mixed sources with a repeated revision", edit: func(r *Request) {
			r.Points = append(revisionPoints(1, 1), coordinatePoint())
		}, want: &ValidationError{Field: FieldPoints, Index: -1, Reason: ReasonMixedSources}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			request := validRequest()
			test.edit(&request)
			assertValidationError(t, request.Validate(), test.want)
		})
	}
}

func assertValidationError(t *testing.T, err error, want *ValidationError) {
	t.Helper()
	if want == nil {
		if err != nil {
			t.Fatalf("Validate() = %v, want nil", err)
		}
		return
	}
	var got ValidationError
	if !errors.As(err, &got) {
		t.Fatalf("Validate() = %v, want ValidationError %+v", err, *want)
	}
	if got != *want {
		t.Fatalf("Validate() = %+v, want %+v", got, *want)
	}
}

func TestValidationErrorMessage(t *testing.T) {
	tests := []struct {
		name string
		err  ValidationError
		want string
	}{
		{name: "request field", err: ValidationError{Field: FieldDuration, Index: -1, Reason: ReasonOutOfRange},
			want: "invalid hiking request: duration: out_of_range"},
		{name: "indexed point", err: ValidationError{Field: FieldPoint, Index: 3, Reason: ReasonUnknownSource},
			want: "invalid hiking request: point[3]: unknown_source"},
		{name: "indexed altitude", err: ValidationError{Field: FieldAltitude, Index: 0, Reason: ReasonNotFinite},
			want: "invalid hiking request: altitude[0]: not_finite"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := test.err.Error(); got != test.want {
				t.Fatalf("Error() = %q, want %q", got, test.want)
			}
		})
	}
}

func TestValidationErrorOmitsSuppliedValues(t *testing.T) {
	requests := []Request{
		{Duration: 2, Points: []PointRequest{{Source: SourceCoordinate, Coordinate: Coordinate{Latitude: 42.8765, Longitude: -8.5432}, Altitude: altitude(9123.4)}}},
		{Duration: 2, Points: []PointRequest{coordinatePoint(), {Source: SourceCoordinate, Coordinate: Coordinate{Latitude: 43.3712, Longitude: -8.3961}}}},
	}
	for _, request := range requests {
		err := request.Validate()
		if err == nil {
			t.Fatal("Validate() = nil, want an error")
		}
		for _, secret := range []string{"42.8", "8.54", "43.37", "8.39", "9123"} {
			if strings.Contains(err.Error(), secret) {
				t.Fatalf("Error() = %q exposes %q", err.Error(), secret)
			}
		}
	}
}
