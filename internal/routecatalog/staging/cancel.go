package staging

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/DeJordev/saefora/internal/routecatalog"
)

// Cancel closes one approved, unpublished revision for publication forever,
// even before any target was registered, and retires its references. It never
// touches the route's published revision or its references. Repeating a
// cancellation keeps the first decision and retries pending retirement.
//
// When the closure is saved but retirement is incomplete, Cancel returns the
// result together with an error in category ErrRetirementPending; the closure
// stands and a later Cancel or reconciliation resumes the retirement.
func (uc *UseCase) Cancel(ctx context.Context, in CancelInput) (ClosureResult, error) {
	return uc.closeCancelled(ctx, in, cancellation, nil)
}

// CloseSynced closes a validated synced revision that has never been public
// and retires its references. It shares the revision lock with publication.
// Like Cancel, it preserves a saved closure and retries incomplete retirement.
func (uc *UseCase) CloseSynced(ctx context.Context, in CancelInput) (ClosureResult, error) {
	return uc.closeCancelled(ctx, in, syncedCancellation, in.VerifySynced)
}

func (uc *UseCase) closeCancelled(ctx context.Context, in CancelInput,
	decide func(Revision, CancelInput, time.Time) (Closure, bool, error),
	verify func(context.Context) error,
) (ClosureResult, error) {
	if !validCancellation(in) {
		return ClosureResult{}, ErrInvalidInput
	}
	var result ClosureResult
	err := uc.store.WithRevision(ctx, in.RouteID, in.RevisionNumber, func(ctx context.Context, s Session) error {
		if verify != nil {
			if err := verify(ctx); err != nil {
				return err
			}
		}
		rev, err := s.Load(ctx)
		if err != nil {
			return err
		}
		closure, recorded, err := decide(rev, in, uc.now())
		if err != nil {
			return err
		}
		if !recorded {
			if err := s.Close(ctx, rev.ID, closure); err != nil {
				return Failure(ErrStorageFailure, fmt.Errorf("save cancellation: %w", err))
			}
		}
		result = ClosureResult{RouteID: rev.RouteID, RevisionNumber: rev.Number, Closure: closure}
		result.Retired, err = uc.retire(ctx, s, rev)
		return err
	})
	if err != nil && result.Closure.Kind == "" {
		return ClosureResult{}, categorized(err, ErrStorageFailure)
	}
	return result, err
}

func validCancellation(in CancelInput) bool {
	return validRevision(in.RouteID, in.RevisionNumber) && strings.TrimSpace(in.Actor) != "" && strings.TrimSpace(in.Reason) != ""
}

// cancellation returns the closure to record, or the already recorded
// cancellation when recorded is true.
func cancellation(rev Revision, in CancelInput, now time.Time) (closure Closure, recorded bool, err error) {
	return cancellableRevision(rev, in, now, routecatalog.StateApproved)
}

func syncedCancellation(rev Revision, in CancelInput, now time.Time) (Closure, bool, error) {
	if rev.Origin != routecatalog.OriginSynced || rev.State != routecatalog.StateValidated || rev.Consumed {
		return Closure{}, false, ErrWrongState
	}
	if rev.Published {
		return Closure{}, false, ErrPublished
	}
	return cancellableRevision(rev, in, now, routecatalog.StateValidated)
}

func cancellableRevision(rev Revision, in CancelInput, now time.Time, state routecatalog.EditorialState) (Closure, bool, error) {
	if rev.closed() {
		if st := rev.Staging; st.Closure != nil && st.Closure.Kind == ClosureCancelled {
			return *st.Closure, true, nil
		}
		return Closure{}, false, ErrClosed
	}
	switch {
	case rev.Published:
		return Closure{}, false, ErrPublished
	case rev.State != state || rev.Consumed:
		return Closure{}, false, ErrWrongState
	}
	return Closure{Kind: ClosureCancelled, ClosedAt: now, RecordedAt: now, Actor: in.Actor, Reason: in.Reason}, false, nil
}
