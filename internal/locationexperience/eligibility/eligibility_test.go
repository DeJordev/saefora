package eligibility

import (
	"context"
	"errors"
	"math"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/DeJordev/saefora/internal/galiciaboundary"
)

// spatialAnswer is what the fake database reports for one validation query.
type spatialAnswer struct {
	valid   bool
	covered bool
	err     error
}

type fakeRow struct{ answer spatialAnswer }

func (r fakeRow) Scan(dest ...any) error {
	if r.answer.err != nil {
		return r.answer.err
	}
	*dest[0].(*bool) = r.answer.valid
	*dest[1].(*bool) = r.answer.covered
	return nil
}

type fakeDB struct {
	answers []spatialAnswer
	calls   [][]any
}

func (db *fakeDB) QueryRow(_ context.Context, _ string, args ...any) pgx.Row {
	db.calls = append(db.calls, args)
	answer := db.answers[0]
	if len(db.answers) > 1 {
		db.answers = db.answers[1:]
	}
	return fakeRow{answer: answer}
}

func TestValidateMapsCoverageToOutcomeWithEdition(t *testing.T) {
	tests := []struct {
		name    string
		covered bool
		want    Outcome
	}{
		{name: "covered point is inside", covered: true, want: Inside},
		{name: "uncovered point is outside", covered: false, want: Outside},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db := &fakeDB{answers: []spatialAnswer{{valid: true, covered: tt.covered}}}
			result, err := New(db).Validate(context.Background(), -8.5449, 42.8806)
			if err != nil {
				t.Fatalf("Validate() error = %v", err)
			}
			if result.Outcome != tt.want || result.BoundaryEdition != galiciaboundary.Edition {
				t.Fatalf("Validate() = %+v, want %q with edition %q", result, tt.want, galiciaboundary.Edition)
			}
		})
	}
}

func TestValidatePassesSelectedCoordinateUnchanged(t *testing.T) {
	db := &fakeDB{answers: []spatialAnswer{{valid: true, covered: true}}}
	if _, err := New(db).Validate(context.Background(), -9.152238202000001, 42.792905037000004); err != nil {
		t.Fatalf("Validate() error = %v", err)
	}
	args := db.calls[0]
	if args[1] != -9.152238202000001 || args[2] != 42.792905037000004 {
		t.Fatalf("query coordinates = %v, %v; want the selected longitude and latitude", args[1], args[2])
	}
}

func TestValidateReportsInvalidGeometryAsUnavailableNeverOutside(t *testing.T) {
	db := &fakeDB{answers: []spatialAnswer{{valid: false, covered: false}}}
	result, err := New(db).Validate(context.Background(), -8.5449, 42.8806)
	if !errors.Is(err, ErrUnavailable) {
		t.Fatalf("Validate() error = %v, want ErrUnavailable", err)
	}
	if result.Outcome != "" {
		t.Fatalf("Validate() outcome = %q, want none", result.Outcome)
	}
}

func TestValidateChecksGeometryValidityUntilProvenOnce(t *testing.T) {
	db := &fakeDB{answers: []spatialAnswer{
		{valid: false},
		{valid: true, covered: true},
		{valid: true, covered: false},
	}}
	validator := New(db)
	for range 3 {
		_, _ = validator.Validate(context.Background(), -8.5449, 42.8806)
	}
	want := []bool{false, false, true}
	for i, call := range db.calls {
		if call[3] != want[i] {
			t.Fatalf("call %d validity already proven = %v, want %v", i, call[3], want[i])
		}
	}
}

func TestValidateWrapsDatabaseFailureAsUnavailable(t *testing.T) {
	for _, cause := range []error{errors.New("connection reset"), context.Canceled, context.DeadlineExceeded} {
		t.Run(cause.Error(), func(t *testing.T) {
			db := &fakeDB{answers: []spatialAnswer{{err: cause}}}
			_, err := New(db).Validate(context.Background(), -8.5449, 42.8806)
			if !errors.Is(err, ErrUnavailable) || !errors.Is(err, cause) {
				t.Fatalf("Validate() error = %v, want ErrUnavailable wrapping %v", err, cause)
			}
			if strings.Contains(err.Error(), "8.5449") || strings.Contains(err.Error(), "42.8806") {
				t.Fatalf("Validate() error %q discloses the coordinate", err)
			}
		})
	}
}

func TestValidateReportsUnavailableArtifactWithoutQuerying(t *testing.T) {
	db := &fakeDB{answers: []spatialAnswer{{valid: true, covered: true}}}
	validator := newValidator(db, func() ([]byte, error) { return nil, galiciaboundary.ErrUnavailable })
	_, err := validator.Validate(context.Background(), -8.5449, 42.8806)
	if !errors.Is(err, ErrUnavailable) || !errors.Is(err, galiciaboundary.ErrUnavailable) {
		t.Fatalf("Validate() error = %v, want ErrUnavailable wrapping the artifact failure", err)
	}
	if len(db.calls) != 0 {
		t.Fatalf("Validate() queried PostgreSQL %d times with an unavailable artifact", len(db.calls))
	}
}

func TestValidateRejectsCoordinateOutsideWGS84Domain(t *testing.T) {
	tests := []struct {
		name                string
		longitude, latitude float64
	}{
		{name: "NaN longitude", longitude: math.NaN(), latitude: 42.88},
		{name: "infinite latitude", longitude: -8.54, latitude: math.Inf(1)},
		{name: "latitude above 90", longitude: -8.54, latitude: 90.5},
		{name: "longitude below -180", longitude: -180.5, latitude: 42.88},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db := &fakeDB{answers: []spatialAnswer{{valid: true, covered: false}}}
			result, err := New(db).Validate(context.Background(), tt.longitude, tt.latitude)
			if err == nil || errors.Is(err, ErrUnavailable) || result.Outcome != "" {
				t.Fatalf("Validate() = %+v, %v; want an invalid-input error and no outcome", result, err)
			}
			if len(db.calls) != 0 {
				t.Fatal("Validate() queried PostgreSQL for an invalid coordinate")
			}
		})
	}
}
