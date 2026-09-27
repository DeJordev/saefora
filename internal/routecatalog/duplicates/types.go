package duplicates

import (
	"time"

	"github.com/google/uuid"
)

// MatchKind classifies the degree of similarity between two tracks.
type MatchKind string

const (
	// MatchKindExact represents identical ordered geometry, including reverse order.
	MatchKindExact MatchKind = "exact"

	// MatchKindLikely represents essentially the same complete path despite resampling or GPS deviations.
	MatchKindLikely MatchKind = "likely"
)

// Candidate describes a matching route identity and its matched revisions.
type Candidate struct {
	RouteID                uuid.UUID
	MatchedRevisionIDs     []int64
	MatchedRevisionNumbers []int
	MatchKind              MatchKind
	RouteTitle             *string
	IsPublished            bool
}

// DetectionReport contains the outcome of searching for duplicate tracks.
type DetectionReport struct {
	SubjectRouteID        uuid.UUID
	SubjectRevisionNumber int
	Candidates            []Candidate
}

// DecisionKind represents the editorial decision taken for a duplicate match.
type DecisionKind string

const (
	// DecisionKindExistingRoute creates a new revision on the chosen matching route.
	DecisionKindExistingRoute DecisionKind = "existing_route"

	// DecisionKindDistinctIdentity retains the draft as a separate route with recorded rationale.
	DecisionKindDistinctIdentity DecisionKind = "distinct_identity"
)

// ResolutionInput supplies the parameters for recording an editor's duplicate resolution.
type ResolutionInput struct {
	SourceRouteID        uuid.UUID
	SourceRevisionNumber int
	DecisionKind         DecisionKind
	Actor                string
	DecidedAt            time.Time
	CandidateRouteIDs    []uuid.UUID
	CandidateRevisionIDs []int64
	TargetRouteID        *uuid.UUID
	Reason               *string
}

// ResolutionResult reports the committed resolution.
type ResolutionResult struct {
	DecisionID           int64
	DecisionKind         DecisionKind
	SourceRouteID        uuid.UUID
	SourceRevisionNumber int
	NewRouteID           *uuid.UUID
	NewRevisionNumber    *int
	NewRevisionID        *int64
}
