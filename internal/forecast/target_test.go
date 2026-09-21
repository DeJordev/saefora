package forecast_test

import (
	"errors"
	"math"
	"testing"

	"github.com/DeJordev/saefora/internal/forecast"
)

func TestValidateTargetInputAcceptsValidInput(t *testing.T) {
	tests := map[string]forecast.Point{
		"origin-ish Galicia point": {Latitude: 42.0, Longitude: -8.0},
		"latitude at 90":           {Latitude: 90.0, Longitude: 10.0},
		"latitude at -90":          {Latitude: -90.0, Longitude: 11.0},
		"longitude at 180":         {Latitude: 43.0, Longitude: 180.0},
		"longitude at -180":        {Latitude: 44.0, Longitude: -180.0},
	}

	for name, point := range tests {
		t.Run(name, func(t *testing.T) {
			if err := forecast.ValidateTargetInput("route-catalog", "trial-reference", point); err != nil {
				t.Fatalf("expected valid input to be accepted, got %v", err)
			}
		})
	}
}

func TestValidateTargetInputRejectsInvalidInput(t *testing.T) {
	tests := map[string]struct {
		sourceCapability string
		sourceReference  string
		point            forecast.Point
	}{
		"blank source capability": {
			sourceCapability: "",
			sourceReference:  "trial-reference",
			point:            forecast.Point{Latitude: 42.0, Longitude: -8.0},
		},
		"blank source reference": {
			sourceCapability: "route-catalog",
			sourceReference:  "",
			point:            forecast.Point{Latitude: 42.0, Longitude: -8.0},
		},
		"latitude above 90": {
			sourceCapability: "route-catalog",
			sourceReference:  "trial-reference",
			point:            forecast.Point{Latitude: 90.0001, Longitude: -8.0},
		},
		"latitude below -90": {
			sourceCapability: "route-catalog",
			sourceReference:  "trial-reference",
			point:            forecast.Point{Latitude: -90.0001, Longitude: -8.0},
		},
		"longitude above 180": {
			sourceCapability: "route-catalog",
			sourceReference:  "trial-reference",
			point:            forecast.Point{Latitude: 42.0, Longitude: 180.0001},
		},
		"longitude below -180": {
			sourceCapability: "route-catalog",
			sourceReference:  "trial-reference",
			point:            forecast.Point{Latitude: 42.0, Longitude: -180.0001},
		},
		"latitude is NaN": {
			sourceCapability: "route-catalog",
			sourceReference:  "trial-reference",
			point:            forecast.Point{Latitude: math.NaN(), Longitude: -8.0},
		},
		"longitude is NaN": {
			sourceCapability: "route-catalog",
			sourceReference:  "trial-reference",
			point:            forecast.Point{Latitude: 42.0, Longitude: math.NaN()},
		},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			err := forecast.ValidateTargetInput(test.sourceCapability, test.sourceReference, test.point)
			if err == nil {
				t.Fatal("expected invalid input to be rejected")
			}
			var validationErr forecast.TargetValidationError
			if !errors.As(err, &validationErr) {
				t.Fatalf("expected a TargetValidationError, got %T: %v", err, err)
			}
		})
	}
}

func TestTargetLifecycleRejectsBlankProvenance(t *testing.T) {
	tests := map[string]struct {
		sourceCapability string
		sourceReference  string
	}{
		"blank source capability": {sourceCapability: "", sourceReference: "trial-reference"},
		"blank source reference":  {sourceCapability: "route-catalog", sourceReference: ""},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			err := forecast.ValidateTargetReference(test.sourceCapability, test.sourceReference)
			var validationErr forecast.TargetValidationError
			if !errors.As(err, &validationErr) {
				t.Fatalf("expected a TargetValidationError, got %T: %v", err, err)
			}
		})
	}
}

func TestTargetLifecycleAcceptsValidProvenance(t *testing.T) {
	if err := forecast.ValidateTargetReference("route-catalog", "trial-reference"); err != nil {
		t.Fatalf("expected valid provenance to be accepted, got %v", err)
	}
}

func TestTargetLifecycleErrTargetReferenceNotFoundIsDistinctFromValidationError(t *testing.T) {
	var validationErr forecast.TargetValidationError
	if errors.As(forecast.ErrTargetReferenceNotFound, &validationErr) {
		t.Fatal("expected ErrTargetReferenceNotFound not to be a TargetValidationError")
	}
	if !errors.Is(forecast.ErrTargetReferenceNotFound, forecast.ErrTargetReferenceNotFound) {
		t.Fatal("expected ErrTargetReferenceNotFound to match itself via errors.Is")
	}
}

func TestTargetReferenceActive(t *testing.T) {
	active := forecast.TargetReference{ValidUntil: nil}
	if !active.Active() {
		t.Fatal("expected a reference with no ValidUntil to be active")
	}

	closed := forecast.TargetReference{}
	closedAt := closed.ValidFrom
	closed.ValidUntil = &closedAt
	if closed.Active() {
		t.Fatal("expected a reference with a ValidUntil to be inactive")
	}
}
