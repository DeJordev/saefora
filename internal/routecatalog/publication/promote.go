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

// UseCase publishes fully staged route revisions in their origin's
// publishable state.
type UseCase struct {
	store   Store
	retirer Retirer
	now     func() time.Time
}

// NewUseCase constructs a UseCase. retirer retires the references of a
// replaced revision after its replacement commits. now supplies the decision
// instant, read only after the promotion is serialized.
func NewUseCase(store Store, retirer Retirer, now func() time.Time) *UseCase {
	return &UseCase{store: store, retirer: retirer, now: now}
}

// Observe returns the route's committed publication state, which a caller
// passes back as PromoteInput.Observed after staging the revision. It returns
// ErrSyncBlocked while a manual withdrawal blocks the route, so that no
// forecast target is staged for a publication that Promote would refuse.
func (uc *UseCase) Observe(ctx context.Context, routeID uuid.UUID) (RouteState, error) {
	if routeID == uuid.Nil {
		return RouteState{}, ErrInvalidInput
	}
	state, err := uc.store.ObserveRoute(ctx, routeID)
	if err != nil {
		return RouteState{}, categorized(err)
	}
	return state, nil
}

// Promote makes a revision in its origin's publishable state, whose forecast
// targets are all staged, the route's public revision, recording the actor's
// decision atomically with the public pointer. It publishes a route for the
// first time, replaces its public revision, or restores a withdrawn route
// under the same id.
// Every failure before the commit leaves the prior public state, withdrawal,
// decision history and references unchanged; a route state other than
// in.Observed is ErrConflict. A synced revision that a manual withdrawal of its
// route blocks is ErrSyncBlocked, whatever its state.
//
// After a replacement or restoration commits, Promote attempts once to retire
// the replaced revision's forecast target references. When that retirement
// stays incomplete it returns the committed result together with an error in
// category ErrRetirementPending. Repeating Promote for the revision that is
// already public returns the original decision, whatever the actor or
// instant, and resumes only pending retirement.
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
		if c.Origin != in.Origin || !c.acceptsActor(in.Actor) {
			return ErrWrongState
		}
		if c.SyncBlocked {
			return ErrSyncBlocked
		}
		if c.SourceStale {
			return ErrWrongState
		}
		if c.Decision != nil {
			result, err = confirmed(c)
			return err
		}
		result, err = uc.publish(ctx, s, c, in)
		return err
	})
	if err != nil {
		return Result{}, categorized(err)
	}
	return uc.retireReplaced(ctx, result)
}

func (c Candidate) acceptsActor(actor string) bool {
	if c.Origin == routecatalog.OriginSynced {
		return c.SyncActor == actor
	}
	return c.SyncActor == ""
}

// publish switches the route to an eligible candidate that has no decision.
func (uc *UseCase) publish(ctx context.Context, s Session, c Candidate, in PromoteInput) (Result, error) {
	at := uc.now()
	if at.IsZero() {
		return Result{}, ErrInvalidInput
	}
	targets, err := eligibleTargets(c, at)
	if err != nil {
		return Result{}, err
	}
	if c.state() != in.Observed {
		return Result{}, ErrConflict
	}
	var replacing int64
	if c.Current != nil {
		replacing = c.Current.ID
	}
	decision, err := s.Publish(ctx, c.ID, replacing, in.Actor, at)
	if err != nil {
		return Result{}, err
	}
	return Result{RouteID: c.RouteID, RevisionNumber: c.Number, Targets: targets, Decision: decision, Replaced: replaced(c.Current)}, nil
}

// retireReplaced attempts, once, to retire the references of a committed
// publication's replaced revision whose retirement is not complete.
func (uc *UseCase) retireReplaced(ctx context.Context, result Result) (Result, error) {
	if result.Replaced == nil || result.Replaced.Retired {
		return result, nil
	}
	retired, err := uc.retire(ctx, result.RouteID, result.Replaced.RevisionNumber)
	result.Replaced.Retired = retired
	return result, err
}

// retire attempts once to retire a released revision's references and reports
// whether every one now has a saved outcome. A failure is ErrRetirementPending.
func (uc *UseCase) retire(ctx context.Context, routeID uuid.UUID, revisionNumber int) (bool, error) {
	retired, err := uc.retirer.RetireReleased(ctx, staging.RevisionKey{RouteID: routeID, RevisionNumber: revisionNumber})
	if err != nil {
		return false, Failure(ErrRetirementPending, err)
	}
	return retired, nil
}

func replaced(rev *PublicRevision) *Replaced {
	if rev == nil {
		return nil
	}
	return &Replaced{RevisionNumber: rev.Number, Retired: rev.Retirement == staging.RetirementRetired}
}

func validInput(in PromoteInput) bool {
	return in.RouteID != uuid.Nil && in.RevisionNumber > 0 && in.RevisionNumber <= math.MaxInt32 &&
		strings.TrimSpace(in.Actor) != ""
}

// confirmed returns the committed publication of a revision that already has
// its decision. Permission expiry does not matter here: the confirmation
// changes nothing, and public reads apply expiry themselves. A revision that
// was replaced or withdrawn is never published again by replaying its
// decision.
func confirmed(c Candidate) (Result, error) {
	if !c.Published || c.Withdrawn {
		return Result{}, ErrWrongState
	}
	if c.Expiry != nil {
		return Result{}, ErrPermissionExpired
	}
	targets, err := readyTargets(c.Revision)
	if err != nil {
		return Result{}, err
	}
	return Result{RouteID: c.RouteID, RevisionNumber: c.Number, Targets: targets, Decision: *c.Decision, Replaced: replaced(c.Replaced)}, nil
}

// eligibleTargets checks publication eligibility at the decision instant and
// returns the revision's confirmed targets in editorial order.
func eligibleTargets(c Candidate, at time.Time) ([]staging.Target, error) {
	switch {
	case c.Published:
		return nil, Failure(ErrCorruptData, errors.New("public revision has no publication decision"))
	case c.State != c.Origin.PublishableState() || c.Consumed:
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
