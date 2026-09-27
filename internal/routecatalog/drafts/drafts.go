package drafts

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/DeJordev/saefora/internal/routecatalog"
	"github.com/DeJordev/saefora/internal/routecatalog/gpx"
)

// ImportInput contains the raw GPX payload and source description to import.
type ImportInput struct {
	RawGPX []byte
	Source string
}

// ImportResult identifies the created route and its initial revision.
type ImportResult struct {
	RouteID        uuid.UUID
	RevisionID     int64
	RevisionNumber int
}

// AltitudeProvenance identifies the origin of an evaluation point's altitude.
type AltitudeProvenance string

const (
	ProvenanceNone      AltitudeProvenance = "none"
	ProvenanceGPX       AltitudeProvenance = "gpx"
	ProvenanceEditorial AltitudeProvenance = "editorial"
)

// EvaluationPoint represents one representative evaluation point along the track.
type EvaluationPoint struct {
	Ordinal            int
	GPXIndex           int
	Coordinate         routecatalog.Coordinate
	AltitudeMeters     *float64
	AltitudeProvenance AltitudeProvenance
	AltitudeSource     *string
}

// Draft represents a private route draft revision for administrative inspection.
// It deliberately does not contain raw GPX bytes or private rights evidence
// to protect private data.
type Draft struct {
	RouteID                uuid.UUID
	RevisionID             int64
	RevisionNumber         int
	Source                 string
	Track                  []routecatalog.Coordinate
	DistanceMeters         float64
	CalculatedAscentMeters *float64
	CreatedAt              time.Time

	NameGL              *string
	ShortDescriptionGL  *string
	NameES              *string
	ShortDescriptionES  *string
	SpanishReviewStatus *string

	Author              *string
	RightsBasis         *string
	RightsDescription   *string
	PublicAttribution   *string
	RightsReviewedAt    *time.Time
	RightsReviewStatus  *string
	AccessReviewedAt    *time.Time
	AccessReviewStatus  *string
	PermissionExpiresAt *time.Time

	IntendedDurationMinutes *int
	EditorialAscentMeters   *float64
	EditorialAscentSource   *string

	Points []EvaluationPoint
}

// CreateParams provides the parsed track and raw bytes to persist for a draft.
type CreateParams struct {
	RouteID                uuid.UUID
	Source                 string
	RawGPX                 []byte
	Coordinates            []routecatalog.Coordinate
	DistanceMeters         float64
	CalculatedAscentMeters *float64
}

// StoredPoint is the database representation of a selected evaluation point.
type StoredPoint struct {
	Ordinal                 int
	GPXIndex                int
	GPXElevationMeters      *float64
	EditorialAltitudeMeters *float64
	EditorialAltitudeSource *string
}

// StoredRevisionForUpdate contains stored draft fields needed to apply edits.
type StoredRevisionForUpdate struct {
	RevisionID                  int64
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
	CurrentPublicRevisionID     *int64
	EditorialState              routecatalog.EditorialState
	Points                      []StoredPoint
}

// UpdateEditorialParams carries the validated fields to write in one transaction.
// DeriveRevision writes them to a new private draft revision of the same
// route, copied from RevisionID and linked to it, instead of in place.
type UpdateEditorialParams struct {
	RevisionID                  int64
	DeriveRevision              bool
	Source                      string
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

	ReplacePoints bool
	Points        []StoredPoint
}

// Store defines the persistence contract required by the drafts use case.
type Store interface {
	CreateDraft(ctx context.Context, params CreateParams) (ImportResult, error)
	GetDraft(ctx context.Context, routeID uuid.UUID, revisionNumber int) (Draft, error)
	// EditDraft locks the revision, resolves the edit and returns the number of
	// the revision the edit was written to.
	EditDraft(ctx context.Context, routeID uuid.UUID, revisionNumber int, resolve func(StoredRevisionForUpdate) (UpdateEditorialParams, error)) (int, error)
}

// UseCase coordinates importing and inspecting private route drafts.
type UseCase struct {
	store Store
}

// NewUseCase constructs a UseCase backed by the provided Store.
func NewUseCase(store Store) *UseCase {
	return &UseCase{store: store}
}

// Import parses the supplied GPX, validates the source description, and
// persists the route and revision 1 atomically.
func (uc *UseCase) Import(ctx context.Context, input ImportInput) (ImportResult, error) {
	if strings.TrimSpace(input.Source) == "" {
		return ImportResult{}, ErrBlankSource
	}

	track, err := gpx.Parse(input.RawGPX)
	if err != nil {
		return ImportResult{}, err
	}

	coords := make([]routecatalog.Coordinate, len(track.Points))
	for i, pt := range track.Points {
		coords[i] = routecatalog.Coordinate{
			Latitude:  pt.Latitude,
			Longitude: pt.Longitude,
		}
	}

	params := CreateParams{
		RouteID:                uuid.New(),
		Source:                 input.Source,
		RawGPX:                 input.RawGPX,
		Coordinates:            coords,
		DistanceMeters:         track.DistanceMeters,
		CalculatedAscentMeters: track.CalculatedAscentMeters,
	}

	result, err := uc.store.CreateDraft(ctx, params)
	if err != nil {
		return ImportResult{}, fmt.Errorf("persist route draft: %w", err)
	}

	return result, nil
}

// Get retrieves a draft revision by its route UUID and revision number. A
// revision number outside the stored INTEGER range is rejected before querying,
// so it can never be narrowed into another revision's number.
func (uc *UseCase) Get(ctx context.Context, routeID uuid.UUID, revisionNumber int) (Draft, error) {
	if revisionNumber <= 0 || revisionNumber > math.MaxInt32 {
		return Draft{}, ErrInvalidRevisionNumber
	}
	return uc.store.GetDraft(ctx, routeID, revisionNumber)
}
