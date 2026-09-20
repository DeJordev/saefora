package forecast

import (
	"errors"
	"time"
)

// TargetRevisionID identifies one immutable target-revision row: the
// exact-coordinate identity forecast-core archives against.
type TargetRevisionID int64

// TargetReference is one provenance reference's association with a target
// revision, current or past. forecast-core does not interpret
// SourceCapability or SourceReference (ADR 0029).
type TargetReference struct {
	SourceCapability string
	SourceReference  string
	Revision         TargetRevisionID
	Point            Point
	ValidFrom        time.Time
	ValidUntil       *time.Time // nil while this association is current
}

// Active reports whether this is the reference's current association.
func (r TargetReference) Active() bool { return r.ValidUntil == nil }

// TargetValidationError reports registration input rejected before any
// database I/O.
type TargetValidationError struct{ Reason string }

// Error implements error.
func (e TargetValidationError) Error() string { return "invalid forecast target: " + e.Reason }

// ErrTargetRevisionChangeNotSupported is returned by a TargetRegistry's
// Register when an already-active reference is registered again at a
// different coordinate. Coordinate changes are a revision transition, which
// this task does not implement (FC-11).
var ErrTargetRevisionChangeNotSupported = errors.New(
	"forecast: changing an active reference's coordinate is not supported yet (FC-11)")

// ValidateTargetInput rejects blank provenance and out-of-range WGS 84
// coordinates before any query. It is the entire coverage contract a
// forecast target's registration enforces: forecast-core has no declared
// provider coverage narrower than the WGS 84 range to check against (see the
// FC-09 task contract), and Galicia/editorial eligibility belongs to the
// source capability, never forecast-core.
func ValidateTargetInput(sourceCapability, sourceReference string, point Point) error {
	if sourceCapability == "" {
		return TargetValidationError{Reason: "source capability must not be blank"}
	}
	if sourceReference == "" {
		return TargetValidationError{Reason: "source reference must not be blank"}
	}
	// The negated range form (rather than lat < -90 || lat > 90) also rejects
	// NaN: every comparison against NaN is false, so the non-negated form
	// would let a NaN coordinate through.
	if !(point.Latitude >= -90 && point.Latitude <= 90) {
		return TargetValidationError{Reason: "latitude must be between -90 and 90"}
	}
	if !(point.Longitude >= -180 && point.Longitude <= 180) {
		return TargetValidationError{Reason: "longitude must be between -180 and 180"}
	}
	return nil
}
