package review

import (
	"context"

	"github.com/google/uuid"

	"github.com/DeJordev/saefora/internal/routecatalog"
)

// CorrectInput identifies the rejected revision to correct.
type CorrectInput struct {
	RouteID        uuid.UUID
	RevisionNumber int
}

// Correction identifies the new draft prepared from a rejected revision.
type Correction struct {
	RouteID              uuid.UUID
	RevisionNumber       int
	SourceRevisionNumber int
}

// Correct prepares a new private draft under the same route from a rejected
// revision's content. The rejected revision and its decisions stay unchanged;
// the draft records its source and must pass validation again. Each call
// prepares a separate draft.
func (uc *UseCase) Correct(ctx context.Context, in CorrectInput) (Correction, error) {
	if !validRevision(in.RouteID, in.RevisionNumber) {
		return Correction{}, ErrInvalidInput
	}
	var correction Correction
	_, err := uc.store.Decide(ctx, in.RouteID, in.RevisionNumber, func(ctx context.Context, rev Revision, tx Transaction) (Result, error) {
		switch {
		case rev.Published:
			return Result{}, ErrPublished
		case rev.State != routecatalog.StateRejected:
			return Result{}, ErrWrongState
		}
		number, err := tx.DeriveDraft(ctx, rev.ID)
		if err != nil {
			return Result{}, Failure(ErrStorageFailure, err)
		}
		correction = Correction{RouteID: rev.RouteID, RevisionNumber: number, SourceRevisionNumber: rev.Number}
		return Result{}, nil
	})
	if err != nil {
		return Correction{}, err
	}
	return correction, nil
}
