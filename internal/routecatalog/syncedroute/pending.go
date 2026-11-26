package syncedroute

import (
	"context"
	"errors"
	"fmt"

	"github.com/DeJordev/saefora/internal/routecatalog/publication"
	"github.com/DeJordev/saefora/internal/routecatalog/staging"
)

// holding finds equivalent content that can still be published.
func (k KnownRoute) holding(digest string) (int, bool) {
	if !k.Withdrawn && k.Public.Number > 0 && k.Public.ContentSHA256 == digest {
		return k.Public.Number, true
	}
	if !k.LatestClosed && k.Latest.Number > max(k.Public.Number, k.RestoreAfter) && k.Latest.ContentSHA256 == digest {
		return k.Latest.Number, true
	}
	return 0, false
}

// vetoed reports a replacement that a source withdrawal prevents from
// restoring the route.
func (k KnownRoute) vetoed() bool {
	return k.Withdrawn && k.Latest.Number > k.Public.Number && k.Latest.Number <= k.SourceWithdrawnThrough
}

func (uc *UseCase) readmitHeld(ctx context.Context, adm Admission, known KnownRoute) (Admission, error) {
	if known.Latest.Number > adm.RevisionNumber {
		replacement := adm
		replacement.RevisionNumber = known.Latest.Number
		if closed, err := uc.closePending(ctx, replacement, "source reverted to public content", nil); err != nil {
			if closed.RevisionNumber == 0 {
				return Admission{}, err
			}
			return adm, err
		}
	}
	return adm, uc.retirePredecessor(ctx, adm.RouteID, known.Latest.Number)
}

// Discard closes the pending revision of a route that was never public after
// its source individually proved the record absent or ineligible. It records
// no withdrawal decision or block, so a later record reappears as a new
// revision of the same route. A route with a public revision, or whose latest
// revision is not pending, is a publication.ErrConflict and changes nothing.
// Repeating a discard confirms it and retries incomplete retirement, which
// accompanies the returned admission as staging.ErrRetirementPending.
func (uc *UseCase) Discard(ctx context.Context, id Identity, pending int) (Admission, error) {
	known, err := uc.store.FindRoute(ctx, id)
	if err != nil {
		return Admission{}, categorized(err)
	}
	if !known.canDiscard(pending) {
		return Admission{}, publication.ErrConflict
	}
	adm := Admission{Provider: id.Provider, RouteID: known.RouteID, RevisionNumber: pending}
	return uc.closePending(ctx, adm, "source discarded the unpublished revision", func(ctx context.Context) error {
		current, err := uc.store.FindRoute(ctx, id)
		if err != nil {
			return err
		}
		if !current.canDiscard(pending) || current.RouteID != adm.RouteID {
			return staging.ErrConflict
		}
		return nil
	})
}

// canDiscard includes a previously discarded revision, so retirement can retry.
func (k *KnownRoute) canDiscard(pending int) bool {
	return k != nil && pending > 0 && k.Public.Number == 0 && k.Latest.Number == pending
}

// CloseVetoed closes the replacement of a route withdrawn by its source when
// the withdrawal limit already prevents publishing it, and retires its
// references. Without such a replacement it returns an empty admission and
// changes nothing. Errors follow Discard.
func (uc *UseCase) CloseVetoed(ctx context.Context, id Identity) (Admission, error) {
	known, err := uc.store.FindRoute(ctx, id)
	if err != nil {
		return Admission{}, categorized(err)
	}
	if known == nil || !known.vetoed() {
		return Admission{}, nil
	}
	adm := Admission{Provider: id.Provider, RouteID: known.RouteID, RevisionNumber: known.Latest.Number}
	return uc.closePending(ctx, adm, "source withdrew the route", nil)
}

// closePending returns adm once its closure is saved, with any retirement
// error. A revision published first is a publication.ErrConflict.
func (uc *UseCase) closePending(ctx context.Context, adm Admission, reason string, verify func(context.Context) error) (Admission, error) {
	result, err := uc.stager.CloseSynced(ctx, staging.CancelInput{
		RouteID: adm.RouteID, RevisionNumber: adm.RevisionNumber, Actor: adm.Provider.actor(), Reason: reason, VerifySynced: verify,
	})
	switch {
	case err == nil || result.Closure.Kind != "":
		return adm, err
	case errors.Is(err, staging.ErrConflict):
		return Admission{}, publication.ErrConflict
	case errors.Is(err, staging.ErrPublished):
		return Admission{}, fmt.Errorf("%w: %w", publication.ErrConflict, err)
	}
	return Admission{}, categorized(err)
}
