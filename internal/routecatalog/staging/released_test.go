package staging_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/DeJordev/saefora/internal/routecatalog/staging"
)

// releasedFixture stages an approved revision with n points through the fake
// registry, then releases it as a publication switch does: the staging stays
// ready and its retirement becomes pending. A later revision of the same
// route is registered at the same coordinates, so every target is shared.
func releasedFixture(t *testing.T, n int) (*fakeStore, *fakeRegistry, string) {
	t.Helper()
	rev := approvedRevision(n)
	store, registry := newFakeStore(rev), newFakeRegistry()
	uc := staging.NewUseCase(store, registry, fixedClock(stageTime))
	if _, err := uc.Stage(context.Background(), staging.StageInput{RouteID: rev.RouteID, RevisionNumber: rev.Number}); err != nil {
		t.Fatalf("stage: %v", err)
	}
	shared := staging.SourceReference(rev.RouteID, rev.Number+1, 0)
	if _, err := registry.Register(context.Background(), staging.SourceCapability, shared, pointAt(0)); err != nil {
		t.Fatalf("register newer revision: %v", err)
	}
	store.rev.Staging.Retirement = staging.RetirementPending
	return store, registry, shared
}

func releasedKey(store *fakeStore) staging.RevisionKey {
	return staging.RevisionKey{RouteID: store.rev.RouteID, RevisionNumber: store.rev.Number}
}

func TestRetireReleasedDeactivatesOnlyThisRevisionsReferences(t *testing.T) {
	for _, n := range []int{3, 5} {
		store, registry, shared := releasedFixture(t, n)

		retired, err := staging.NewUseCase(store, registry, fixedClock(stageTime)).RetireReleased(context.Background(), releasedKey(store))
		if err != nil || !retired {
			t.Fatalf("%d points: RetireReleased = %v, %v; want retired", n, retired, err)
		}

		assertReleasedStaging(t, store.snapshot().Staging, staging.RetirementRetired, 1)
		assertDeactivatedInOrder(t, store.snapshot().Staging.References, registry.callsOf("deactivate"))
		if _, active := registry.active(staging.SourceCapability, shared); !active {
			t.Fatalf("%d points: the newer revision's shared reference was deactivated", n)
		}
	}
}

// assertReleasedStaging checks that a released staging stays ready with the
// given retirement status and attempt count.
func assertReleasedStaging(t *testing.T, st *staging.Staging, retirement staging.RetirementStatus, attempts int) {
	t.Helper()
	if st.Status != staging.StatusReady || st.Retirement != retirement || st.RetirementAttempts != attempts {
		t.Fatalf("staging = %+v, want ready, %s after %d attempts", st, retirement, attempts)
	}
}

// assertDeactivatedInOrder checks that every reference kept its target and was
// deactivated, once each and in editorial order.
func assertDeactivatedInOrder(t *testing.T, refs []staging.Reference, calls []string) {
	t.Helper()
	want := make([]string, len(refs))
	for i, ref := range refs {
		want[i] = "deactivate " + ref.SourceReference
		if ref.Retired != staging.RetiredDeactivated || ref.TargetRevision == 0 {
			t.Fatalf("reference %d = %+v, want deactivated with its target kept", i, ref)
		}
	}
	if !slices.Equal(calls, want) {
		t.Fatalf("deactivations = %v, want %v", calls, want)
	}
}

func TestRetireReleasedKeepsFailuresPendingAndResumesOnlyThem(t *testing.T) {
	for _, tc := range []struct {
		name  string
		setup func(*fakeStore, *fakeRegistry)
	}{
		{"deactivation fails", func(_ *fakeStore, r *fakeRegistry) { r.failDeactivate[2] = errInjected }},
		{"outcome write fails", func(s *fakeStore, _ *fakeRegistry) { s.failRetirement[1] = errInjected }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store, registry, _ := releasedFixture(t, 3)
			tc.setup(store, registry)
			uc := staging.NewUseCase(store, registry, fixedClock(stageTime))

			retired, err := uc.RetireReleased(context.Background(), releasedKey(store))
			if retired || !errors.Is(err, staging.ErrRetirementPending) || !errors.Is(err, errInjected) {
				t.Fatalf("first attempt = %v, %v; want pending with its cause", retired, err)
			}
			assertReleasedStaging(t, store.snapshot().Staging, staging.RetirementPending, 1)
			first := len(registry.callsOf("deactivate"))

			retired, err = uc.RetireReleased(context.Background(), releasedKey(store))
			if err != nil || !retired {
				t.Fatalf("retry = %v, %v; want retired", retired, err)
			}
			if again := len(registry.callsOf("deactivate")) - first; again != 1 {
				t.Fatalf("retry made %d deactivations, want only the pending one", again)
			}
		})
	}
}

func TestRetireReleasedAfterCompletionMakesNoCalls(t *testing.T) {
	store, registry, _ := releasedFixture(t, 3)
	uc := staging.NewUseCase(store, registry, fixedClock(stageTime))
	if _, err := uc.RetireReleased(context.Background(), releasedKey(store)); err != nil {
		t.Fatalf("first retirement: %v", err)
	}
	calls := len(registry.calls)

	retired, err := uc.RetireReleased(context.Background(), releasedKey(store))
	if err != nil || !retired || len(registry.calls) != calls || store.snapshot().Staging.RetirementAttempts != 1 {
		t.Fatalf("repeat = %v, %v with %d new calls", retired, err, len(registry.calls)-calls)
	}
}

func TestRetireReleasedRefusesRevisionsThatWereNotReleased(t *testing.T) {
	for _, tc := range []struct {
		name   string
		mutate func(*fakeStore)
		want   error
	}{
		{"ready without retirement", func(s *fakeStore) { s.rev.Staging.Retirement = "" }, staging.ErrWrongState},
		{"never staged", func(s *fakeStore) { s.rev.Staging = nil }, staging.ErrWrongState},
		{"closed staging", func(s *fakeStore) {
			s.rev.Staging.Status = staging.StatusClosed
			s.rev.Staging.Closure = &staging.Closure{Kind: staging.ClosureCancelled, ClosedAt: stageTime}
		}, staging.ErrWrongState},
		{"missing revision", func(s *fakeStore) { s.missing = true }, staging.ErrNotFound},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store, registry, _ := releasedFixture(t, 3)
			tc.mutate(store)
			calls := len(registry.calls)

			retired, err := staging.NewUseCase(store, registry, fixedClock(stageTime)).RetireReleased(context.Background(), releasedKey(store))
			if retired || !errors.Is(err, tc.want) || len(registry.calls) != calls {
				t.Fatalf("RetireReleased = %v, %v with %d calls; want %v and no calls", retired, err, len(registry.calls)-calls, tc.want)
			}
		})
	}
	store := newFakeStore(approvedRevision(3))
	if _, err := staging.NewUseCase(store, newFakeRegistry(), fixedClock(stageTime)).RetireReleased(context.Background(), staging.RevisionKey{}); !errors.Is(err, staging.ErrInvalidInput) || store.sessions != 0 {
		t.Fatalf("invalid key: %v after %d sessions", err, store.sessions)
	}
}

// A released revision is closed for publication: it cannot be staged again,
// cancelled or closed by expiry, so nothing can overwrite its retirement.
// Reconciliation only resumes that retirement.
func TestReleasedRevisionIsClosedForPublication(t *testing.T) {
	store, registry, _ := releasedFixture(t, 3)
	expired := stageTime.Add(-time.Hour)
	store.rev.PermissionExpiresAt = &expired
	uc := staging.NewUseCase(store, registry, fixedClock(stageTime))
	key := releasedKey(store)
	before := store.snapshot()

	if _, err := uc.Stage(context.Background(), staging.StageInput{RouteID: key.RouteID, RevisionNumber: key.RevisionNumber}); !errors.Is(err, staging.ErrClosed) {
		t.Fatalf("Stage = %v, want ErrClosed", err)
	}
	if _, err := uc.Cancel(context.Background(), cancelInput(store.rev)); !errors.Is(err, staging.ErrClosed) {
		t.Fatalf("Cancel = %v, want ErrClosed", err)
	}
	report, err := uc.Reconcile(context.Background(), staging.MaxReconcileBatch)
	if err != nil || len(report.Outcomes) != 1 || report.Outcomes[0].ClosedNow || !report.Outcomes[0].Released || !report.Outcomes[0].Retired {
		t.Fatalf("Reconcile = %+v, %v; want only the release's retirement resumed", report, err)
	}
	after := store.snapshot()
	if after.Staging.Status != before.Staging.Status || after.Staging.Closure != nil || after.Staging.Retirement != staging.RetirementRetired {
		t.Fatalf("released staging changed: %+v", after.Staging)
	}
}
