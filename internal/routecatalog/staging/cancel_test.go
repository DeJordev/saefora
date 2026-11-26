package staging_test

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/DeJordev/saefora/internal/forecast"
	"github.com/DeJordev/saefora/internal/routecatalog"
	"github.com/DeJordev/saefora/internal/routecatalog/staging"
)

var cancelTime = stageTime.Add(time.Hour)

func cancelInput(rev staging.Revision) staging.CancelInput {
	return staging.CancelInput{RouteID: rev.RouteID, RevisionNumber: rev.Number, Actor: "editora", Reason: "O titular retirou o permiso."}
}

// stageUntil stages rev with the nth registry call failing, leaving an
// incomplete staging when failAt is within the points.
func stageUntil(t *testing.T, store *fakeStore, registry *fakeRegistry, failAt int) {
	t.Helper()
	if failAt > 0 {
		registry.failRegister[failAt] = errInjected
	}
	_, err := staging.NewUseCase(store, registry, fixedClock(stageTime)).Stage(context.Background(), stageInput(store.rev))
	if failAt > 0 && !errors.Is(err, errInjected) || failAt == 0 && err != nil {
		t.Fatalf("seeding Stage: %v", err)
	}
}

func assertClosedAndRetired(t *testing.T, store *fakeStore, result staging.ClosureResult, kind staging.ClosureKind) {
	t.Helper()
	stored := store.snapshot().Staging
	if stored == nil || stored.Status != staging.StatusClosed || stored.Closure.Kind != kind {
		t.Fatalf("stored staging = %+v, want closed by %s", stored, kind)
	}
	if stored.Retirement != staging.RetirementRetired || !result.Retired {
		t.Fatalf("retirement = %s (result %+v), want retired", stored.Retirement, result)
	}
	for _, ref := range stored.References {
		if ref.Retired == "" {
			t.Errorf("reference %d has no retirement outcome", ref.Ordinal)
		}
	}
}

func TestCancelBeforeStagingClosesWithoutRegistryCalls(t *testing.T) {
	rev := approvedRevision(3)
	store, registry := newFakeStore(rev), newFakeRegistry()
	uc := staging.NewUseCase(store, registry, fixedClock(cancelTime))

	result, err := uc.Cancel(context.Background(), cancelInput(rev))
	if err != nil {
		t.Fatalf("Cancel: %v", err)
	}

	assertClosedAndRetired(t, store, result, staging.ClosureCancelled)
	closure := store.snapshot().Staging.Closure
	if closure.Actor != "editora" || closure.Reason != cancelInput(rev).Reason || !closure.ClosedAt.Equal(cancelTime) {
		t.Errorf("closure = %+v, want actor, reason and decision time", closure)
	}
	if len(registry.calls) != 0 {
		t.Errorf("registry calls = %v, want none", registry.calls)
	}
	if _, err := uc.Stage(context.Background(), stageInput(rev)); !errors.Is(err, staging.ErrClosed) {
		t.Fatalf("Stage after cancellation: %v, want ErrClosed", err)
	}
	if calls := registry.registerCalls(); len(calls) != 0 {
		t.Errorf("cancelled revision registered %v", calls)
	}
}

func TestCancelDuringIncompleteStagingRetiresEveryIntendedKey(t *testing.T) {
	rev := approvedRevision(3)
	store, registry := newFakeStore(rev), newFakeRegistry()
	// Point 0 is confirmed, point 1's result is uncertain, point 2 was never attempted.
	store.failSave[1] = errInjected
	_, err := staging.NewUseCase(store, registry, fixedClock(stageTime)).Stage(context.Background(), stageInput(rev))
	if !errors.Is(err, errInjected) {
		t.Fatalf("seeding Stage: %v", err)
	}

	result, err := staging.NewUseCase(store, registry, fixedClock(cancelTime)).Cancel(context.Background(), cancelInput(rev))
	if err != nil {
		t.Fatalf("Cancel: %v", err)
	}

	assertClosedAndRetired(t, store, result, staging.ClosureCancelled)
	want := []staging.RetirementOutcome{staging.RetiredDeactivated, staging.RetiredDeactivated, staging.RetiredNeverRegistered}
	for i, ref := range store.snapshot().Staging.References {
		if ref.Retired != want[i] {
			t.Errorf("reference %d retired as %q, want %q", i, ref.Retired, want[i])
		}
		if _, active := registry.active(staging.SourceCapability, ref.SourceReference); active {
			t.Errorf("reference %d is still active", i)
		}
	}
}

func TestCancelAfterReadyRetiresOnlyThisRevisionsKeys(t *testing.T) {
	rev := approvedRevision(3)
	store, registry := newFakeStore(rev), newFakeRegistry()
	// A published revision of the same route shares point 0's coordinate.
	publishedKey := staging.SourceReference(rev.RouteID, 1, 0)
	shared, err := registry.Register(context.Background(), staging.SourceCapability, publishedKey, pointAt(0))
	if err != nil {
		t.Fatalf("register published reference: %v", err)
	}
	stageUntil(t, store, registry, 0)

	result, err := staging.NewUseCase(store, registry, fixedClock(cancelTime)).Cancel(context.Background(), cancelInput(rev))
	if err != nil {
		t.Fatalf("Cancel: %v", err)
	}

	assertClosedAndRetired(t, store, result, staging.ClosureCancelled)
	still, active := registry.active(staging.SourceCapability, publishedKey)
	if !active || still.Revision != shared.Revision {
		t.Errorf("published reference = %+v (active %v), want untouched", still, active)
	}
	for _, call := range registry.callsOf("deactivate") {
		if call == "deactivate "+publishedKey {
			t.Error("cancellation deactivated the published revision's key")
		}
	}
}

func TestCancelKeepsRetirementPendingUntilEveryOutcomeIsSaved(t *testing.T) {
	cases := map[string]func(*fakeStore, *fakeRegistry){
		"deactivation fails":  func(_ *fakeStore, r *fakeRegistry) { r.failDeactivate[2] = errInjected },
		"outcome write fails": func(s *fakeStore, _ *fakeRegistry) { s.failRetirement[1] = errInjected },
		"registry reports still active": func(_ *fakeStore, r *fakeRegistry) {
			first := true
			r.tamperDeactivate = func(ref forecast.TargetReference) forecast.TargetReference {
				if first {
					first, ref.ValidUntil = false, nil
				}
				return ref
			}
		},
	}
	for name, inject := range cases {
		t.Run(name, func(t *testing.T) {
			rev := approvedRevision(3)
			store, registry := newFakeStore(rev), newFakeRegistry()
			stageUntil(t, store, registry, 0)
			inject(store, registry)
			uc := staging.NewUseCase(store, registry, fixedClock(cancelTime))

			result, err := uc.Cancel(context.Background(), cancelInput(rev))

			assertRetirementPending(t, store, result, err)
			retiredBefore := len(registry.callsOf("deactivate"))

			result, err = uc.Cancel(context.Background(), cancelInput(rev))
			if err != nil {
				t.Fatalf("repeated Cancel: %v", err)
			}
			assertClosedAndRetired(t, store, result, staging.ClosureCancelled)
			if retried := len(registry.callsOf("deactivate")) - retiredBefore; retried != 1 {
				t.Errorf("repeat deactivated %d keys, want only the pending one", retried)
			}
		})
	}
}

func TestCancelRepeatKeepsTheFirstDecision(t *testing.T) {
	rev := approvedRevision(3)
	store, registry := newFakeStore(rev), newFakeRegistry()
	if _, err := staging.NewUseCase(store, registry, fixedClock(cancelTime)).Cancel(context.Background(), cancelInput(rev)); err != nil {
		t.Fatalf("Cancel: %v", err)
	}
	again := cancelInput(rev)
	again.Actor, again.Reason = "outra", "Outro motivo."

	result, err := staging.NewUseCase(store, registry, fixedClock(cancelTime.Add(time.Hour))).Cancel(context.Background(), again)

	if err != nil || !result.Retired {
		t.Fatalf("repeated Cancel = %+v, %v", result, err)
	}
	closure := store.snapshot().Staging.Closure
	if closure.Actor != "editora" || !closure.ClosedAt.Equal(cancelTime) || !result.Closure.ClosedAt.Equal(cancelTime) {
		t.Errorf("closure = %+v, result %+v; want the first cancellation", closure, result.Closure)
	}
}

func TestCancelRefusesRevisionsItCannotClose(t *testing.T) {
	cases := map[string]struct {
		mutate func(*staging.Revision)
		want   error
	}{
		"draft":     {func(r *staging.Revision) { r.State = routecatalog.StateDraft }, staging.ErrWrongState},
		"validated": {func(r *staging.Revision) { r.State = routecatalog.StateValidated }, staging.ErrWrongState},
		"rejected":  {func(r *staging.Revision) { r.State = routecatalog.StateRejected }, staging.ErrWrongState},
		"published": {func(r *staging.Revision) { r.Published = true }, staging.ErrPublished},
		"closed by expiry": {func(r *staging.Revision) {
			r.Staging = &staging.Staging{Status: staging.StatusClosed, Closure: &staging.Closure{Kind: staging.ClosurePermissionExpired}}
		}, staging.ErrClosed},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			rev := approvedRevision(3)
			tc.mutate(&rev)
			store, registry := newFakeStore(rev), newFakeRegistry()

			_, err := staging.NewUseCase(store, registry, fixedClock(cancelTime)).Cancel(context.Background(), cancelInput(rev))

			if !errors.Is(err, tc.want) {
				t.Fatalf("Cancel error = %v, want %v", err, tc.want)
			}
			if len(registry.calls) != 0 {
				t.Errorf("registry calls = %v, want none", registry.calls)
			}
			if stored := store.snapshot().Staging; name != "closed by expiry" && stored != nil {
				t.Errorf("refused cancellation stored %+v", stored)
			}
		})
	}
}

func TestCancelValidatesInputBeforeStorage(t *testing.T) {
	rev := approvedRevision(3)
	cases := map[string]func(*staging.CancelInput){
		"nil route":     func(in *staging.CancelInput) { in.RouteID = uuid.Nil },
		"zero revision": func(in *staging.CancelInput) { in.RevisionNumber = 0 },
		"blank actor":   func(in *staging.CancelInput) { in.Actor = " \t" },
		"blank reason":  func(in *staging.CancelInput) { in.Reason = "" },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			store := newFakeStore(rev)
			in := cancelInput(rev)
			mutate(&in)

			_, err := staging.NewUseCase(store, newFakeRegistry(), fixedClock(cancelTime)).Cancel(context.Background(), in)

			if !errors.Is(err, staging.ErrInvalidInput) || store.sessions != 0 {
				t.Fatalf("Cancel error = %v after %d sessions, want invalid input before storage", err, store.sessions)
			}
		})
	}
}

func TestCloseSyncedRefusesRevisionsOutsideThePrivateSyncedPath(t *testing.T) {
	cases := map[string]struct {
		change func(*staging.Revision)
		want   error
	}{
		"manual":    {func(r *staging.Revision) { r.Origin = routecatalog.OriginManual }, staging.ErrWrongState},
		"draft":     {func(r *staging.Revision) { r.State = routecatalog.StateDraft }, staging.ErrWrongState},
		"consumed":  {func(r *staging.Revision) { r.Consumed = true }, staging.ErrWrongState},
		"published": {func(r *staging.Revision) { r.Published = true }, staging.ErrPublished},
		"released": {func(r *staging.Revision) {
			r.Staging = &staging.Staging{Status: staging.StatusReady, Retirement: staging.RetirementPending}
		}, staging.ErrClosed},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			rev := approvedRevision(3)
			rev.Origin, rev.State = routecatalog.OriginSynced, routecatalog.StateValidated
			tc.change(&rev)
			store, registry := newFakeStore(rev), newFakeRegistry()
			uc := staging.NewUseCase(store, registry, fixedClock(cancelTime))

			result, err := uc.CloseSynced(context.Background(), cancelInput(rev))

			got := store.snapshot().Staging
			if !errors.Is(err, tc.want) || result.Closure.Kind != "" || len(registry.calls) != 0 {
				t.Fatalf("CloseSynced = %+v, %v, calls %v, want %v", result, err, registry.calls, tc.want)
			}
			if !reflect.DeepEqual(got, rev.Staging) {
				t.Fatalf("refused close changed staging from %+v to %+v", rev.Staging, got)
			}
		})
	}
}

func TestCancelRetiresInEditorialOrderWithAtMostFiveCalls(t *testing.T) {
	rev := approvedRevision(5)
	store, registry := newFakeStore(rev), newFakeRegistry()
	stageUntil(t, store, registry, 0)

	if _, err := staging.NewUseCase(store, registry, fixedClock(cancelTime)).Cancel(context.Background(), cancelInput(rev)); err != nil {
		t.Fatalf("Cancel: %v", err)
	}

	var want []string
	for i := 0; i < 5; i++ {
		want = append(want, "deactivate "+staging.SourceReference(rev.RouteID, rev.Number, i))
	}
	if calls := registry.callsOf("deactivate"); !slices.Equal(calls, want) {
		t.Errorf("deactivations = %v, want %v", calls, want)
	}
}

// assertRetirementPending checks a durable closure whose first retirement
// attempt failed with a safe outward error.
func assertRetirementPending(t *testing.T, store *fakeStore, result staging.ClosureResult, err error) {
	t.Helper()
	if !errors.Is(err, staging.ErrRetirementPending) || err.Error() != staging.ErrRetirementPending.Error() {
		t.Fatalf("Cancel error = %v, want safe retirement pending", err)
	}
	stored := store.snapshot().Staging
	if result.Retired || stored.Status != staging.StatusClosed || stored.Retirement != staging.RetirementPending || stored.RetirementAttempts != 1 {
		t.Fatalf("after failure: result %+v, stored %+v; want closed with pending retirement", result, stored)
	}
}
