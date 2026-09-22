// Package ingestion owns one-target forecast normalization and archiving.
package ingestion

import (
	"context"
	"math"
	"time"

	"github.com/DeJordev/saefora/internal/forecast"
)

// ArchiveValidationError reports archive input rejected before any database
// I/O.
type ArchiveValidationError struct{ Reason string }

// Error implements error.
func (e ArchiveValidationError) Error() string {
	return "invalid forecast archive value: " + e.Reason
}

// ValidateTargetRevisionID rejects an archive target revision that cannot
// identify a persisted target-revision row.
func ValidateTargetRevisionID(revision forecast.TargetRevisionID) error {
	if revision <= 0 {
		return ArchiveValidationError{Reason: "target revision must be positive"}
	}
	return nil
}

// ValueStore persists the longitudinal normalized forecast archive
// (SPEC.md "Normalized archive"/"Missing data"; ADR 0032, ADR 0036).
// Storing the same target revision/run/model/grid/variable/unit/effective-
// point/valid-instant with an identical value or code changes no row; a
// differing value or code at the same key replaces it in place (latest
// value/cause wins).
type ValueStore interface {
	// StoreValue persists value against revision. corrected is true only
	// when a differing value already existed at the same series identity
	// (ADR 0036); it is false for both a first-time insert and a no-op
	// identical replay.
	StoreValue(ctx context.Context, revision forecast.TargetRevisionID, value forecast.NumericValue) (corrected bool, err error)
	// StoreSkyCondition persists condition against revision. corrected is
	// true only when a differing code already existed at the same series
	// identity.
	StoreSkyCondition(ctx context.Context, revision forecast.TargetRevisionID, condition forecast.SkyCondition) (corrected bool, err error)
	// StoreAbsence persists one explicit, known-cause gap against revision.
	// model, grid and modelRun describe the response the absence was
	// observed in; modelRun is the zero time.Time when no sibling value or
	// sky condition in that response confirmed a run instant.
	StoreAbsence(ctx context.Context, revision forecast.TargetRevisionID, model, grid string, modelRun time.Time, absence forecast.NumericAbsence) error
	// StoreSolarDay persists day against revision, keyed by its civil date.
	// A later call for the same target revision/date replaces the row in
	// place when any field differs (latest wins, mirroring StoreValue); it
	// is not counted as a correction (SPEC.md defines correction only for
	// model-run values, ADR 0036).
	StoreSolarDay(ctx context.Context, revision forecast.TargetRevisionID, day forecast.SolarDay) error
	// StoreSolarAbsence persists one explicit, known-cause gap in place of a
	// forecast.SolarDay, replacing a prior cause/detail at the same key in place.
	StoreSolarAbsence(ctx context.Context, revision forecast.TargetRevisionID, absence forecast.SolarAbsence) error
}

// ValidateNumericValue rejects incomplete input, an out-of-range effective
// point, or a non-finite Value, before any database I/O.
func ValidateNumericValue(value forecast.NumericValue) error {
	if err := validateSeriesIdentity(value.Model, value.Grid, value.ModelRun, value.ValidInstant, value.EffectivePoint, value.Provenance); err != nil {
		return err
	}
	if value.Variable == "" {
		return ArchiveValidationError{Reason: "variable must not be blank"}
	}
	if value.Unit == "" {
		return ArchiveValidationError{Reason: "unit must not be blank"}
	}
	if math.IsNaN(value.Value) || math.IsInf(value.Value, 0) {
		return ArchiveValidationError{Reason: "value must be finite"}
	}
	return nil
}

// ValidateSkyCondition rejects incomplete input or an out-of-range
// effective point, before any database I/O.
func ValidateSkyCondition(condition forecast.SkyCondition) error {
	if err := validateSeriesIdentity(condition.Model, condition.Grid, condition.ModelRun, condition.ValidInstant, condition.EffectivePoint, condition.Provenance); err != nil {
		return err
	}
	if condition.Code == "" {
		return ArchiveValidationError{Reason: "code must not be blank"}
	}
	return nil
}

// validateSeriesIdentity checks the fields forecast.NumericValue and forecast.SkyCondition
// share as part of the archive's series identity (SPEC.md "Normalized
// archive").
func validateSeriesIdentity(model, grid string, modelRun, validInstant time.Time, effectivePoint forecast.Point, provenance forecast.Provenance) error {
	if model == "" {
		return ArchiveValidationError{Reason: "model must not be blank"}
	}
	if grid == "" {
		return ArchiveValidationError{Reason: "grid must not be blank"}
	}
	if modelRun.IsZero() {
		return ArchiveValidationError{Reason: "model run must not be zero"}
	}
	if validInstant.IsZero() {
		return ArchiveValidationError{Reason: "valid instant must not be zero"}
	}
	// The negated range form also rejects NaN, matching ValidateTargetInput.
	if !(effectivePoint.Latitude >= -90 && effectivePoint.Latitude <= 90) {
		return ArchiveValidationError{Reason: "effective latitude must be between -90 and 90"}
	}
	if !(effectivePoint.Longitude >= -180 && effectivePoint.Longitude <= 180) {
		return ArchiveValidationError{Reason: "effective longitude must be between -180 and 180"}
	}
	if provenance.SourceField == "" {
		return ArchiveValidationError{Reason: "provenance source field must not be blank"}
	}
	if provenance.SourceVersion == "" {
		return ArchiveValidationError{Reason: "provenance source version must not be blank"}
	}
	return nil
}

// ValidateNumericAbsence rejects an absence with an unrecognized cause, an
// out-of-range requested point, or a blank SourceField for any cause other
// than forecast.CauseTargetError (the only cause describing a whole requested point
// rather than one source field), before any database I/O.
func ValidateNumericAbsence(absence forecast.NumericAbsence) error {
	switch absence.Cause {
	case forecast.CauseSourceAbsent, forecast.CauseTargetError, forecast.CauseNormalizationRejected, forecast.CauseUnprocessed:
	default:
		return ArchiveValidationError{Reason: "absence cause is not recognized"}
	}
	if absence.SourceField == "" && absence.Cause != forecast.CauseTargetError {
		return ArchiveValidationError{Reason: "source field must not be blank outside target_error"}
	}
	if !(absence.RequestedPoint.Latitude >= -90 && absence.RequestedPoint.Latitude <= 90) {
		return ArchiveValidationError{Reason: "requested latitude must be between -90 and 90"}
	}
	if !(absence.RequestedPoint.Longitude >= -180 && absence.RequestedPoint.Longitude <= 180) {
		return ArchiveValidationError{Reason: "requested longitude must be between -180 and 180"}
	}
	return nil
}

// ValidateSolarDay rejects a zero Date, an out-of-range forecast.Point, or an
// incomplete forecast.Provenance, before any database I/O. Unlike forecast.NumericValue, a
// forecast.SolarDay carries no Model/Grid/ModelRun (ADR 0033).
func ValidateSolarDay(day forecast.SolarDay) error {
	if err := validatePoint(day.Point); err != nil {
		return err
	}
	if day.Date == (forecast.CivilDate{}) {
		return ArchiveValidationError{Reason: "civil date must not be zero"}
	}
	if day.Duration < 0 {
		return ArchiveValidationError{Reason: "duration must not be negative"}
	}
	if day.Provenance.SourceField == "" {
		return ArchiveValidationError{Reason: "provenance source field must not be blank"}
	}
	if day.Provenance.SourceVersion == "" {
		return ArchiveValidationError{Reason: "provenance source version must not be blank"}
	}
	return nil
}

// ValidateSolarAbsence rejects an absence with an unrecognized cause, an
// out-of-range forecast.Point, or a zero Date for any cause other than
// forecast.CauseTargetError (the only cause describing a whole requested point
// rather than one civil date), before any database I/O.
func ValidateSolarAbsence(absence forecast.SolarAbsence) error {
	switch absence.Cause {
	case forecast.CauseSourceAbsent, forecast.CauseTargetError, forecast.CauseNormalizationRejected, forecast.CauseUnprocessed:
	default:
		return ArchiveValidationError{Reason: "absence cause is not recognized"}
	}
	if err := validatePoint(absence.Point); err != nil {
		return err
	}
	if absence.Date == (forecast.CivilDate{}) && absence.Cause != forecast.CauseTargetError {
		return ArchiveValidationError{Reason: "civil date must not be zero outside target_error"}
	}
	return nil
}

// validatePoint rejects a forecast.Point outside the WGS 84 range. The negated range
// form also rejects NaN, matching validateSeriesIdentity.
func validatePoint(point forecast.Point) error {
	if !(point.Latitude >= -90 && point.Latitude <= 90) {
		return ArchiveValidationError{Reason: "latitude must be between -90 and 90"}
	}
	if !(point.Longitude >= -180 && point.Longitude <= 180) {
		return ArchiveValidationError{Reason: "longitude must be between -180 and 180"}
	}
	return nil
}
