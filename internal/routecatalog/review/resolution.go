package review

import (
	"slices"

	"github.com/google/uuid"

	"github.com/DeJordev/saefora/internal/routecatalog/duplicates"
)

// resolutionCovers reports whether a linked RC-08 resolution still resolves
// exactly the current candidates of a revision under routeID.
//
// On the source side of a distinct-identity decision the current candidates
// must equal the recorded ones. A revision prepared under the chosen target
// route no longer sees the target's own revisions, but sees the consumed
// source revision instead; every other recorded candidate still counts, and
// any newly discovered match makes the resolution stale.
func resolutionCovers(res DuplicateResolution, routeID uuid.UUID, candidates []duplicates.Candidate) bool {
	routes, revisions, ok := expectedCandidates(res, routeID)
	if !ok {
		return false
	}
	var currentRoutes []uuid.UUID
	var currentRevisions []int64
	for _, candidate := range candidates {
		currentRoutes = append(currentRoutes, candidate.RouteID)
		currentRevisions = append(currentRevisions, candidate.MatchedRevisionIDs...)
	}
	return sameSet(routes, currentRoutes) && sameSet(revisions, currentRevisions)
}

func expectedCandidates(res DuplicateResolution, routeID uuid.UUID) ([]uuid.UUID, []int64, bool) {
	switch {
	case res.Kind == duplicates.DecisionKindDistinctIdentity && res.SourceRouteID == routeID:
		return res.CandidateRouteIDs, revisionIDs(res.CandidateRevisions), true
	case res.Kind == duplicates.DecisionKindExistingRoute && res.TargetRouteID != nil && *res.TargetRouteID == routeID:
		routes := []uuid.UUID{res.SourceRouteID}
		for _, id := range res.CandidateRouteIDs {
			if id != routeID {
				routes = append(routes, id)
			}
		}
		revisions := []int64{res.SourceRevisionID}
		for _, candidate := range res.CandidateRevisions {
			if candidate.RouteID != routeID {
				revisions = append(revisions, candidate.RevisionID)
			}
		}
		return routes, revisions, true
	default:
		return nil, nil, false
	}
}

func revisionIDs(candidates []CandidateRevision) []int64 {
	ids := make([]int64, len(candidates))
	for i, candidate := range candidates {
		ids[i] = candidate.RevisionID
	}
	return ids
}

func sameSet[T comparable](want, got []T) bool {
	if len(want) != len(got) {
		return false
	}
	remaining := slices.Clone(want)
	for _, item := range got {
		index := slices.Index(remaining, item)
		if index < 0 {
			return false
		}
		remaining = slices.Delete(remaining, index, index+1)
	}
	return true
}
