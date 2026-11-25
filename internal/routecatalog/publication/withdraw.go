package publication

import (
	"context"
	"errors"
	"math"
	"strings"

	"github.com/google/uuid"

	"github.com/DeJordev/saefora/internal/routecatalog"
	"github.com/DeJordev/saefora/internal/routecatalog/staging"
)

// Withdraw hides a route's public revision, recording the actor's decision and
// reason atomically with the withdrawal and making retirement of that
// revision's forecast target references durable. The route keeps its id, its
// public pointer and its history; restoring it needs a new approved revision
// published under Promote. The caller names the revision it intends to
// withdraw: a route whose public revision has since changed is ErrConflict,
// and a revision that never became public is ErrWrongState. Permission expiry
// does not prevent an explicit withdrawal. Every failure before the commit
// leaves the publication and references unchanged.
//
// Withdraw is the manual path, so an actor named like a source is
// ErrInvalidInput. Withdrawing a route with a source identity also blocks
// publishing its synced revisions, in the same transaction.
//
// After the withdrawal commits, Withdraw attempts once to retire the
// revision's references. When that stays incomplete it returns the committed
// result together with an error in category ErrRetirementPending. Repeating
// Withdraw for a manually withdrawn revision returns the original decision
// and resumes pending retirement. A revision already withdrawn by its source
// is ErrWrongState.
func (uc *UseCase) Withdraw(ctx context.Context, in WithdrawInput) (WithdrawResult, error) {
	if !manualActor(in.Actor) {
		return WithdrawResult{}, ErrInvalidInput
	}
	return uc.withdrawRevision(ctx, in, ManualWithdrawal)
}

// WithdrawSource hides the named public revision after its source confirmed
// ineligibility. The caller verifies the evidence before calling. Actor must
// match the revision's source. Retrying returns the original source decision
// and resumes pending retirement. It does not create an operator block.
func (uc *UseCase) WithdrawSource(ctx context.Context, in WithdrawInput) (WithdrawResult, error) {
	if !strings.HasPrefix(in.Actor, "sync:") {
		return WithdrawResult{}, ErrInvalidInput
	}
	return uc.withdrawRevision(ctx, in, SourceWithdrawal)
}

func (uc *UseCase) withdrawRevision(ctx context.Context, in WithdrawInput, kind WithdrawalKind) (WithdrawResult, error) {
	if !validWithdrawal(in) {
		return WithdrawResult{}, ErrInvalidInput
	}
	var result WithdrawResult
	err := uc.store.WithPromotion(ctx, in.RouteID, in.RevisionNumber, func(ctx context.Context, s Session) error {
		c, err := s.Load(ctx)
		if err != nil {
			return err
		}
		if kind == SourceWithdrawal && (c.Origin != routecatalog.OriginSynced || !c.acceptsActor(in.Actor)) {
			return ErrWrongState
		}
		result, err = uc.withdraw(ctx, s, c, in, kind)
		return err
	})
	if err != nil {
		return WithdrawResult{}, categorized(err)
	}
	if result.Retired {
		return result, nil
	}
	result.Retired, err = uc.retire(ctx, result.RouteID, result.RevisionNumber)
	return result, err
}

// withdraw withdraws a visible public revision or confirms an existing
// withdrawal of it.
func (uc *UseCase) withdraw(ctx context.Context, s Session, c Candidate, in WithdrawInput, kind WithdrawalKind) (WithdrawResult, error) {
	switch {
	case !c.Published && c.Decision == nil:
		return WithdrawResult{}, ErrWrongState
	case !c.Published:
		return WithdrawResult{}, ErrConflict
	case c.Decision == nil || c.Current == nil:
		return WithdrawResult{}, Failure(ErrCorruptData, errors.New("public revision has no publication decision"))
	case c.Withdrawn:
		return confirmedWithdrawal(c, kind)
	}
	if err := requireLiveStaging(c); err != nil {
		return WithdrawResult{}, err
	}
	at := uc.now()
	if at.IsZero() {
		return WithdrawResult{}, ErrInvalidInput
	}
	decision, err := s.Withdraw(ctx, c.ID, in.Actor, in.Reason, at, kind)
	if err != nil {
		return WithdrawResult{}, err
	}
	return WithdrawResult{RouteID: c.RouteID, RevisionNumber: c.Number, Decision: decision}, nil
}

// confirmedWithdrawal returns the committed withdrawal of a revision that is
// already withdrawn.
func confirmedWithdrawal(c Candidate, kind WithdrawalKind) (WithdrawResult, error) {
	if c.Withdrawal == nil {
		return WithdrawResult{}, Failure(ErrCorruptData, errors.New("withdrawn route has no withdrawal decision"))
	}
	if kind == SourceWithdrawal && c.SyncBlocked {
		return WithdrawResult{}, ErrSyncBlocked
	}
	if kind == ManualWithdrawal && c.SourceStale {
		return WithdrawResult{}, ErrWrongState
	}
	return WithdrawResult{
		RouteID: c.RouteID, RevisionNumber: c.Number, Decision: *c.Withdrawal,
		Retired: c.Current.Retirement == staging.RetirementRetired,
	}, nil
}

// requireLiveStaging checks that a visible public revision's staging is ready
// and carries no retirement state, unless its recorded expiry already
// released it for retirement.
func requireLiveStaging(c Candidate) error {
	st := c.Staging
	if st == nil || st.Status != staging.StatusReady || (st.Retirement != "" && c.Expiry == nil) {
		return Failure(ErrCorruptData, errors.New("public revision staging is not ready"))
	}
	return nil
}

func validWithdrawal(in WithdrawInput) bool {
	return in.RouteID != uuid.Nil && in.RevisionNumber > 0 && in.RevisionNumber <= math.MaxInt32 &&
		strings.TrimSpace(in.Reason) != ""
}

// manualActor reports whether actor is nonblank and outside the namespace
// reserved for sources, such as sync:osm.
func manualActor(actor string) bool {
	actor = strings.TrimSpace(actor)
	return actor != "" && !strings.HasPrefix(actor, "sync:")
}
