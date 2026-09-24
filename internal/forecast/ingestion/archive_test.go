package ingestion_test

import (
	"errors"
	"fmt"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/DeJordev/saefora/internal/forecast"
	"github.com/DeJordev/saefora/internal/forecast/ingestion"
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

func validNumericAbsence() forecast.NumericAbsence {
	return forecast.NumericAbsence{
		Cause:          forecast.CauseSourceAbsent,
		SourceField:    "temperature",
		RequestedPoint: forecast.Point{Latitude: 43.2, Longitude: -8.5},
		ValidInstant:   time.Date(2026, 9, 21, 6, 0, 0, 0, time.UTC),
	}
}

func TestValidateNumericAbsenceAcceptsEveryKnownCause(t *testing.T) {
	for _, cause := range []forecast.AbsenceCause{
		forecast.CauseSourceAbsent,
		forecast.CauseNormalizationRejected,
		forecast.CauseUnprocessed,
	} {
		t.Run(string(cause), func(t *testing.T) {
			absence := validNumericAbsence()
			absence.Cause = cause
			if err := ingestion.ValidateNumericAbsence(absence); err != nil {
				t.Fatalf("expected cause %q to be accepted, got %v", cause, err)
			}
		})
	}
}

func TestValidateNumericAbsenceAcceptsTargetErrorWithBlankSourceField(t *testing.T) {
	absence := forecast.NumericAbsence{
		Cause:          forecast.CauseTargetError,
		RequestedPoint: forecast.Point{Latitude: 43.2, Longitude: -8.5},
		Detail:         "TARGET_ERROR",
	}
	if err := ingestion.ValidateNumericAbsence(absence); err != nil {
		t.Fatalf("expected target_error with a blank source field to be accepted, got %v", err)
	}
}

func TestValidateNumericAbsenceRejectsInvalidInput(t *testing.T) {
	tests := map[string]func(*forecast.NumericAbsence){
		"unrecognized cause":           func(a *forecast.NumericAbsence) { a.Cause = "not_a_real_cause" },
		"blank source field":           func(a *forecast.NumericAbsence) { a.SourceField = "" },
		"requested latitude too low":   func(a *forecast.NumericAbsence) { a.RequestedPoint.Latitude = -90.1 },
		"requested latitude too high":  func(a *forecast.NumericAbsence) { a.RequestedPoint.Latitude = 90.1 },
		"requested longitude too low":  func(a *forecast.NumericAbsence) { a.RequestedPoint.Longitude = -180.1 },
		"requested longitude too high": func(a *forecast.NumericAbsence) { a.RequestedPoint.Longitude = 180.1 },
	}

	for name, mutate := range tests {
		t.Run(name, func(t *testing.T) {
			absence := validNumericAbsence()
			mutate(&absence)

			err := ingestion.ValidateNumericAbsence(absence)
			if err == nil {
				t.Fatalf("expected %q to be rejected", name)
			}
			var validationErr ingestion.ArchiveValidationError
			if !errors.As(err, &validationErr) {
				t.Fatalf("expected an ArchiveValidationError, got %T: %v", err, err)
			}
		})
	}
}

func TestValidateNumericValueAcceptsValidInput(t *testing.T) {
	if err := ingestion.ValidateNumericValue(validNumericValue()); err != nil {
		t.Fatalf("expected valid value to be accepted, got %v", err)
	}
}

func TestValidateTargetRevisionIDRejectsNonPositiveValues(t *testing.T) {
	for _, revision := range []forecast.TargetRevisionID{0, -1} {
		t.Run(fmt.Sprintf("revision_%d", revision), func(t *testing.T) {
			err := ingestion.ValidateTargetRevisionID(revision)
			if err == nil {
				t.Fatalf("expected revision %d to be rejected", revision)
			}
			var validationErr ingestion.ArchiveValidationError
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

			err := ingestion.ValidateNumericValue(value)
			if err == nil {
				t.Fatalf("expected %q to be rejected", name)
			}
			var validationErr ingestion.ArchiveValidationError
			if !errors.As(err, &validationErr) {
				t.Fatalf("expected an ArchiveValidationError, got %T: %v", err, err)
			}
		})
	}
}

func TestValidateSkyConditionAcceptsValidInput(t *testing.T) {
	if err := ingestion.ValidateSkyCondition(validSkyCondition()); err != nil {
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

			err := ingestion.ValidateSkyCondition(condition)
			if err == nil {
				t.Fatalf("expected %q to be rejected", name)
			}
			var validationErr ingestion.ArchiveValidationError
			if !errors.As(err, &validationErr) {
				t.Fatalf("expected an ArchiveValidationError, got %T: %v", err, err)
			}
		})
	}
}

func validSolarDay() forecast.SolarDay {
	return forecast.SolarDay{
		Point:      forecast.Point{Latitude: 43.2, Longitude: -8.5},
		Date:       forecast.CivilDate{Year: 2026, Month: 9, Day: 21},
		Sunrise:    time.Date(2026, 9, 21, 6, 30, 0, 0, time.UTC),
		SolarNoon:  time.Date(2026, 9, 21, 12, 0, 0, 0, time.UTC),
		Sunset:     time.Date(2026, 9, 21, 18, 30, 0, 0, time.UTC),
		Duration:   12 * time.Hour,
		Provenance: forecast.Provenance{SourceField: "solar", SourceVersion: "v1"},
	}
}

func validSolarAbsence() forecast.SolarAbsence {
	return forecast.SolarAbsence{
		Cause: forecast.CauseSourceAbsent,
		Point: forecast.Point{Latitude: 43.2, Longitude: -8.5},
		Date:  forecast.CivilDate{Year: 2026, Month: 9, Day: 21},
	}
}

func TestValidateSolarDayAcceptsValidInput(t *testing.T) {
	if err := ingestion.ValidateSolarDay(validSolarDay()); err != nil {
		t.Fatalf("expected valid solar day to be accepted, got %v", err)
	}
}

func TestValidateSolarDayRejectsInvalidInput(t *testing.T) {
	tests := map[string]func(*forecast.SolarDay){
		"zero civil date":          func(d *forecast.SolarDay) { d.Date = forecast.CivilDate{} },
		"point latitude too low":   func(d *forecast.SolarDay) { d.Point.Latitude = -90.1 },
		"point latitude too high":  func(d *forecast.SolarDay) { d.Point.Latitude = 90.1 },
		"point longitude too low":  func(d *forecast.SolarDay) { d.Point.Longitude = -180.1 },
		"point longitude too high": func(d *forecast.SolarDay) { d.Point.Longitude = 180.1 },
		"negative duration":        func(d *forecast.SolarDay) { d.Duration = -time.Second },
		"blank source field":       func(d *forecast.SolarDay) { d.Provenance.SourceField = "" },
		"blank source version":     func(d *forecast.SolarDay) { d.Provenance.SourceVersion = "" },
	}

	for name, mutate := range tests {
		t.Run(name, func(t *testing.T) {
			day := validSolarDay()
			mutate(&day)

			err := ingestion.ValidateSolarDay(day)
			if err == nil {
				t.Fatalf("expected %q to be rejected", name)
			}
			var validationErr ingestion.ArchiveValidationError
			if !errors.As(err, &validationErr) {
				t.Fatalf("expected an ArchiveValidationError, got %T: %v", err, err)
			}
		})
	}
}

func TestValidateSolarAbsenceAcceptsEveryKnownCause(t *testing.T) {
	for _, cause := range []forecast.AbsenceCause{
		forecast.CauseSourceAbsent,
		forecast.CauseTargetError,
		forecast.CauseNormalizationRejected,
		forecast.CauseUnprocessed,
	} {
		t.Run(string(cause), func(t *testing.T) {
			absence := validSolarAbsence()
			absence.Cause = cause
			if err := ingestion.ValidateSolarAbsence(absence); err != nil {
				t.Fatalf("expected cause %q to be accepted, got %v", cause, err)
			}
		})
	}
}

func TestValidateSolarAbsenceAcceptsTargetErrorWithZeroCivilDate(t *testing.T) {
	absence := forecast.SolarAbsence{
		Cause:  forecast.CauseTargetError,
		Point:  forecast.Point{Latitude: 43.2, Longitude: -8.5},
		Detail: "TARGET_ERROR",
	}
	if err := ingestion.ValidateSolarAbsence(absence); err != nil {
		t.Fatalf("expected target_error with a zero civil date to be accepted, got %v", err)
	}
}

func TestValidateSolarAbsenceRejectsInvalidInput(t *testing.T) {
	tests := map[string]func(*forecast.SolarAbsence){
		"unrecognized cause":       func(a *forecast.SolarAbsence) { a.Cause = "not_a_real_cause" },
		"zero civil date":          func(a *forecast.SolarAbsence) { a.Date = forecast.CivilDate{} },
		"point latitude too low":   func(a *forecast.SolarAbsence) { a.Point.Latitude = -90.1 },
		"point latitude too high":  func(a *forecast.SolarAbsence) { a.Point.Latitude = 90.1 },
		"point longitude too low":  func(a *forecast.SolarAbsence) { a.Point.Longitude = -180.1 },
		"point longitude too high": func(a *forecast.SolarAbsence) { a.Point.Longitude = 180.1 },
	}

	for name, mutate := range tests {
		t.Run(name, func(t *testing.T) {
			absence := validSolarAbsence()
			mutate(&absence)

			err := ingestion.ValidateSolarAbsence(absence)
			if err == nil {
				t.Fatalf("expected %q to be rejected", name)
			}
			var validationErr ingestion.ArchiveValidationError
			if !errors.As(err, &validationErr) {
				t.Fatalf("expected an ArchiveValidationError, got %T: %v", err, err)
			}
		})
	}
}

// TestArchiveValidationNamesTheRejectedCoordinate pins each coordinate
// reason, with the "effective " prefix only for series items.
func TestArchiveValidationNamesTheRejectedCoordinate(t *testing.T) {
	value := validNumericValue()
	value.EffectivePoint.Longitude = 180.1
	day := validSolarDay()
	day.Point.Latitude = 90.1
	cases := map[string]struct {
		err  error
		want string
	}{
		"effective longitude": {ingestion.ValidateNumericValue(value), "effective longitude must be between -180 and 180"},
		"solar latitude":      {ingestion.ValidateSolarDay(day), "invalid forecast archive value: latitude must be between -90 and 90"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			if tc.err == nil || !strings.HasSuffix(tc.err.Error(), tc.want) {
				t.Fatalf("expected reason %q, got %v", tc.want, tc.err)
			}
		})
	}
}
