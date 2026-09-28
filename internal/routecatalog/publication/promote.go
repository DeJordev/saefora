package publication

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/DeJordev/saefora/internal/routecatalog"
	"github.com/DeJordev/saefora/internal/routecatalog/staging"
)

// UseCase publishes approved, fully staged route revisions.
type UseCase struct {
	store Store
	now   func() time.Time
}

// NewUseCase constructs a UseCase. now supplies the decision instant, read
// only after the promotion is serialized.
func NewUseCase(store Store, now func() time.Time) *UseCase {
	return &UseCase{store: store, now: now}
}

// Promote makes an approved revision whose forecast targets are all staged
// the first public revision of a route that has none, recording the actor's
// decision atomically with the public pointer. It never calls the target
// registry. Repeating it for the revision that is already public returns the
// original result without a new decision, whatever the actor or instant;
// promoting another revision of a published route is ErrConflict, because
// replacement is a separate operation. Every failure leaves the prior public
// state and decision history unchanged.
func (uc *UseCase) Promote(ctx context.Context, in PromoteInput) (Result, error) {
	if !validInput(in) {
		return Result{}, ErrInvalidInput
	}
	var result Result
	err := uc.store.WithPromotion(ctx, in.RouteID, in.RevisionNumber, func(ctx context.Context, s Session) error {
		c, err := s.Load(ctx)
		if err != nil {
			return err
		}
		if c.Decision != nil {
			result, err = confirmed(c)
			return err
		}
		at := uc.now()
		if at.IsZero() {
			return ErrInvalidInput
		}
		targets, err := eligibleTargets(c, at)
		if err != nil {
			return err
		}
		decision, err := s.Publish(ctx, c.ID, in.Actor, at)
		if err != nil {
			return err
		}
		result = Result{RouteID: c.RouteID, RevisionNumber: c.Number, Targets: targets, Decision: decision}
		return nil
	})
	if err != nil {
		return Result{}, categorized(err)
	}
	return result, nil
}

func validInput(in PromoteInput) bool {
	return in.RouteID != uuid.Nil && in.RevisionNumber > 0 && in.RevisionNumber <= math.MaxInt32 &&
		strings.TrimSpace(in.Actor) != ""
}

// confirmed returns the committed publication of a revision that already has
// its decision. Permission expiry does not matter here: the confirmation
// changes nothing, and public reads apply expiry themselves.
func confirmed(c Candidate) (Result, error) {
	if !c.Published {
		return Result{}, ErrWrongState
	}
	targets, err := readyTargets(c.Revision)
	if err != nil {
		return Result{}, err
	}
	return Result{RouteID: c.RouteID, RevisionNumber: c.Number, Targets: targets, Decision: *c.Decision}, nil
}

// eligibleTargets checks first-publication eligibility at the decision
// instant and returns the revision's confirmed targets in editorial order.
func eligibleTargets(c Candidate, at time.Time) ([]staging.Target, error) {
	switch {
	case c.Published:
		return nil, Failure(ErrCorruptData, errors.New("public revision has no publication decision"))
	case c.RoutePublished:
		return nil, ErrConflict
	case c.State != routecatalog.StateApproved || c.Consumed:
		return nil, ErrWrongState
	}
	if err := requireReady(c.Staging); err != nil {
		return nil, err
	}
	if c.PermissionExpiresAt != nil && !at.Before(*c.PermissionExpiresAt) {
		return nil, ErrPermissionExpired
	}
	return readyTargets(c.Revision)
}

func requireReady(st *staging.Staging) error {
	switch {
	case st == nil || st.Status == staging.StatusStaging:
		return ErrNotStaged
	case st.Status == staging.StatusClosed:
		return ErrStagingClosed
	case st.Status != staging.StatusReady:
		return Failure(ErrCorruptData, fmt.Errorf("unknown staging status %q", st.Status))
	}
	return nil
}

// readyTargets returns the targets of a ready staging whose references agree
// with the revision's frozen points and carry no retirement state.
func readyTargets(rev staging.Revision) ([]staging.Target, error) {
	if rev.Staging == nil || rev.Staging.Status != staging.StatusReady || rev.Staging.Retirement != "" {
		return nil, Failure(ErrCorruptData, errors.New("published revision staging is not ready"))
	}
	refs, err := staging.StagedReferences(rev)
	if err != nil {
		return nil, Failure(ErrCorruptData, err)
	}
	targets := make([]staging.Target, len(refs))
	for i, ref := range refs {
		if ref.Retired != "" {
			return nil, Failure(ErrCorruptData, fmt.Errorf("ready reference %d is retired", ref.Ordinal))
		}
		targets[i] = staging.Target{Ordinal: ref.Ordinal, SourceReference: ref.SourceReference, TargetRevision: ref.TargetRevision}
	}
	return targets, nil
}
