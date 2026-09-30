package staging_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/DeJordev/saefora/internal/routecatalog/staging"
	"github.com/google/uuid"
)

// cancellingScanStore cancels after the first completed revision session.
type cancellingScanStore struct {
	*fakeStore
	cancel context.CancelFunc
}

func (s cancellingScanStore) ListExpiredStagings(context.Context, time.Time, int) ([]staging.RevisionKey, error) {
	return []staging.RevisionKey{{RouteID: s.rev.RouteID, RevisionNumber: s.rev.Number}, {RouteID: uuid.New(), RevisionNumber: 1}}, nil
}

func (s cancellingScanStore) WithRevision(ctx context.Context, id uuid.UUID, n int, fn func(context.Context, staging.Session) error) error {
	err := s.fakeStore.WithRevision(ctx, id, n, fn)
	s.cancel()
	return err
}

func TestReconcileStopsAfterCancellationAndKeepsCompletedOutcome(t *testing.T) {
	rev, expires := expiringRevision()
	store, registry := newFakeStore(rev), newFakeRegistry()
	stageUntil(t, store, registry, 0)
	before := store.sessions
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	uc := staging.NewUseCase(cancellingScanStore{store, cancel}, registry, fixedClock(expires))
	report, err := uc.Reconcile(ctx, 2)
	if !errors.Is(err, context.Canceled) || len(report.Outcomes) != 1 || !report.Outcomes[0].Retired || store.sessions != before+1 {
		t.Fatalf("report=%+v error=%v sessions=%d; want one completed outcome then cancellation", report, err, store.sessions-before)
	}
}
