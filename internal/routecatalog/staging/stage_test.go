package staging_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/DeJordev/saefora/internal/forecast"
	"github.com/DeJordev/saefora/internal/routecatalog"
	"github.com/DeJordev/saefora/internal/routecatalog/staging"
)

func stageInput(rev staging.Revision) staging.StageInput {
	return staging.StageInput{RouteID: rev.RouteID, RevisionNumber: rev.Number}
}

func sourceReference(rev staging.Revision, ordinal int) string {
	return fmt.Sprintf("route/%s/revision/%d/point/%d", rev.RouteID, rev.Number, ordinal)
}

func TestStageRegistersEveryPointInEditorialOrder(t *testing.T) {
	for _, n := range []int{3, 5} {
		t.Run(fmt.Sprintf("%d points", n), func(t *testing.T) {
			rev := approvedRevision(n)
			// Editorial order differs from track order: ordinal 0 is the last vertex.
			slices.Reverse(rev.Points)
			for i := range rev.Points {
				rev.Points[i].Ordinal = i
			}
			store, registry := newFakeStore(rev), newFakeRegistry()

			result, err := staging.NewUseCase(store, registry, fixedClock(stageTime)).Stage(context.Background(), stageInput(rev))
			if err != nil {
				t.Fatalf("Stage: %v", err)
			}

			if result.Status != staging.StatusReady || len(result.Targets) != n {
				t.Fatalf("result = %+v, want ready with %d targets", result, n)
			}
			assertTargetsRegisteredInOrder(t, rev, registry, result)
			assertStoredReady(t, store, result)
			if store.snapshot().Published {
				t.Error("staging published the revision")
			}
		})
	}
}

func TestStageRepeatOfReadyStagingIsAConfirmation(t *testing.T) {
	rev := approvedRevision(4)
	store, registry := newFakeStore(rev), newFakeRegistry()
	uc := staging.NewUseCase(store, registry, fixedClock(stageTime))
	first, err := uc.Stage(context.Background(), stageInput(rev))
	if err != nil {
		t.Fatalf("first Stage: %v", err)
	}

	second, err := uc.Stage(context.Background(), stageInput(rev))
	if err != nil {
		t.Fatalf("repeat Stage: %v", err)
	}

	if !slices.Equal(first.Targets, second.Targets) || second.Status != staging.StatusReady {
		t.Errorf("repeat = %+v, want %+v", second, first)
	}
	if calls := registry.registerCalls(); len(calls) != 4 {
		t.Errorf("registry calls = %v, want only the first stage's four", calls)
	}
}

func TestStageResumesAfterRegistrationFailure(t *testing.T) {
	cases := map[string]int{"first": 1, "middle": 3, "last": 5}
	for name, failAt := range cases {
		t.Run(name, func(t *testing.T) {
			rev := approvedRevision(5)
			store, registry := newFakeStore(rev), newFakeRegistry()
			registry.failRegister[failAt] = errInjected
			uc := staging.NewUseCase(store, registry, fixedClock(stageTime))

			_, err := uc.Stage(context.Background(), stageInput(rev))

			assertSafeFailure(t, err, staging.ErrRegistryFailure)
			stored := store.snapshot().Staging
			if stored == nil || stored.Status != staging.StatusStaging || confirmed(stored) != failAt-1 {
				t.Fatalf("stored staging = %+v, want durable intent with %d confirmed points", stored, failAt-1)
			}

			result, err := uc.Stage(context.Background(), stageInput(rev))
			if err != nil {
				t.Fatalf("resumed Stage: %v", err)
			}
			if result.Status != staging.StatusReady || len(result.Targets) != 5 {
				t.Fatalf("resumed result = %+v", result)
			}
			// Only the failed point and those after it are registered again.
			if calls := registry.registerCalls(); len(calls) != 5+1 {
				t.Errorf("registry calls = %v, want %d", calls, 6)
			}
			if calls := registry.registerCalls(); calls[failAt-1] != calls[failAt] {
				t.Errorf("retry began at %q, want the failed point %q", calls[failAt], calls[failAt-1])
			}
		})
	}
}

func TestStageRecoversRegistrationWhoseResultWasNotSaved(t *testing.T) {
	rev := approvedRevision(3)
	store, registry := newFakeStore(rev), newFakeRegistry()
	store.failSave[1] = errInjected
	uc := staging.NewUseCase(store, registry, fixedClock(stageTime))

	_, err := uc.Stage(context.Background(), stageInput(rev))

	if !errors.Is(err, staging.ErrStorageFailure) || !errors.Is(err, errInjected) {
		t.Fatalf("Stage error = %v, want storage failure", err)
	}
	if _, active := registry.active(staging.SourceCapability, sourceReference(rev, 1)); !active {
		t.Fatal("uncertain registration is not active in the registry")
	}
	stored := store.snapshot().Staging
	if stored.References[1].TargetRevision != 0 || stored.References[1].SourceReference != sourceReference(rev, 1) {
		t.Fatalf("uncertain reference = %+v, want intent without a result", stored.References[1])
	}

	result, err := uc.Stage(context.Background(), stageInput(rev))
	if err != nil {
		t.Fatalf("resumed Stage: %v", err)
	}
	want, _ := registry.active(staging.SourceCapability, sourceReference(rev, 1))
	if result.Targets[1].TargetRevision != want.Revision {
		t.Errorf("recovered id %d, want %d", result.Targets[1].TargetRevision, want.Revision)
	}
	// Point 1 is retried under its prewritten key; point 2 was never attempted.
	wantCalls := []string{
		"register " + sourceReference(rev, 0), "register " + sourceReference(rev, 1),
		"register " + sourceReference(rev, 1), "register " + sourceReference(rev, 2),
	}
	if calls := registry.registerCalls(); !slices.Equal(calls, wantCalls) {
		t.Errorf("registry calls = %v, want %v", calls, wantCalls)
	}
}

func TestStageRefusesIneligibleRevisions(t *testing.T) {
	cases := map[string]struct {
		mutate func(*staging.Revision)
		want   error
	}{
		"draft":     {func(r *staging.Revision) { r.State = routecatalog.StateDraft }, staging.ErrWrongState},
		"validated": {func(r *staging.Revision) { r.State = routecatalog.StateValidated }, staging.ErrWrongState},
		"rejected":  {func(r *staging.Revision) { r.State = routecatalog.StateRejected }, staging.ErrWrongState},
		"consumed":  {func(r *staging.Revision) { r.Consumed = true }, staging.ErrWrongState},
		"published": {func(r *staging.Revision) { r.Published = true }, staging.ErrPublished},
		"cancelled": {func(r *staging.Revision) {
			r.Staging = &staging.Staging{Status: staging.StatusClosed, Closure: &staging.Closure{Kind: staging.ClosureCancelled}}
		}, staging.ErrClosed},
		"expired": {func(r *staging.Revision) { r.PermissionExpiresAt = &stageTime }, staging.ErrPermissionExpired},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			rev := approvedRevision(3)
			tc.mutate(&rev)
			store, registry := newFakeStore(rev), newFakeRegistry()

			_, err := staging.NewUseCase(store, registry, fixedClock(stageTime)).Stage(context.Background(), stageInput(rev))

			if !errors.Is(err, tc.want) {
				t.Fatalf("Stage error = %v, want %v", err, tc.want)
			}
			if calls := registry.registerCalls(); len(calls) != 0 {
				t.Errorf("registry calls = %v, want none", calls)
			}
			if name != "cancelled" && store.snapshot().Staging != nil {
				t.Error("an ineligible revision gained a staging intent")
			}
		})
	}
}

func TestStageRejectsInconsistentStoredPoints(t *testing.T) {
	points := func(pairs ...int) []staging.StoredPoint {
		var out []staging.StoredPoint
		for i := 0; i < len(pairs); i += 2 {
			out = append(out, staging.StoredPoint{Ordinal: pairs[i], GPXIndex: pairs[i+1]})
		}
		return out
	}
	cases := map[string][]staging.StoredPoint{
		"zero":               nil,
		"fewer than three":   points(0, 0, 1, 1),
		"more than five":     points(0, 0, 1, 1, 2, 2, 3, 3, 4, 4, 5, 5),
		"noncontiguous":      points(0, 0, 1, 1, 3, 3),
		"duplicate ordinal":  points(0, 0, 1, 1, 1, 2),
		"off the track":      points(0, 0, 1, 1, 2, len(track)),
		"negative gpx index": points(0, -1, 1, 1, 2, 2),
	}
	for name, stored := range cases {
		t.Run(name, func(t *testing.T) {
			rev := approvedRevision(3)
			rev.Points = stored
			store, registry := newFakeStore(rev), newFakeRegistry()

			_, err := staging.NewUseCase(store, registry, fixedClock(stageTime)).Stage(context.Background(), stageInput(rev))

			if !errors.Is(err, staging.ErrCorruptData) {
				t.Fatalf("Stage error = %v, want corrupt data", err)
			}
			if calls := registry.registerCalls(); len(calls) != 0 {
				t.Errorf("registry calls = %v, want none", calls)
			}
			if store.snapshot().Staging != nil {
				t.Error("inconsistent points gained a staging intent")
			}
		})
	}
}

func TestStageRejectsStoredIntentThatDisagreesWithTheRevision(t *testing.T) {
	cases := map[string]func(*staging.Staging){
		"coordinate mismatch":  func(s *staging.Staging) { s.References[1].Point.Latitude += 0.001 },
		"key mismatch":         func(s *staging.Staging) { s.References[2].SourceReference = "route/other" },
		"missing reference":    func(s *staging.Staging) { s.References = s.References[:2] },
		"corrupt prior id":     func(s *staging.Staging) { s.References[0].TargetRevision = -7 },
		"ready without result": func(s *staging.Staging) { s.Status = staging.StatusReady; s.References[2].TargetRevision = 0 },
	}
	for name, corrupt := range cases {
		t.Run(name, func(t *testing.T) {
			rev := approvedRevision(3)
			store, registry := newFakeStore(rev), newFakeRegistry()
			registry.failRegister[2] = errInjected
			uc := staging.NewUseCase(store, registry, fixedClock(stageTime))
			if _, err := uc.Stage(context.Background(), stageInput(rev)); !errors.Is(err, errInjected) {
				t.Fatalf("seeding Stage: %v", err)
			}
			corrupt(store.rev.Staging)
			before := len(registry.registerCalls())

			_, err := uc.Stage(context.Background(), stageInput(rev))

			if !errors.Is(err, staging.ErrCorruptData) {
				t.Fatalf("Stage error = %v, want corrupt data", err)
			}
			if calls := registry.registerCalls(); len(calls) != before {
				t.Errorf("registry calls after corruption = %v", calls[before:])
			}
			if status := store.snapshot().Staging.Status; status == staging.StatusReady && name != "ready without result" {
				t.Error("corrupt staging became ready")
			}
		})
	}
}

func TestStageRejectsInconsistentRegistryResults(t *testing.T) {
	cases := map[string]func(forecast.TargetReference) forecast.TargetReference{
		"other capability": func(r forecast.TargetReference) forecast.TargetReference { r.SourceCapability = "hiking"; return r },
		"other reference":  func(r forecast.TargetReference) forecast.TargetReference { r.SourceReference += "x"; return r },
		"moved coordinate": func(r forecast.TargetReference) forecast.TargetReference { r.Point.Longitude += 0.01; return r },
		"inactive": func(r forecast.TargetReference) forecast.TargetReference {
			closed := stageTime
			r.ValidUntil = &closed
			return r
		},
		"zero revision": func(r forecast.TargetReference) forecast.TargetReference { r.Revision = 0; return r },
	}
	for name, tamper := range cases {
		t.Run(name, func(t *testing.T) {
			rev := approvedRevision(3)
			store, registry := newFakeStore(rev), newFakeRegistry()
			registry.tamper = tamper

			_, err := staging.NewUseCase(store, registry, fixedClock(stageTime)).Stage(context.Background(), stageInput(rev))

			if !errors.Is(err, staging.ErrConflict) {
				t.Fatalf("Stage error = %v, want conflict", err)
			}
			stored := store.snapshot().Staging
			if stored.Status != staging.StatusStaging || confirmed(stored) != 0 {
				t.Errorf("stored staging = %+v, want no saved result", stored)
			}
		})
	}
}

func TestStagePermissionExpiryBoundary(t *testing.T) {
	t.Run("just before the instant", func(t *testing.T) {
		rev := approvedRevision(3)
		expires := stageTime.Add(time.Nanosecond)
		rev.PermissionExpiresAt = &expires
		store, registry := newFakeStore(rev), newFakeRegistry()

		result, err := staging.NewUseCase(store, registry, fixedClock(stageTime)).Stage(context.Background(), stageInput(rev))

		if err != nil || result.Status != staging.StatusReady {
			t.Fatalf("Stage = %+v, %v; want ready", result, err)
		}
	})
	t.Run("reached between registrations", func(t *testing.T) {
		rev := approvedRevision(3)
		expires := stageTime.Add(3 * time.Second)
		rev.PermissionExpiresAt = &expires
		store, registry := newFakeStore(rev), newFakeRegistry()
		tick := stageTime
		clock := func() time.Time { tick = tick.Add(time.Second); return tick }

		_, err := staging.NewUseCase(store, registry, clock).Stage(context.Background(), stageInput(rev))

		if !errors.Is(err, staging.ErrPermissionExpired) {
			t.Fatalf("Stage error = %v, want permission expired", err)
		}
		if calls := registry.registerCalls(); len(calls) != 1 {
			t.Errorf("registry calls = %v, want one before expiry", calls)
		}
		if stored := store.snapshot().Staging; stored.Status != staging.StatusStaging {
			t.Errorf("status = %s, want incomplete", stored.Status)
		}
	})
	t.Run("reached before marking ready", func(t *testing.T) {
		rev := approvedRevision(3)
		expires := stageTime.Add(5 * time.Second)
		rev.PermissionExpiresAt = &expires
		store, registry := newFakeStore(rev), newFakeRegistry()
		tick := stageTime
		clock := func() time.Time { tick = tick.Add(time.Second); return tick }

		_, err := staging.NewUseCase(store, registry, clock).Stage(context.Background(), stageInput(rev))

		if !errors.Is(err, staging.ErrPermissionExpired) {
			t.Fatalf("Stage error = %v, want permission expired", err)
		}
		if stored := store.snapshot().Staging; stored.Status != staging.StatusStaging || confirmed(stored) != 3 {
			t.Errorf("stored = %+v, want confirmed but not ready", stored)
		}
	})
}

func TestStageReportsIntentAndReadinessStorageFailures(t *testing.T) {
	t.Run("intent", func(t *testing.T) {
		rev := approvedRevision(3)
		store, registry := newFakeStore(rev), newFakeRegistry()
		store.failCreate = errInjected

		_, err := staging.NewUseCase(store, registry, fixedClock(stageTime)).Stage(context.Background(), stageInput(rev))

		if !errors.Is(err, staging.ErrStorageFailure) || len(registry.registerCalls()) != 0 {
			t.Fatalf("Stage error = %v, calls %v; want storage failure before any registration", err, registry.registerCalls())
		}
	})
	t.Run("ready", func(t *testing.T) {
		rev := approvedRevision(3)
		store, registry := newFakeStore(rev), newFakeRegistry()
		store.failReady = errInjected
		uc := staging.NewUseCase(store, registry, fixedClock(stageTime))

		if _, err := uc.Stage(context.Background(), stageInput(rev)); !errors.Is(err, staging.ErrStorageFailure) {
			t.Fatalf("Stage error = %v, want storage failure", err)
		}
		store.failReady = nil
		if result, err := uc.Stage(context.Background(), stageInput(rev)); err != nil || result.Status != staging.StatusReady {
			t.Fatalf("resumed Stage = %+v, %v", result, err)
		}
		if calls := registry.registerCalls(); len(calls) != 3 {
			t.Errorf("registry calls = %v, want no re-registration of confirmed points", calls)
		}
	})
}

func TestStageValidatesIdentityBeforeStorage(t *testing.T) {
	cases := map[string]staging.StageInput{
		"nil route":         {RouteID: uuid.Nil, RevisionNumber: 1},
		"zero revision":     {RouteID: uuid.New(), RevisionNumber: 0},
		"overflow revision": {RouteID: uuid.New(), RevisionNumber: 1 << 31},
	}
	for name, in := range cases {
		t.Run(name, func(t *testing.T) {
			store := newFakeStore(approvedRevision(3))

			_, err := staging.NewUseCase(store, newFakeRegistry(), fixedClock(stageTime)).Stage(context.Background(), in)

			if !errors.Is(err, staging.ErrInvalidInput) || store.sessions != 0 {
				t.Fatalf("Stage error = %v after %d sessions, want invalid input before storage", err, store.sessions)
			}
		})
	}
}

func TestStageMissingRevision(t *testing.T) {
	store := newFakeStore(approvedRevision(3))
	store.missing = true

	_, err := staging.NewUseCase(store, newFakeRegistry(), fixedClock(stageTime)).Stage(context.Background(), stageInput(store.rev))

	if !errors.Is(err, staging.ErrNotFound) {
		t.Fatalf("Stage error = %v, want not found", err)
	}
}

func TestStageErrorsNeverQuoteCoordinates(t *testing.T) {
	rev := approvedRevision(3)
	store, registry := newFakeStore(rev), newFakeRegistry()
	registry.tamper = func(r forecast.TargetReference) forecast.TargetReference { r.Point.Latitude = 1; return r }

	_, err := staging.NewUseCase(store, registry, fixedClock(stageTime)).Stage(context.Background(), stageInput(rev))

	if err == nil || strings.Contains(err.Error(), "42.88") || err.Error() != staging.ErrConflict.Error() {
		t.Fatalf("outward error %q must be exactly the safe category", err)
	}
}

func confirmed(s *staging.Staging) int {
	n := 0
	for _, ref := range s.References {
		if ref.TargetRevision != 0 {
			n++
		}
	}
	return n
}

// assertTargetsRegisteredInOrder checks that every target is the active
// registry association of its deterministic key, registered in editorial
// order at the track vertex its point selects.
func assertTargetsRegisteredInOrder(t *testing.T, rev staging.Revision, registry *fakeRegistry, result staging.Result) {
	t.Helper()
	var wantCalls []string
	for ordinal, target := range result.Targets {
		key := sourceReference(rev, ordinal)
		wantCalls = append(wantCalls, "register "+key)
		registered, active := registry.active(staging.SourceCapability, key)
		if !active || target.Ordinal != ordinal || target.SourceReference != key || target.TargetRevision != registered.Revision {
			t.Errorf("target %d = %+v, registry %+v (active %v)", ordinal, target, registered, active)
		}
		if registered.Point != pointAt(rev.Points[ordinal].GPXIndex) {
			t.Errorf("ordinal %d registered at %+v, want track vertex %d", ordinal, registered.Point, rev.Points[ordinal].GPXIndex)
		}
	}
	if calls := registry.registerCalls(); !slices.Equal(calls, wantCalls) {
		t.Errorf("registry calls = %v, want %v", calls, wantCalls)
	}
}

func assertStoredReady(t *testing.T, store *fakeStore, result staging.Result) {
	t.Helper()
	stored := store.snapshot().Staging
	if stored == nil || stored.Status != staging.StatusReady {
		t.Fatalf("stored staging = %+v, want ready", stored)
	}
	for i, ref := range stored.References {
		if ref.TargetRevision != result.Targets[i].TargetRevision {
			t.Errorf("stored ordinal %d id %d, want %d", ref.Ordinal, ref.TargetRevision, result.Targets[i].TargetRevision)
		}
	}
}

// assertSafeFailure checks the category, the retained injected cause and an
// outward message that is exactly the category.
func assertSafeFailure(t *testing.T, err, category error) {
	t.Helper()
	if !errors.Is(err, category) || !errors.Is(err, errInjected) {
		t.Fatalf("error = %v, want %v wrapping the injected cause", err, category)
	}
	if err.Error() != category.Error() {
		t.Errorf("outward error %q leaks detail", err.Error())
	}
}

func TestStageCorruptDataErrorIsExactlyTheCategory(t *testing.T) {
	rev := approvedRevision(3)
	rev.Points = rev.Points[:2]
	store := newFakeStore(rev)

	_, err := staging.NewUseCase(store, newFakeRegistry(), fixedClock(stageTime)).Stage(context.Background(), stageInput(rev))

	if !errors.Is(err, staging.ErrCorruptData) || err.Error() != staging.ErrCorruptData.Error() || errors.Unwrap(err) == nil {
		t.Fatalf("error %q must be the bare category with a retained cause", err)
	}
}
