package publication

import (
	"context"
	"math"
	"strings"

	"github.com/google/uuid"
)

// LiftSyncBlock lifts the manual block on the named withdrawal without
// changing the route's visibility. Repeating a lift returns the recorded
// decision. A revision without a block returns ErrNoSyncBlock.
func (uc *UseCase) LiftSyncBlock(ctx context.Context, in LiftSyncBlockInput) (LiftSyncBlockResult, error) {
	if in.RouteID == uuid.Nil || in.RevisionNumber < 1 || in.RevisionNumber > math.MaxInt32 ||
		!manualActor(in.Actor) || strings.TrimSpace(in.Reason) == "" {
		return LiftSyncBlockResult{}, ErrInvalidInput
	}
	at := uc.now()
	if at.IsZero() {
		return LiftSyncBlockResult{}, ErrInvalidInput
	}
	result, err := uc.store.LiftSyncBlock(ctx, in, at)
	if err != nil {
		return LiftSyncBlockResult{}, categorized(err)
	}
	return result, nil
}
