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
	if !validRevision(in.RouteID, in.RevisionNumber) || strings.TrimSpace(in.Actor) == "" || strings.TrimSpace(in.Reason) == "" {
		return ClosureResult{}, ErrInvalidInput
	}
	var result ClosureResult
	err := uc.store.WithRevision(ctx, in.RouteID, in.RevisionNumber, func(ctx context.Context, s Session) error {
		rev, err := s.Load(ctx)
		if err != nil {
			return categorized(err, ErrStorageFailure)
		}
		closure, recorded, err := cancellation(rev, in, uc.now())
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

// cancellation returns the closure to record, or the already recorded
// cancellation when recorded is true.
func cancellation(rev Revision, in CancelInput, now time.Time) (closure Closure, recorded bool, err error) {
	if st := rev.Staging; st != nil && st.Status == StatusClosed {
		if st.Closure != nil && st.Closure.Kind == ClosureCancelled {
			return *st.Closure, true, nil
		}
		return Closure{}, false, ErrClosed
	}
	switch {
	case rev.Published:
		return Closure{}, false, ErrPublished
	case rev.State != routecatalog.StateApproved || rev.Consumed:
		return Closure{}, false, ErrWrongState
	}
	return Closure{Kind: ClosureCancelled, ClosedAt: now, RecordedAt: now, Actor: in.Actor, Reason: in.Reason}, false, nil
}
