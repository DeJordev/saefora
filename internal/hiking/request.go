package hiking

import (
	"fmt"
	"math"
)

// Hours is a whole number of hours.
type Hours int

// Duration limits of a request, inclusive.
const (
	// MinDuration is the shortest duration a request may ask for.
	MinDuration Hours = 1
	// MaxDuration is the longest duration a request may ask for.
	MaxDuration Hours = 12
)

// Point count limits of a request, inclusive.
const (
	// MinPoints is the fewest evaluation points a request may name.
	MinPoints = 1
	// MaxPoints is the most evaluation points a request may name.
	MaxPoints = 5
)

// Altitude limits of an evaluation point in metres, inclusive.
const (
	// MinAltitude is the lowest altitude a point may carry.
	MinAltitude = -500.0
	// MaxAltitude is the highest altitude a point may carry.
	MaxAltitude = 9000.0
)

// TargetRevisionID identifies a monitored forecast target revision.
type TargetRevisionID int64

// Coordinate is a WGS 84 position in decimal degrees.
type Coordinate struct {
	Latitude  float64
	Longitude float64
}

// PointSource names where an evaluation point's forecast comes from.
type PointSource string

const (
	// SourceTargetRevision reads a monitored target revision's archived
	// forecast.
	SourceTargetRevision PointSource = "target_revision"
	// SourceCoordinate queries the forecast for one ad-hoc coordinate.
	SourceCoordinate PointSource = "coordinate"
)

// PointRequest is one evaluation point as the caller supplies it. Exactly the
// field matching Source is read; Altitude is optional.
type PointRequest struct {
	Source         PointSource
	TargetRevision TargetRevisionID
	Coordinate     Coordinate
	Altitude       *float64 // metres; nil when unknown
}

// Request asks for the candidate windows of Duration over Points, in caller
// order.
type Request struct {
	Duration Hours
	Points   []PointRequest
}

// Validate reports the first rule the request violates, or nil. Rules are
// checked in a fixed order: duration, point count, each point in caller
// order, then the point set as a whole (one source, at most one coordinate,
// no repeated target revision). The error is a ValidationError.
func (r Request) Validate() error {
	if r.Duration < MinDuration || r.Duration > MaxDuration {
		return requestError(FieldDuration, ReasonOutOfRange)
	}
	if len(r.Points) < MinPoints || len(r.Points) > MaxPoints {
		return requestError(FieldPoints, ReasonOutOfRange)
	}
	for index, point := range r.Points {
		if err := point.validate(index); err != nil {
			return err
		}
	}
	return validatePointSet(r.Points)
}

func (p PointRequest) validate(index int) error {
	switch {
	case p.Source != SourceTargetRevision && p.Source != SourceCoordinate:
		return pointError(FieldPoint, index, ReasonUnknownSource)
	case p.Source == SourceTargetRevision && p.TargetRevision <= 0:
		return pointError(FieldPoint, index, ReasonInvalidTargetRevision)
	case p.Altitude == nil:
		return nil
	case math.IsNaN(*p.Altitude) || math.IsInf(*p.Altitude, 0):
		return pointError(FieldAltitude, index, ReasonNotFinite)
	case *p.Altitude < MinAltitude || *p.Altitude > MaxAltitude:
		return pointError(FieldAltitude, index, ReasonOutOfRange)
	}
	return nil
}

// validatePointSet applies the cross-point rules to points that each passed
// their own rules.
func validatePointSet(points []PointRequest) error {
	source := points[0].Source
	for _, point := range points[1:] {
		if point.Source != source {
			return requestError(FieldPoints, ReasonMixedSources)
		}
	}
	if source == SourceCoordinate {
		if len(points) > 1 {
			return requestError(FieldPoints, ReasonTooManyCoordinates)
		}
		return nil
	}
	seen := make(map[TargetRevisionID]struct{}, len(points))
	for _, point := range points {
		if _, repeated := seen[point.TargetRevision]; repeated {
			return requestError(FieldPoints, ReasonDuplicateTargetRevision)
		}
		seen[point.TargetRevision] = struct{}{}
	}
	return nil
}

// ValidationField names the request field a ValidationError is about.
type ValidationField string

const (
	// FieldDuration is the request duration.
	FieldDuration ValidationField = "duration"
	// FieldPoints is the point list as a whole.
	FieldPoints ValidationField = "points"
	// FieldPoint is one point, identified by the error's Index.
	FieldPoint ValidationField = "point"
	// FieldAltitude is one point's altitude, identified by the error's
	// Index.
	FieldAltitude ValidationField = "altitude"
)

// ValidationReason is the stable code of a violated rule.
type ValidationReason string

const (
	// ReasonOutOfRange means a number or count is outside its limits.
	ReasonOutOfRange ValidationReason = "out_of_range"
	// ReasonNotFinite means an altitude is NaN or infinite.
	ReasonNotFinite ValidationReason = "not_finite"
	// ReasonUnknownSource means a point names no known PointSource.
	ReasonUnknownSource ValidationReason = "unknown_source"
	// ReasonWrongSource means the point uses a source unsupported by this use case.
	ReasonWrongSource ValidationReason = "wrong_source"
	// ReasonInvalidTargetRevision means a target revision is not positive.
	ReasonInvalidTargetRevision ValidationReason = "invalid_target_revision"
	// ReasonMixedSources means the points name different sources.
	ReasonMixedSources ValidationReason = "mixed_sources"
	// ReasonTooManyCoordinates means a coordinate request has more than one
	// point.
	ReasonTooManyCoordinates ValidationReason = "too_many_coordinates"
	// ReasonDuplicateTargetRevision means a target revision is repeated.
	ReasonDuplicateTargetRevision ValidationReason = "duplicate_target_revision"
)

// ValidationError reports a request rejected before any forecast read. It
// carries codes and an index only, never a supplied coordinate or altitude.
type ValidationError struct {
	Field  ValidationField
	Index  int // caller position for FieldPoint and FieldAltitude, else -1
	Reason ValidationReason
}

// Error implements error.
func (e ValidationError) Error() string {
	if e.Index >= 0 {
		return fmt.Sprintf("invalid hiking request: %s[%d]: %s", e.Field, e.Index, e.Reason)
	}
	return fmt.Sprintf("invalid hiking request: %s: %s", e.Field, e.Reason)
}

func requestError(field ValidationField, reason ValidationReason) ValidationError {
	return ValidationError{Field: field, Index: -1, Reason: reason}
}

func pointError(field ValidationField, index int, reason ValidationReason) ValidationError {
	return ValidationError{Field: field, Index: index, Reason: reason}
}
