package review

import (
	"context"
	"time"

	"github.com/DeJordev/saefora/internal/routecatalog"
	"github.com/DeJordev/saefora/internal/routecatalog/geography"
)

// UseCase records validation, approval and rejection of private revisions.
// No decision changes a route's public revision.
type UseCase struct {
	store Store
}

// NewUseCase constructs a UseCase backed by store.
func NewUseCase(store Store) *UseCase {
	return &UseCase{store: store}
}

// Validate reruns readiness and duplicate checks against the exact revision
// at DecidedAt and, when every check passes, freezes the draft as validated.
// A blocked validation returns a *BlockedError and changes nothing.
func (uc *UseCase) Validate(ctx context.Context, in ValidateInput) (Result, error) {
	if err := validateValidateInput(in); err != nil {
		return Result{}, err
	}
	req := request{kind: DecisionValidate, actor: in.Actor, at: in.DecidedAt, finding: in.ManualFinding}
	return uc.store.Decide(ctx, in.RouteID, in.RevisionNumber, func(ctx context.Context, rev Revision, tx Transaction) (Result, error) {
		if result, replayed, err := replay(rev, req); replayed {
			return result, err
		}
		if err := requireState(rev, routecatalog.StateDraft); err != nil {
			return Result{}, err
		}
		checked, err := assess(ctx, rev, tx, in.DecidedAt, in.ManualFinding)
		if err != nil {
			return Result{}, err
		}
		blockers := append(checked.blockers, unneededFindingBlockers(checked.report, in.ManualFinding)...)
		if len(blockers) > 0 {
			return Result{}, &BlockedError{Blockers: blockers}
		}
		decision := newDecision(rev, req, routecatalog.StateDraft, routecatalog.StateValidated, checked.digest)
		decision.Geography = geographicOutcome(checked.report)
		if checked.report.GeographicReason == geography.ReasonManualFinding {
			decision.Finding = in.ManualFinding
		}
		return record(ctx, tx, rev, decision)
	})
}

// Approve rechecks readiness, the validated boundary finding, duplicate
// resolution and frozen content at DecidedAt, then marks the revision
// approved. Approval never publishes the revision.
func (uc *UseCase) Approve(ctx context.Context, in ApproveInput) (Result, error) {
	if err := validateIdentity(in.RouteID, in.RevisionNumber, in.Actor, in.DecidedAt); err != nil {
		return Result{}, err
	}
	req := request{kind: DecisionApprove, actor: in.Actor, at: in.DecidedAt}
	return uc.store.Decide(ctx, in.RouteID, in.RevisionNumber, func(ctx context.Context, rev Revision, tx Transaction) (Result, error) {
		if result, replayed, err := replay(rev, req); replayed {
			return result, err
		}
		if err := requireState(rev, routecatalog.StateValidated); err != nil {
			return Result{}, err
		}
		validation, ok := decisionOfKind(rev, DecisionValidate)
		if !ok {
			return Result{}, ErrCorruptData
		}
		checked, err := assess(ctx, rev, tx, in.DecidedAt, validation.Finding)
		if err != nil {
			return Result{}, err
		}
		if len(checked.blockers) > 0 {
			return Result{}, &BlockedError{Blockers: checked.blockers}
		}
		if checked.digest != validation.ContentDigest {
			return Result{}, ErrCorruptData
		}
		decision := newDecision(rev, req, routecatalog.StateValidated, routecatalog.StateApproved, checked.digest)
		decision.Geography = geographicOutcome(checked.report)
		return record(ctx, tx, rev, decision)
	})
}

// Reject records actionable reasons against a draft or validated revision.
// The rejected revision stays intact; correction starts a new draft.
func (uc *UseCase) Reject(ctx context.Context, in RejectInput) (Result, error) {
	if err := validateRejectInput(in); err != nil {
		return Result{}, err
	}
	req := request{kind: DecisionReject, actor: in.Actor, at: in.DecidedAt, reasons: in.Reasons}
	return uc.store.Decide(ctx, in.RouteID, in.RevisionNumber, func(ctx context.Context, rev Revision, tx Transaction) (Result, error) {
		if result, replayed, err := replay(rev, req); replayed {
			return result, err
		}
		if err := requireState(rev, routecatalog.StateDraft, routecatalog.StateValidated); err != nil {
			return Result{}, err
		}
		snap, err := tx.GetRevisionSnapshot(ctx, rev.RouteID, rev.Number)
		if err != nil {
			return Result{}, readinessFailure(err)
		}
		digest, err := contentDigest(snap)
		if err != nil {
			return Result{}, err
		}
		decision := newDecision(rev, req, rev.State, routecatalog.StateRejected, digest)
		decision.Reasons = in.Reasons
		return record(ctx, tx, rev, decision)
	})
}

func newDecision(rev Revision, req request, previous, resulting routecatalog.EditorialState, digest string) NewDecision {
	return NewDecision{
		RevisionID:    rev.ID,
		RouteID:       rev.RouteID,
		Kind:          req.kind,
		Actor:         req.actor,
		DecidedAt:     req.at,
		Previous:      previous,
		Resulting:     resulting,
		ContentDigest: digest,
	}
}

func record(ctx context.Context, tx Transaction, rev Revision, decision NewDecision) (Result, error) {
	id, err := tx.RecordDecision(ctx, decision)
	if err != nil {
		return Result{}, err
	}
	return Result{RouteID: rev.RouteID, RevisionNumber: rev.Number, State: decision.Resulting, DecisionID: id}, nil
}

// request is the comparable part of a decision used to recognise retries.
type request struct {
	kind    DecisionKind
	actor   string
	at      time.Time
	reasons []string
	finding *geography.ManualFinding
}
