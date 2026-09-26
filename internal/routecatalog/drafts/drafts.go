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

// Draft represents a private route draft revision for administrative inspection.
// It deliberately does not contain raw GPX bytes to protect private file data.
type Draft struct {
	RouteID                uuid.UUID
	RevisionID             int64
	RevisionNumber         int
	Source                 string
	Track                  []routecatalog.Coordinate
	DistanceMeters         float64
	CalculatedAscentMeters *float64
	CreatedAt              time.Time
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

// Store defines the persistence contract required by the drafts use case.
type Store interface {
	CreateDraft(ctx context.Context, params CreateParams) (ImportResult, error)
	GetDraft(ctx context.Context, routeID uuid.UUID, revisionNumber int) (Draft, error)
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
