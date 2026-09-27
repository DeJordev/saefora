package adminapp

import (
	"strings"

	"github.com/google/uuid"

	"github.com/DeJordev/saefora/internal/routecatalog/duplicates"
)

// duplicateDecisionFile is the JSON decision copied from a complete
// `duplicates` report. The source revision, actor and decision time come
// from the command, never from the file.
type duplicateDecisionFile struct {
	Kind                 string   `json:"kind"`
	CandidateRouteIDs    []string `json:"candidate_route_ids"`
	CandidateRevisionIDs []int64  `json:"candidate_revision_ids"`
	TargetRouteID        *string  `json:"target_route_id"`
	Reason               *string  `json:"reason"`
}

// readDuplicateDecision decodes the decision at path into a resolution input
// holding the decision kind, candidate sets and its kind-specific field.
func readDuplicateDecision(path string) (duplicates.ResolutionInput, error) {
	var file duplicateDecisionFile
	if err := readJSONFile(path, &file); err != nil {
		return duplicates.ResolutionInput{}, err
	}
	kind := duplicates.DecisionKind(file.Kind)
	if kind != duplicates.DecisionKindExistingRoute && kind != duplicates.DecisionKindDistinctIdentity {
		return duplicates.ResolutionInput{}, fieldError("kind", `must be "existing_route" or "distinct_identity"`)
	}
	in, err := candidateSets(file)
	if err != nil {
		return duplicates.ResolutionInput{}, err
	}
	if kind == duplicates.DecisionKindExistingRoute {
		return existingRouteInput(file, in)
	}
	return distinctIdentityInput(file, in)
}

func candidateSets(file duplicateDecisionFile) (duplicates.ResolutionInput, error) {
	if len(file.CandidateRouteIDs) == 0 {
		return duplicates.ResolutionInput{}, fieldError("candidate_route_ids", "must list the reported candidate routes")
	}
	if len(file.CandidateRevisionIDs) == 0 {
		return duplicates.ResolutionInput{}, fieldError("candidate_revision_ids", "must list the reported candidate revisions")
	}
	routeIDs := make([]uuid.UUID, len(file.CandidateRouteIDs))
	for i, raw := range file.CandidateRouteIDs {
		id, err := uuid.Parse(raw)
		if err != nil {
			return duplicates.ResolutionInput{}, fieldError("candidate_route_ids", "must contain route UUIDs")
		}
		routeIDs[i] = id
	}
	return duplicates.ResolutionInput{
		DecisionKind:         duplicates.DecisionKind(file.Kind),
		CandidateRouteIDs:    routeIDs,
		CandidateRevisionIDs: file.CandidateRevisionIDs,
	}, nil
}

func existingRouteInput(file duplicateDecisionFile, in duplicates.ResolutionInput) (duplicates.ResolutionInput, error) {
	if file.Reason != nil {
		return duplicates.ResolutionInput{}, fieldError("reason", "must be omitted for existing_route")
	}
	if file.TargetRouteID == nil {
		return duplicates.ResolutionInput{}, fieldError("target_route_id", "is required for existing_route")
	}
	target, err := uuid.Parse(*file.TargetRouteID)
	if err != nil {
		return duplicates.ResolutionInput{}, fieldError("target_route_id", "must be a route UUID")
	}
	in.TargetRouteID = &target
	return in, nil
}

func distinctIdentityInput(file duplicateDecisionFile, in duplicates.ResolutionInput) (duplicates.ResolutionInput, error) {
	if file.TargetRouteID != nil {
		return duplicates.ResolutionInput{}, fieldError("target_route_id", "must be omitted for distinct_identity")
	}
	if file.Reason == nil || strings.TrimSpace(*file.Reason) == "" {
		return duplicates.ResolutionInput{}, fieldError("reason", "is required for distinct_identity")
	}
	in.Reason = file.Reason
	return in, nil
}
