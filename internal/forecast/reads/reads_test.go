package reads

import (
	"errors"
	"testing"
	"time"

	"github.com/DeJordev/saefora/internal/forecast"
)

func revisionsUpTo(n int) []forecast.TargetRevisionID {
	revisions := make([]forecast.TargetRevisionID, n)
	for i := range revisions {
		revisions[i] = forecast.TargetRevisionID(i + 1)
	}
	return revisions
}

func TestSeriesReaderValidateCurrentRequest(t *testing.T) {
	tests := []struct {
		name      string
		model     string
		grid      string
		revisions []forecast.TargetRevisionID
		wantErr   bool
	}{
		{name: "one revision", model: "WRF", grid: "1km", revisions: []forecast.TargetRevisionID{7}},
		{name: "hard limit accepted", model: "WRF", grid: "1km", revisions: revisionsUpTo(MaxCurrentRevisions)},
		{name: "blank model", grid: "1km", revisions: []forecast.TargetRevisionID{7}, wantErr: true},
		{name: "blank grid", model: "WRF", revisions: []forecast.TargetRevisionID{7}, wantErr: true},
		{name: "no revisions", model: "WRF", grid: "1km", wantErr: true},
		{name: "over hard limit", model: "WRF", grid: "1km", revisions: revisionsUpTo(MaxCurrentRevisions + 1), wantErr: true},
		{name: "zero revision", model: "WRF", grid: "1km", revisions: []forecast.TargetRevisionID{0}, wantErr: true},
		{name: "negative revision", model: "WRF", grid: "1km", revisions: []forecast.TargetRevisionID{-3}, wantErr: true},
		{name: "duplicate revision", model: "WRF", grid: "1km", revisions: []forecast.TargetRevisionID{4, 9, 4}, wantErr: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := ValidateCurrentRequest(test.model, test.grid, test.revisions)
			assertValidationOutcome(t, err, test.wantErr)
		})
	}
}

func TestSeriesReaderValidateExactRequest(t *testing.T) {
	run := time.Date(2026, 9, 22, 0, 0, 0, 0, time.UTC)
	tests := []struct {
		name     string
		model    string
		grid     string
		modelRun time.Time
		revision forecast.TargetRevisionID
		wantErr  bool
	}{
		{name: "valid", model: "WRF", grid: "1km", modelRun: run, revision: 7},
		{name: "blank model", grid: "1km", modelRun: run, revision: 7, wantErr: true},
		{name: "blank grid", model: "WRF", modelRun: run, revision: 7, wantErr: true},
		{name: "zero model run", model: "WRF", grid: "1km", revision: 7, wantErr: true},
		{name: "zero revision", model: "WRF", grid: "1km", modelRun: run, wantErr: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := ValidateExactRequest(test.model, test.grid, test.modelRun, test.revision)
			assertValidationOutcome(t, err, test.wantErr)
		})
	}
}

func TestSeriesReaderErrorsAreDistinct(t *testing.T) {
	sentinels := []error{ErrNoPromotedRun, ErrRunNotFound, ErrUnknownTargetRevision}
	for i, err := range sentinels {
		for j, other := range sentinels {
			if i != j && errors.Is(err, other) {
				t.Fatalf("%v must not match %v", err, other)
			}
		}
	}
}

func assertValidationOutcome(t *testing.T, err error, wantErr bool) {
	t.Helper()
	if !wantErr {
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		return
	}
	var validation ReadValidationError
	if !errors.As(err, &validation) {
		t.Fatalf("error = %v, want ReadValidationError", err)
	}
}
