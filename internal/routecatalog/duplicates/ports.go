package duplicates

import (
	"context"

	"github.com/google/uuid"
)

// CandidateFinder searches for duplicate track candidates of a route revision.
type CandidateFinder interface {
	FindCandidates(ctx context.Context, routeID uuid.UUID, revisionNumber int) ([]Candidate, error)
}

// ResolutionStore persists duplicate resolutions and applies atomic state transitions.
type ResolutionStore interface {
	ResolveDuplicate(ctx context.Context, input ResolutionInput) (ResolutionResult, error)
}
