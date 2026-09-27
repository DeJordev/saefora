package duplicates

import (
	"context"
	"fmt"
	"math"
	"strings"

	"github.com/google/uuid"
)

// UseCase coordinates duplicate track detection and resolution decisions.
type UseCase struct {
	finder CandidateFinder
	store  ResolutionStore
}

// NewUseCase constructs a UseCase with the supplied candidate finder and resolution store.
func NewUseCase(finder CandidateFinder, store ResolutionStore) *UseCase {
	return &UseCase{
		finder: finder,
		store:  store,
	}
}

// Detect searches for exact and likely duplicate tracks for a given route revision.
func (u *UseCase) Detect(ctx context.Context, routeID uuid.UUID, revisionNumber int) (DetectionReport, error) {
	if routeID == uuid.Nil || revisionNumber <= 0 || revisionNumber > math.MaxInt32 {
		return DetectionReport{}, ErrInvalidInput
	}
	candidates, err := u.finder.FindCandidates(ctx, routeID, revisionNumber)
	if err != nil {
		return DetectionReport{}, fmt.Errorf("detect duplicate candidates: %w", err)
	}
	return DetectionReport{
		SubjectRouteID:        routeID,
		SubjectRevisionNumber: revisionNumber,
		Candidates:            candidates,
	}, nil
}

// Resolve validates and persists an editor's resolution for a duplicate match.
func (u *UseCase) Resolve(ctx context.Context, input ResolutionInput) (ResolutionResult, error) {
	if err := validateResolutionInput(input); err != nil {
		return ResolutionResult{}, err
	}
	return u.store.ResolveDuplicate(ctx, input)
}

func validateResolutionInput(in ResolutionInput) error {
	if in.SourceRouteID == uuid.Nil || in.SourceRevisionNumber <= 0 || in.SourceRevisionNumber > math.MaxInt32 {
		return ErrInvalidInput
	}
	if strings.TrimSpace(in.Actor) == "" || in.DecidedAt.IsZero() || len(in.CandidateRouteIDs) == 0 || len(in.CandidateRevisionIDs) == 0 {
		return ErrInvalidInput
	}
	switch in.DecisionKind {
	case DecisionKindExistingRoute:
		return validateExistingRouteDecision(in)
	case DecisionKindDistinctIdentity:
		return validateDistinctIdentityDecision(in)
	default:
		return ErrInvalidInput
	}
}

func validateExistingRouteDecision(in ResolutionInput) error {
	if in.Reason != nil {
		return ErrInvalidInput
	}
	if in.TargetRouteID == nil || *in.TargetRouteID == uuid.Nil {
		return ErrInvalidInput
	}
	targetID := *in.TargetRouteID
	if targetID == in.SourceRouteID {
		return ErrInvalidTargetRoute
	}
	for _, candID := range in.CandidateRouteIDs {
		if candID == targetID {
			return nil
		}
	}
	return ErrInvalidTargetRoute
}

func validateDistinctIdentityDecision(in ResolutionInput) error {
	if in.TargetRouteID != nil {
		return ErrInvalidInput
	}
	if in.Reason == nil || strings.TrimSpace(*in.Reason) == "" {
		return ErrInvalidInput
	}
	return nil
}
