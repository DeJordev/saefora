package staging

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/DeJordev/saefora/internal/forecast"
)

// retire deactivates every intended reference of a closed staging that has
// no saved outcome, including one whose registration is uncertain, and
// reports whether all outcomes are now saved. It attempts each pending
// reference once, so an attempt makes at most five registry calls. A never
// registered reference counts as retired. Any failure leaves the retirement
// pending and returns ErrRetirementPending; repeating it is safe because
// deactivation is idempotent.
func (uc *UseCase) retire(ctx context.Context, s Session, rev Revision) (bool, error) {
	var refs []Reference
	if rev.Staging != nil {
		if rev.Staging.Retirement == RetirementRetired {
			return true, nil
		}
		refs = slices.Clone(rev.Staging.References)
		slices.SortFunc(refs, func(a, b Reference) int { return a.Ordinal - b.Ordinal })
	}
	now := uc.now()
	var failures []error
	for _, ref := range refs {
		if ref.Retired != "" {
			continue
		}
		outcome, err := uc.deactivate(ctx, ref)
		if err == nil {
			err = s.SaveRetirement(ctx, rev.ID, ref.Ordinal, outcome, now)
		}
		if err != nil {
			failures = append(failures, fmt.Errorf("retire point %d: %w", ref.Ordinal, err))
		}
	}
	complete := len(failures) == 0
	if err := s.RecordRetirementAttempt(ctx, rev.ID, now, complete); err != nil {
		failures = append(failures, fmt.Errorf("record retirement attempt: %w", err))
		complete = false
	}
	if !complete {
		return false, Failure(ErrRetirementPending, errors.Join(failures...))
	}
	return true, nil
}

// deactivate closes one reference's association and accepts the result only
// when forecast-core reports that exact reference inactive.
func (uc *UseCase) deactivate(ctx context.Context, ref Reference) (RetirementOutcome, error) {
	got, err := uc.registry.Deactivate(ctx, SourceCapability, ref.SourceReference)
	if errors.Is(err, forecast.ErrTargetReferenceNotFound) {
		return RetiredNeverRegistered, nil
	}
	if err != nil {
		return "", Failure(ErrRegistryFailure, err)
	}
	if got.SourceCapability != SourceCapability || got.SourceReference != ref.SourceReference || got.Active() {
		return "", Failure(ErrConflict, errors.New("registry did not report the reference inactive"))
	}
	return RetiredDeactivated, nil
}
