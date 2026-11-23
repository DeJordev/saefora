package staging

import (
	"context"
	"fmt"
	"time"

	"github.com/DeJordev/saefora/internal/forecast"
	"github.com/DeJordev/saefora/internal/routecatalog"
)

// UseCase stages and retires the forecast targets of publishable revisions.
// No operation changes a route's public revision.
type UseCase struct {
	store    Store
	registry Registry
	now      func() time.Time
}

// NewUseCase constructs a UseCase. now supplies the time that permission
// expiry is checked against.
func NewUseCase(store Store, registry Registry, now func() time.Time) *UseCase {
	return &UseCase{store: store, registry: registry, now: now}
}

// Stage registers every unconfirmed reference of an unpublished, unexpired
// revision in its origin's publishable state and marks its staging ready once all are confirmed.
// Repeating it resumes an incomplete staging and confirms a ready one without
// registry calls. A failure leaves durable, resumable progress and returns a
// safe category; the revision remains private in every case.
func (uc *UseCase) Stage(ctx context.Context, in StageInput) (Result, error) {
	if !validRevision(in.RouteID, in.RevisionNumber) {
		return Result{}, ErrInvalidInput
	}
	var result Result
	err := uc.store.WithRevision(ctx, in.RouteID, in.RevisionNumber, func(ctx context.Context, s Session) error {
		rev, err := s.Load(ctx)
		if err != nil {
			return err
		}
		refs, err := uc.openIntent(ctx, s, rev, in.Origin)
		if err != nil {
			return err
		}
		if rev.Staging == nil || rev.Staging.Status != StatusReady {
			if err := uc.complete(ctx, s, rev, refs); err != nil {
				return err
			}
		}
		result = readyResult(rev, refs)
		return nil
	})
	if err != nil {
		return Result{}, categorized(err, ErrStorageFailure)
	}
	return result, nil
}

// openIntent checks eligibility and returns the revision's references in
// editorial order, saving a new intent before any registry call.
func (uc *UseCase) openIntent(ctx context.Context, s Session, rev Revision, origin routecatalog.Origin) ([]Reference, error) {
	now := uc.now()
	if err := requireStageable(rev, origin, now); err != nil {
		return nil, err
	}
	expected, err := expectedReferences(rev)
	if err != nil {
		return nil, err
	}
	if rev.Staging != nil {
		return matchIntent(rev.Staging, expected)
	}
	if err := s.CreateIntent(ctx, rev.ID, expected, now); err != nil {
		return nil, Failure(ErrStorageFailure, fmt.Errorf("save staging intent: %w", err))
	}
	return expected, nil
}

// complete registers each unconfirmed reference once, saving each result
// before the next, then marks the staging ready.
func (uc *UseCase) complete(ctx context.Context, s Session, rev Revision, refs []Reference) error {
	for i := range refs {
		if refs[i].TargetRevision != 0 {
			continue
		}
		id, err := uc.register(ctx, s, rev, refs[i])
		if err != nil {
			return err
		}
		refs[i].TargetRevision = id
	}
	now := uc.now()
	if expired(rev, now) {
		return ErrPermissionExpired
	}
	if err := s.MarkReady(ctx, rev.ID, now); err != nil {
		return Failure(ErrStorageFailure, fmt.Errorf("mark staging ready: %w", err))
	}
	return nil
}

func (uc *UseCase) register(ctx context.Context, s Session, rev Revision, ref Reference) (forecast.TargetRevisionID, error) {
	now := uc.now()
	if expired(rev, now) {
		return 0, ErrPermissionExpired
	}
	got, err := uc.registry.Register(ctx, SourceCapability, ref.SourceReference, ref.Point)
	if err != nil {
		return 0, Failure(ErrRegistryFailure, fmt.Errorf("register point %d: %w", ref.Ordinal, err))
	}
	if err := confirmRegistration(ref, got); err != nil {
		return 0, err
	}
	if err := s.SaveResult(ctx, rev.ID, ref.Ordinal, got.Revision, now); err != nil {
		return 0, Failure(ErrStorageFailure, fmt.Errorf("save point %d result: %w", ref.Ordinal, err))
	}
	return got.Revision, nil
}

func requireStageable(rev Revision, origin routecatalog.Origin, now time.Time) error {
	switch {
	case rev.Published:
		return ErrPublished
	case rev.closed():
		return ErrClosed
	case rev.Origin != origin || rev.State != rev.Origin.PublishableState() || rev.Consumed:
		return ErrWrongState
	case expired(rev, now):
		return ErrPermissionExpired
	}
	return nil
}

// expired reports whether publication permission has ended at now; the
// expiry instant itself is already outside the permission.
func expired(rev Revision, now time.Time) bool {
	return rev.PermissionExpiresAt != nil && !now.Before(*rev.PermissionExpiresAt)
}

func readyResult(rev Revision, refs []Reference) Result {
	targets := make([]Target, len(refs))
	for i, ref := range refs {
		targets[i] = Target{Ordinal: ref.Ordinal, SourceReference: ref.SourceReference, TargetRevision: ref.TargetRevision}
	}
	return Result{RouteID: rev.RouteID, RevisionNumber: rev.Number, Status: StatusReady, Targets: targets}
}
