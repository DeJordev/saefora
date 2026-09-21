package forecast_test

import (
	"errors"
	"fmt"
	"math"
	"testing"
	"time"

	"github.com/DeJordev/saefora/internal/forecast"
)

func validNumericValue() forecast.NumericValue {
	return forecast.NumericValue{
		Model:          "WRF",
		Grid:           "1km",
		ModelRun:       time.Date(2026, 9, 21, 0, 0, 0, 0, time.UTC),
		ValidInstant:   time.Date(2026, 9, 21, 6, 0, 0, 0, time.UTC),
		Variable:       forecast.VariableAirTemperature,
		Unit:           forecast.UnitDegreesCelsius,
		Value:          18.4,
		RequestedPoint: forecast.Point{Latitude: 43.2, Longitude: -8.5},
		EffectivePoint: forecast.Point{Latitude: 43.201, Longitude: -8.501},
		Provenance:     forecast.Provenance{SourceField: "temperature", SourceVersion: "v1"},
	}
}

func validSkyCondition() forecast.SkyCondition {
	return forecast.SkyCondition{
		Model:          "WRF",
		Grid:           "1km",
		ModelRun:       time.Date(2026, 9, 21, 0, 0, 0, 0, time.UTC),
		ValidInstant:   time.Date(2026, 9, 21, 6, 0, 0, 0, time.UTC),
		Code:           "clear_sky",
		RequestedPoint: forecast.Point{Latitude: 43.2, Longitude: -8.5},
		EffectivePoint: forecast.Point{Latitude: 43.201, Longitude: -8.501},
		Provenance:     forecast.Provenance{SourceField: "sky_state", SourceVersion: "v1"},
	}
}

func TestValidateNumericValueAcceptsValidInput(t *testing.T) {
	if err := forecast.ValidateNumericValue(validNumericValue()); err != nil {
		t.Fatalf("expected valid value to be accepted, got %v", err)
	}
}

func TestValidateTargetRevisionIDRejectsNonPositiveValues(t *testing.T) {
	for _, revision := range []forecast.TargetRevisionID{0, -1} {
		t.Run(fmt.Sprintf("revision_%d", revision), func(t *testing.T) {
			err := forecast.ValidateTargetRevisionID(revision)
			if err == nil {
				t.Fatalf("expected revision %d to be rejected", revision)
			}
			var validationErr forecast.ArchiveValidationError
			if !errors.As(err, &validationErr) {
				t.Fatalf("expected an ArchiveValidationError, got %T: %v", err, err)
			}
		})
	}
}

func TestValidateNumericValueRejectsInvalidInput(t *testing.T) {
	tests := map[string]func(*forecast.NumericValue){
		"blank model":                 func(v *forecast.NumericValue) { v.Model = "" },
		"blank grid":                  func(v *forecast.NumericValue) { v.Grid = "" },
		"zero model run":              func(v *forecast.NumericValue) { v.ModelRun = time.Time{} },
		"zero valid instant":          func(v *forecast.NumericValue) { v.ValidInstant = time.Time{} },
		"blank variable":              func(v *forecast.NumericValue) { v.Variable = "" },
		"blank unit":                  func(v *forecast.NumericValue) { v.Unit = "" },
		"NaN value":                   func(v *forecast.NumericValue) { v.Value = math.NaN() },
		"positive infinite value":     func(v *forecast.NumericValue) { v.Value = math.Inf(1) },
		"negative infinite value":     func(v *forecast.NumericValue) { v.Value = math.Inf(-1) },
		"effective latitude too low":  func(v *forecast.NumericValue) { v.EffectivePoint.Latitude = -90.1 },
		"effective latitude too high": func(v *forecast.NumericValue) { v.EffectivePoint.Latitude = 90.1 },
		"effective longitude too low": func(v *forecast.NumericValue) { v.EffectivePoint.Longitude = -180.1 },
		"effective longitude too high": func(v *forecast.NumericValue) {
			v.EffectivePoint.Longitude = 180.1
		},
		"blank source field":   func(v *forecast.NumericValue) { v.Provenance.SourceField = "" },
		"blank source version": func(v *forecast.NumericValue) { v.Provenance.SourceVersion = "" },
	}

	for name, mutate := range tests {
		t.Run(name, func(t *testing.T) {
			value := validNumericValue()
			mutate(&value)

			err := forecast.ValidateNumericValue(value)
			if err == nil {
				t.Fatalf("expected %q to be rejected", name)
			}
			var validationErr forecast.ArchiveValidationError
			if !errors.As(err, &validationErr) {
				t.Fatalf("expected an ArchiveValidationError, got %T: %v", err, err)
			}
		})
	}
}

func TestValidateSkyConditionAcceptsValidInput(t *testing.T) {
	if err := forecast.ValidateSkyCondition(validSkyCondition()); err != nil {
		t.Fatalf("expected valid condition to be accepted, got %v", err)
	}
}

func TestValidateSkyConditionRejectsInvalidInput(t *testing.T) {
	tests := map[string]func(*forecast.SkyCondition){
		"blank model":                 func(c *forecast.SkyCondition) { c.Model = "" },
		"blank grid":                  func(c *forecast.SkyCondition) { c.Grid = "" },
		"zero model run":              func(c *forecast.SkyCondition) { c.ModelRun = time.Time{} },
		"zero valid instant":          func(c *forecast.SkyCondition) { c.ValidInstant = time.Time{} },
		"blank code":                  func(c *forecast.SkyCondition) { c.Code = "" },
		"effective latitude too low":  func(c *forecast.SkyCondition) { c.EffectivePoint.Latitude = -90.1 },
		"effective latitude too high": func(c *forecast.SkyCondition) { c.EffectivePoint.Latitude = 90.1 },
		"effective longitude too low": func(c *forecast.SkyCondition) { c.EffectivePoint.Longitude = -180.1 },
		"effective longitude too high": func(c *forecast.SkyCondition) {
			c.EffectivePoint.Longitude = 180.1
		},
		"blank source field":   func(c *forecast.SkyCondition) { c.Provenance.SourceField = "" },
		"blank source version": func(c *forecast.SkyCondition) { c.Provenance.SourceVersion = "" },
	}

	for name, mutate := range tests {
		t.Run(name, func(t *testing.T) {
			condition := validSkyCondition()
			mutate(&condition)

			err := forecast.ValidateSkyCondition(condition)
			if err == nil {
				t.Fatalf("expected %q to be rejected", name)
			}
			var validationErr forecast.ArchiveValidationError
			if !errors.As(err, &validationErr) {
				t.Fatalf("expected an ArchiveValidationError, got %T: %v", err, err)
			}
		})
	}
}
