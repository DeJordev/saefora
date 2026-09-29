package staging

import (
	"context"
	"errors"
)

// RetireReleased retires the forecast target references of a revision that
// was public and no longer is. The publication switch that released it left
// its staging ready with retirement pending; this attempts each reference
// without a saved outcome once, at most five registry calls, and reports
// whether every outcome is now saved. It never touches another revision's
// references, even at a shared coordinate or target. A failure leaves the
// retirement pending and returns ErrRetirementPending; repeating it is safe.
func (uc *UseCase) RetireReleased(ctx context.Context, key RevisionKey) (bool, error) {
	if !validRevision(key.RouteID, key.RevisionNumber) {
		return false, ErrInvalidInput
	}
	var retired bool
	err := uc.store.WithRevision(ctx, key.RouteID, key.RevisionNumber, func(ctx context.Context, s Session) error {
		rev, err := s.Load(ctx)
		if err != nil {
			return err
		}
		if !rev.released() {
			return Failure(ErrWrongState, errors.New("revision staging was not released from publication"))
		}
		retired, err = uc.retire(ctx, s, rev)
		return err
	})
	if err != nil {
		return retired, categorized(err, ErrStorageFailure)
	}
	return retired, nil
}
