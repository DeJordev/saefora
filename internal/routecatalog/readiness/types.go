package readiness

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/DeJordev/saefora/internal/routecatalog"
	"github.com/DeJordev/saefora/internal/routecatalog/geography"
	"github.com/DeJordev/saefora/internal/routecatalog/gpx"
)

var (
	// ErrInvalidInput indicates that the provided evaluation parameters are invalid.
	ErrInvalidInput = errors.New("invalid readiness evaluation input")
	// ErrNotFound indicates that the requested route revision does not exist.
	ErrNotFound = errors.New("route revision not found")
	// ErrCorruptData indicates that private revision data cannot be decoded or verified.
	ErrCorruptData = errors.New("corrupt route revision data")
	// ErrSnapshotUnavailable indicates that private revision storage could not be read.
	ErrSnapshotUnavailable = errors.New("route revision storage is unavailable")
	// ErrGeographyUnavailable indicates that geographic assessment could not complete.
	ErrGeographyUnavailable = errors.New("geographic assessment is unavailable")
)

// Blocker describes one specific condition preventing human approval.
type Blocker struct {
	Field   string `json:"field"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

// Report contains the complete, actionable readiness assessment of a revision.
type Report struct {
	RouteID         uuid.UUID `json:"route_id"`
	RevisionNumber  int       `json:"revision_number"`
	Ready           bool      `json:"ready"`
	EvaluatedAt     time.Time `json:"evaluated_at"`
	BoundaryEdition string    `json:"boundary_edition,omitempty"`
	TrackIdentity   string    `json:"track_identity,omitempty"`
	// GeographicStatus is absent when invalid selected indices prevent a complete assessment.
	GeographicStatus geography.Status `json:"geographic_status,omitempty"`
	GeographicReason geography.Reason `json:"geographic_reason,omitempty"`
	Affected         string           `json:"affected,omitempty"`
	Blockers         []Blocker        `json:"blockers"`
}

// Input provides the parameters required to evaluate a revision's readiness.
type Input struct {
	RouteID        uuid.UUID
	RevisionNumber int
	EvaluatedAt    time.Time
	ManualFinding  *geography.ManualFinding
}

// StoredPoint represents one stored evaluation point for snapshot reading.
// Altitude fields are part of the revision content that review decisions
// digest; readiness itself does not require them.
type StoredPoint struct {
	Ordinal                 int
	GPXIndex                int
	GPXElevationMeters      *float64
	EditorialAltitudeMeters *float64
	EditorialAltitudeSource *string
}

// RevisionSnapshot is the internal private snapshot of a route revision.
type RevisionSnapshot struct {
	RouteID                     uuid.UUID
	RevisionNumber              int
	Source                      string
	RawGPX                      []byte
	Track                       []routecatalog.Coordinate
	DistanceMeters              float64
	CalculatedAscentMeters      *float64
	NameGL                      *string
	ShortDescriptionGL          *string
	NameES                      *string
	ShortDescriptionES          *string
	SpanishReviewStatus         *string
	Author                      *string
	RightsBasis                 *string
	RightsDescription           *string
	PublicAttribution           *string
	PermissionEvidenceReference *string
	RightsReviewedAt            *time.Time
	RightsReviewStatus          *string
	AccessReviewedAt            *time.Time
	AccessReviewStatus          *string
	PermissionExpiresAt         *time.Time
	IntendedDurationMinutes     *int
	EditorialAscentMeters       *float64
	EditorialAscentSource       *string
	Points                      []StoredPoint
}

// SnapshotReader defines the consumer-owned read boundary for route revisions.
type SnapshotReader interface {
	GetRevisionSnapshot(ctx context.Context, routeID uuid.UUID, revisionNumber int) (RevisionSnapshot, error)
}

// GeographicEvaluator defines the consumer-owned boundary for geographic assessment.
type GeographicEvaluator interface {
	Evaluate(ctx context.Context, track gpx.Track, pointIndices []int, manual *geography.ManualFinding) (geography.Result, error)
}
