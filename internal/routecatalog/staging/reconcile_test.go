package staging_test

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/DeJordev/saefora/internal/routecatalog/staging"
)

// expiringRevision returns an approved revision whose permission ends at
// stageTime plus one hour, after staging completes.
func expiringRevision() (staging.Revision, time.Time) {
	rev := approvedRevision(3)
	expires := stageTime.Add(time.Hour)
	rev.PermissionExpiresAt = &expires
	return rev, expires
}

func TestReconcileClosesExpiredStagingAtTheExpiryInstant(t *testing.T) {
	for _, failAt := range []int{0, 2} {
		rev, expires := expiringRevision()
		store, registry := newFakeStore(rev), newFakeRegistry()
		stageUntil(t, store, registry, failAt)
		recordedAt := expires.Add(3 * time.Hour)

		report, err := staging.NewUseCase(store, registry, fixedClock(recordedAt)).Reconcile(context.Background(), 10)
		if err != nil {
			t.Fatalf("Reconcile: %v", err)
		}

		want := staging.ReconcileOutcome{
			RouteID: rev.RouteID, RevisionNumber: rev.Number,
			Closure: staging.ClosurePermissionExpired, ClosedNow: true, Retired: true,
		}
		if !slices.Equal(report.Outcomes, []staging.ReconcileOutcome{want}) {
			t.Fatalf("outcomes = %+v, want %+v", report.Outcomes, want)
		}
		closure := store.snapshot().Staging.Closure
		if !closure.ClosedAt.Equal(expires) || !closure.RecordedAt.Equal(recordedAt) || closure.Actor != "" {
			t.Errorf("closure = %+v, want closed at the expiry instant and recorded now", closure)
		}
		for _, ref := range store.snapshot().Staging.References {
			if _, active := registry.active(staging.SourceCapability, ref.SourceReference); active {
				t.Errorf("expired reference %d is still active", ref.Ordinal)
			}
		}
	}
}

func TestReconcileLeavesUnexpiredAndPublishedStagingAlone(t *testing.T) {
	cases := map[string]func(*staging.Revision, time.Time) time.Time{
		"just before expiry": func(_ *staging.Revision, expires time.Time) time.Time { return expires.Add(-time.Nanosecond) },
		"published": func(r *staging.Revision, expires time.Time) time.Time {
			r.Published = true
			return expires.Add(time.Hour)
		},
	}
	for name, arrange := range cases {
		t.Run(name, func(t *testing.T) {
			rev, expires := expiringRevision()
			store, registry := newFakeStore(rev), newFakeRegistry()
			stageUntil(t, store, registry, 0)
			now := arrange(&store.rev, expires)
			calls := len(registry.calls)

			report, err := staging.NewUseCase(store, registry, fixedClock(now)).Reconcile(context.Background(), 10)

			if err != nil || len(report.Outcomes) != 0 {
				t.Fatalf("Reconcile = %+v, %v; want nothing to do", report, err)
			}
			if status := store.snapshot().Staging.Status; status != staging.StatusReady || len(registry.calls) != calls {
				t.Errorf("status %s after %d registry calls, want untouched ready staging", status, len(registry.calls)-calls)
			}
		})
	}
}

func TestReconcileRetriesPendingRetirementUntilItConverges(t *testing.T) {
	rev, expires := expiringRevision()
	store, registry := newFakeStore(rev), newFakeRegistry()
	stageUntil(t, store, registry, 0)
	registry.failDeactivate[2] = errInjected
	uc := staging.NewUseCase(store, registry, fixedClock(expires))

	if got := reconcileOne(t, uc); !got.ClosedNow || got.Retired || !errors.Is(got.Err, staging.ErrRetirementPending) {
		t.Fatalf("first outcome = %+v, want closed with retirement pending", got)
	}

	if got := reconcileOne(t, uc); got.ClosedNow || !got.Retired || got.Err != nil || got.Closure != staging.ClosurePermissionExpired {
		t.Fatalf("second outcome = %+v, want retirement completed", got)
	}
	if third, _ := uc.Reconcile(context.Background(), 10); len(third.Outcomes) != 0 {
		t.Fatalf("converged reconciliation still reports %+v", third.Outcomes)
	}
}

func TestReconcileRetriesPendingCancellation(t *testing.T) {
	rev := approvedRevision(3)
	store, registry := newFakeStore(rev), newFakeRegistry()
	stageUntil(t, store, registry, 0)
	registry.failDeactivate[1] = errInjected
	uc := staging.NewUseCase(store, registry, fixedClock(cancelTime))
	if _, err := uc.Cancel(context.Background(), cancelInput(rev)); !errors.Is(err, staging.ErrRetirementPending) {
		t.Fatalf("Cancel: %v", err)
	}

	report, err := uc.Reconcile(context.Background(), 10)

	if err != nil || len(report.Outcomes) != 1 || !report.Outcomes[0].Retired || report.Outcomes[0].Closure != staging.ClosureCancelled {
		t.Fatalf("Reconcile = %+v, %v; want the cancellation retired", report, err)
	}
}

func TestReconcileBoundsItsWork(t *testing.T) {
	for _, limit := range []int{0, -1, staging.MaxReconcileBatch + 1} {
		store := newFakeStore(approvedRevision(3))
		if _, err := staging.NewUseCase(store, newFakeRegistry(), fixedClock(stageTime)).Reconcile(context.Background(), limit); !errors.Is(err, staging.ErrInvalidInput) {
			t.Errorf("limit %d: %v, want invalid input", limit, err)
		}
	}
	rev, expires := expiringRevision()
	store, registry := newFakeStore(rev), newFakeRegistry()
	stageUntil(t, store, registry, 0)

	report, err := staging.NewUseCase(store, registry, fixedClock(expires)).Reconcile(context.Background(), 1)

	if err != nil || len(report.Outcomes) != 1 {
		t.Fatalf("Reconcile = %+v, %v", report, err)
	}
	if !slices.Equal(store.listLimits, []int{1}) {
		t.Errorf("scan limits = %v, want only the expiry scan once the batch is full", store.listLimits)
	}
}

func TestStageAndCancelSerializeSoNoClosedReferenceStaysActive(t *testing.T) {
	rev := approvedRevision(3)
	store, registry := newFakeStore(rev), newFakeRegistry()
	inFlight, release := make(chan struct{}), make(chan struct{})
	var once sync.Once
	registry.beforeRegister = func() {
		once.Do(func() {
			close(inFlight)
			<-release
		})
	}
	uc := staging.NewUseCase(store, registry, fixedClock(stageTime))
	var stageErr error
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		_, stageErr = uc.Stage(context.Background(), stageInput(rev))
	}()
	<-inFlight
	cancelled := make(chan error, 1)
	go func() {
		_, err := uc.Cancel(context.Background(), cancelInput(rev))
		cancelled <- err
	}()
	close(release)
	wg.Wait()

	if err := <-cancelled; err != nil {
		t.Fatalf("Cancel: %v", err)
	}
	if stageErr != nil {
		t.Fatalf("Stage holding the revision: %v", stageErr)
	}
	stored := store.snapshot().Staging
	if stored.Status != staging.StatusClosed || stored.Retirement != staging.RetirementRetired {
		t.Fatalf("stored = %+v, want closed and retired", stored)
	}
	for _, ref := range stored.References {
		if _, active := registry.active(staging.SourceCapability, ref.SourceReference); active {
			t.Errorf("reference %d stayed active after cancellation", ref.Ordinal)
		}
	}
	if _, err := uc.Stage(context.Background(), stageInput(rev)); !errors.Is(err, staging.ErrClosed) {
		t.Fatalf("late Stage: %v, want ErrClosed", err)
	}
}

// reconcileOne runs a reconciliation that must process exactly one revision.
func reconcileOne(t *testing.T, uc *staging.UseCase) staging.ReconcileOutcome {
	t.Helper()
	report, err := uc.Reconcile(context.Background(), 10)
	if err != nil || len(report.Outcomes) != 1 {
		t.Fatalf("Reconcile = %+v, %v; want one outcome", report, err)
	}
	return report.Outcomes[0]
}

func TestReconcileRetriesRetirementOfReleasedRevisions(t *testing.T) {
	store, registry, shared := releasedFixture(t, 3)
	registry.failDeactivate[1] = errInjected
	uc := staging.NewUseCase(store, registry, fixedClock(stageTime))

	first := reconcileOne(t, uc)
	if !isReleased(first) || first.Retired || !errors.Is(first.Err, staging.ErrRetirementPending) {
		t.Fatalf("first outcome = %+v, want a released revision with retirement pending", first)
	}

	second := reconcileOne(t, uc)
	if !isReleased(second) || !second.Retired || second.Err != nil {
		t.Fatalf("second outcome = %+v, want retirement completed", second)
	}
	assertReleasedStaging(t, store.snapshot().Staging, staging.RetirementRetired, 2)
	if _, active := registry.active(staging.SourceCapability, shared); !active {
		t.Fatal("the newer revision's shared reference was deactivated")
	}
	if third, _ := uc.Reconcile(context.Background(), 10); len(third.Outcomes) != 0 {
		t.Fatalf("converged reconciliation still reports %+v", third.Outcomes)
	}
}

// isReleased reports an outcome of a released revision, which has no closure.
func isReleased(out staging.ReconcileOutcome) bool {
	return out.Released && !out.ClosedNow && out.Closure == ""
}

func TestReconcileSkipsRevisionsTheCallerAlreadyProcessed(t *testing.T) {
	store, registry, _ := releasedFixture(t, 3)
	calls := len(registry.calls)
	skip := releasedKey(store)

	report, err := staging.NewUseCase(store, registry, fixedClock(stageTime)).Reconcile(context.Background(), 10, skip)

	if err != nil || len(report.Outcomes) != 0 || len(registry.calls) != calls {
		t.Fatalf("Reconcile = %+v, %v; %d registry calls; want the skipped revision untouched", report, err, len(registry.calls)-calls)
	}
}
