package drafts

import (
	"time"

	"github.com/google/uuid"
)

// Patch represents an optional field in an edit request.
// If Specified is false, the field is omitted (keep existing value).
// If Specified is true and Value is nil, the field is cleared to null.
// If Specified is true and Value is non-nil, the field is set to *Value.
type Patch[T any] struct {
	Specified bool
	Value     *T
}

// Keep returns an omitted patch that leaves the stored value unchanged.
func Keep[T any]() Patch[T] { return Patch[T]{Specified: false} }

// Clear returns a patch that explicitly clears the optional field.
func Clear[T any]() Patch[T] { return Patch[T]{Specified: true, Value: nil} }

// Set returns a patch that sets the field to val.
func Set[T any](val T) Patch[T] { return Patch[T]{Specified: true, Value: &val} }

// EditorialAltitude provides a finite, non-negative replacement altitude and its rationale.
type EditorialAltitude struct {
	AltitudeMeters float64
	Source         string
}

// PointSelection specifies a GPX track point by index and optional editorial altitude.
type PointSelection struct {
	GPXIndex          int
	EditorialAltitude *EditorialAltitude
}

// EditInput carries the fields to update on an existing private draft revision.
type EditInput struct {
	RouteID        uuid.UUID
	RevisionNumber int

	Source *string

	NameGL             Patch[string]
	ShortDescriptionGL Patch[string]
	NameES             Patch[string]
	ShortDescriptionES Patch[string]
	SpanishReviewed    *bool

	Author                      Patch[string]
	RightsBasis                 Patch[string]
	RightsDescription           Patch[string]
	PublicAttribution           Patch[string]
	PermissionEvidenceReference Patch[string]
	RightsReviewedAt            Patch[time.Time]
	RightsReviewStatus          Patch[string]
	AccessReviewedAt            Patch[time.Time]
	AccessReviewStatus          Patch[string]
	PermissionExpiresAt         Patch[time.Time]

	IntendedDurationMinutes Patch[int]
	EditorialAscentMeters   Patch[float64]
	EditorialAscentSource   Patch[string]

	Points *[]PointSelection
}
