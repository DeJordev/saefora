package adminapp

import (
	"encoding/json"
	"strings"

	"github.com/google/uuid"

	"github.com/DeJordev/saefora/internal/routecatalog/duplicates"
)

// duplicateDecisionFile is the JSON decision copied from a complete
// `duplicates` report. The source revision, actor and decision time come
// from the command, never from the file.
type duplicateDecisionFile struct {
	Kind                 string          `json:"kind"`
	CandidateRouteIDs    []string        `json:"candidate_route_ids"`
	CandidateRevisionIDs []int64         `json:"candidate_revision_ids"`
	TargetRouteID        json.RawMessage `json:"target_route_id"`
	Reason               json.RawMessage `json:"reason"`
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
	in.DecisionKind = kind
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
		CandidateRouteIDs:    routeIDs,
		CandidateRevisionIDs: file.CandidateRevisionIDs,
	}, nil
}

func existingRouteInput(file duplicateDecisionFile, in duplicates.ResolutionInput) (duplicates.ResolutionInput, error) {
	if len(file.Reason) > 0 {
		return duplicates.ResolutionInput{}, fieldError("reason", "must be omitted for existing_route")
	}
	if len(file.TargetRouteID) == 0 || isJSONNull(file.TargetRouteID) {
		return duplicates.ResolutionInput{}, fieldError("target_route_id", "is required for existing_route")
	}
	var rawTarget string
	if json.Unmarshal(file.TargetRouteID, &rawTarget) != nil {
		return duplicates.ResolutionInput{}, fieldError("target_route_id", "has the wrong type")
	}
	target, err := uuid.Parse(rawTarget)
	if err != nil {
		return duplicates.ResolutionInput{}, fieldError("target_route_id", "must be a route UUID")
	}
	in.TargetRouteID = &target
	return in, nil
}

func distinctIdentityInput(file duplicateDecisionFile, in duplicates.ResolutionInput) (duplicates.ResolutionInput, error) {
	if len(file.TargetRouteID) > 0 {
		return duplicates.ResolutionInput{}, fieldError("target_route_id", "must be omitted for distinct_identity")
	}
	if len(file.Reason) == 0 || isJSONNull(file.Reason) {
		return duplicates.ResolutionInput{}, fieldError("reason", "is required for distinct_identity")
	}
	var reason string
	if json.Unmarshal(file.Reason, &reason) != nil {
		return duplicates.ResolutionInput{}, fieldError("reason", "has the wrong type")
	}
	if strings.TrimSpace(reason) == "" {
		return duplicates.ResolutionInput{}, fieldError("reason", "is required for distinct_identity")
	}
	in.Reason = &reason
	return in, nil
}
