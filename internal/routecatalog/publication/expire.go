package publication

import (
	"context"
	"fmt"
	"time"

	"github.com/DeJordev/saefora/internal/routecatalog/staging"
)

// ExpireDue records, for at most limit visible public revisions, that their
// publication permission expired, and attempts once to retire their forecast
// target references. A revision is ineligible from its expiry instant whether
// or not this ran; the record dates the expiry at that instant, stores when
// it was found, and is distinguishable from a withdrawal because it has no
// actor and never changes the public pointer or an existing withdrawal.
//
// Each scanned revision is rechecked under its lock: one that is no longer
// due, because it was withdrawn, replaced or recorded meanwhile, is skipped
// without an outcome. A failure on one revision is reported in its outcome
// and does not stop the others; before the commit it changes nothing and
// performs no registry call. A recorded expiry whose retirement stays
// incomplete remains pending for staging reconciliation, which retries it.
func (uc *UseCase) ExpireDue(ctx context.Context, limit int) ([]ExpiryOutcome, error) {
	return uc.ExpireDueAt(ctx, uc.now(), limit)
}

// ExpireDueAt evaluates the pass at the caller's captured instant.
func (uc *UseCase) ExpireDueAt(ctx context.Context, now time.Time, limit int) ([]ExpiryOutcome, error) {
	if limit < 1 || limit > staging.MaxReconcileBatch {
		return nil, ErrInvalidInput
	}
	keys, err := uc.store.ListDueExpiries(ctx, now, limit)
	if err != nil {
		return nil, Failure(ErrStorageFailure, fmt.Errorf("list due expiries: %w", err))
	}
	var outcomes []ExpiryOutcome
	for _, key := range keys {
		if ctx.Err() != nil {
			return outcomes, Failure(ErrStorageFailure, ctx.Err())
		}
		if out, processed := uc.ExpireOneAt(ctx, key, now); processed {
			outcomes = append(outcomes, out)
		}
	}
	if ctx.Err() != nil {
		return outcomes, Failure(ErrStorageFailure, ctx.Err())
	}
	return outcomes, nil
}

// ExpireOneAt rechecks one scanned revision under its lock and records its expiry
// when still due. It reports false when nothing was due.
func (uc *UseCase) ExpireOneAt(ctx context.Context, key staging.RevisionKey, now time.Time) (ExpiryOutcome, bool) {
	out := ExpiryOutcome{RouteID: key.RouteID, RevisionNumber: key.RevisionNumber}
	due := false
	err := uc.store.WithPromotion(ctx, key.RouteID, key.RevisionNumber, func(ctx context.Context, s Session) error {
		c, err := s.Load(ctx)
		if err != nil {
			return err
		}
		if !expiryDue(c, now) {
			return nil
		}
		due = true
		if err := requireLiveStaging(c); err != nil {
			return err
		}
		_, err = s.Expire(ctx, c.ID, *c.PermissionExpiresAt, now)
		return err
	})
	if err != nil {
		out.Err = categorized(err)
		return out, true
	}
	if !due {
		return out, false
	}
	out.RecordedNow = true
	out.Retired, out.Err = uc.retire(ctx, key.RouteID, key.RevisionNumber)
	return out, true
}

// expiryDue reports whether the candidate is a visible public revision whose
// permission expired at or before now and whose expiry is not recorded.
func expiryDue(c Candidate, now time.Time) bool {
	return c.Published && !c.Withdrawn && c.Expiry == nil &&
		c.PermissionExpiresAt != nil && !now.Before(*c.PermissionExpiresAt)
}
