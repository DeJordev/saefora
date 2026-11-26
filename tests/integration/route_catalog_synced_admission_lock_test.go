//go:build integration

package integration_test

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/DeJordev/saefora/internal/routecatalog"
	"github.com/DeJordev/saefora/internal/routecatalog/duplicates"
	"github.com/DeJordev/saefora/internal/routecatalog/staging"
	"github.com/DeJordev/saefora/internal/routecatalog/syncedroute"
)

func TestRouteCatalogSyncedAdmissionLock_ResolvesConcurrentDuplicates(t *testing.T) {
	refusal := errors.New("admission interrupted after assessment")
	for _, tc := range []struct {
		name     string
		firstErr error
	}{
		{name: "first commits"},
		{name: "first rolls back", firstErr: refusal},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f, xunta, osm := duplicateAdmissionFixture(t)
			store, release := holdAssessment(f.store, tc.firstErr)
			defer release()

			first := startHeldAdmission(t, store, xunta)
			second := startAdmission(t, f.synced(nil), osm)
			waitForAdmissionLock(t, f, second)
			release()

			a, err := first.result(t)
			if !errors.Is(err, tc.firstErr) {
				t.Fatalf("first admission: %v, want %v", err, tc.firstErr)
			}
			b, err := second.result(t)
			if tc.firstErr != nil {
				assertIdentityRoute(t, f, xunta.Identity, syncedroute.Admission{})
				assertSavedAdmission(t, f, osm.Identity, b, err)
				return
			}
			assertSavedAdmission(t, f, xunta.Identity, a, nil)
			assertConcurrentDuplicate(t, a, err)
			assertIdentityRoute(t, f, osm.Identity, syncedroute.Admission{})
		})
	}
}

func TestRouteCatalogSyncedAdmissionLock_CancelsWaitWithoutWriting(t *testing.T) {
	f, xunta, osm := duplicateAdmissionFixture(t)
	refusal := errors.New("admission interrupted after assessment")
	store, release := holdAssessment(f.store, refusal)
	defer release()

	first := startHeldAdmission(t, store, xunta)
	second := startAdmission(t, f.synced(nil), osm)
	waitForAdmissionLock(t, f, second)

	second.cancel()
	b, err := second.result(t)
	if b != (syncedroute.Admission{}) || !errors.Is(err, context.Canceled) || !errors.Is(err, syncedroute.ErrStorageFailure) {
		t.Fatalf("cancelled admission = %+v, %v, want a retryable cancellation", b, err)
	}
	assertIdentityRoute(t, f, osm.Identity, syncedroute.Admission{})
	release()
	if _, err := first.result(t); !errors.Is(err, refusal) {
		t.Fatalf("first admission: %v, want %v", err, refusal)
	}

	b, err = startAdmission(t, f.synced(nil), osm).result(t)
	assertSavedAdmission(t, f, osm.Identity, b, err)
}

func TestRouteCatalogSyncedAdmissionLock_WaitsForPreparationWithoutBlockingAnotherRoute(t *testing.T) {
	f := newStagingFixture(t)
	record := syncedRecord(6)
	first := f.admit(t, record)
	registry := &blockingRegistry{Registry: f.registry, inFlight: make(chan struct{}), release: make(chan struct{})}
	release := sync.OnceFunc(func() { close(registry.release) })
	defer release()
	stager := staging.NewUseCase(f.store, registry, func() time.Time { return reviewTime })
	preparing := startAdmissionWork(t, func(ctx context.Context) (staging.Result, error) {
		return stager.Stage(ctx, staging.StageInput{RouteID: first.RouteID, RevisionNumber: 1, Origin: routecatalog.OriginSynced})
	})
	awaitAdmissionSignal(t, registry.inFlight, preparing)
	replacement := startAdmission(t, f.synced(nil), syncedChange(record, "ef"))
	waitForAdmissionLock(t, f, replacement)

	other := openStreetMapRecord(5)
	f.cleanCapturedRoute(t, other.Identity)
	unrelated, err := startAdmission(t, f.synced(nil), other).result(t)
	assertSavedAdmission(t, f, other.Identity, unrelated, err)
	release()
	if _, err := preparing.result(t); err != nil {
		t.Fatalf("prepare revision 1: %v", err)
	}
	next, err := replacement.result(t)
	if err != nil || next.RouteID != first.RouteID || next.RevisionNumber != 2 {
		t.Fatalf("replacement = %+v, %v, want revision 2 of %s", next, err, first.RouteID)
	}
	assertSyncedRevisions(t, f, first.RouteID, 2)
}

func duplicateAdmissionFixture(t *testing.T) (stagingFixture, syncedroute.Record, syncedroute.Record) {
	t.Helper()
	f := newStagingFixture(t)
	xunta, osm := syncedRecord(6), openStreetMapRecord(6)
	f.cleanCapturedRoute(t, xunta.Identity)
	f.cleanCapturedRoute(t, osm.Identity)
	return f, xunta, osm
}

func assertConcurrentDuplicate(t *testing.T, winner syncedroute.Admission, err error) {
	t.Helper()
	var omission *syncedroute.OmissionError
	if !errors.As(err, &omission) || omission.Reason != syncedroute.ReasonDuplicate || omission.Conflict == nil {
		t.Fatalf("second admission: %v, want duplicate with conflict", err)
	}
	conflict := omission.Conflict
	if conflict.RouteID != winner.RouteID || conflict.MatchKind != duplicates.MatchKindExact ||
		!slices.Equal(conflict.MatchedRevisionNumbers, []int{winner.RevisionNumber}) {
		t.Fatalf("conflict = %+v, want exact match with %+v", conflict, winner)
	}
}

func assertSavedAdmission(t *testing.T, f stagingFixture, id syncedroute.Identity, adm syncedroute.Admission, err error) {
	t.Helper()
	if err != nil || adm.RevisionNumber != 1 {
		t.Fatalf("admission = %+v, %v, want a new route", adm, err)
	}
	assertIdentityRoute(t, f, id, adm)
}

func assertIdentityRoute(t *testing.T, f stagingFixture, id syncedroute.Identity, adm syncedroute.Admission) {
	t.Helper()
	known, err := f.store.FindRoute(t.Context(), id)
	switch {
	case err != nil:
		t.Fatalf("find %v: %v", id, err)
	case adm == (syncedroute.Admission{}):
		if known != nil {
			t.Fatalf("%v persisted unexpectedly: %+v", id, known)
		}
	case known == nil || known.RouteID != adm.RouteID || known.Latest.Number != adm.RevisionNumber:
		t.Fatalf("find %v = %+v, want %+v", id, known, adm)
	}
}

// assessmentBarrier holds the real transaction after duplicate assessment.
type assessmentBarrier struct {
	syncedroute.Store
	assessed, released chan struct{}
	refusal            error
}

func holdAssessment(store syncedroute.Store, refusal error) (assessmentBarrier, func()) {
	barrier := assessmentBarrier{store, make(chan struct{}), make(chan struct{}), refusal}
	return barrier, sync.OnceFunc(func() { close(barrier.released) })
}

func (b assessmentBarrier) AdmitRevision(ctx context.Context, rev syncedroute.NewRevision, accept func(syncedroute.Assessment) error) error {
	return b.Store.AdmitRevision(ctx, rev, func(assessment syncedroute.Assessment) error {
		if err := accept(assessment); err != nil {
			return err
		}
		close(b.assessed)
		select {
		case <-b.released:
			return b.refusal
		case <-ctx.Done():
			return ctx.Err()
		}
	})
}

func startHeldAdmission(t *testing.T, store assessmentBarrier, record syncedroute.Record) *admissionWork[syncedroute.Admission] {
	t.Helper()
	// A first admission only needs the store until it has been committed.
	uc := syncedroute.NewUseCase(store, nil, nil, func() time.Time { return reviewTime })
	attempt := startAdmission(t, uc, record)
	awaitAdmissionSignal(t, store.assessed, attempt)
	return attempt
}

func startAdmission(t *testing.T, uc *syncedroute.UseCase, record syncedroute.Record) *admissionWork[syncedroute.Admission] {
	t.Helper()
	return startAdmissionWork(t, func(ctx context.Context) (syncedroute.Admission, error) {
		return uc.Admit(ctx, record)
	})
}

// admissionWork owns one bounded operation. Closing done publishes its result.
type admissionWork[T any] struct {
	cancel context.CancelFunc
	done   chan struct{}
	value  T
	err    error
}

func startAdmissionWork[T any](t *testing.T, run func(context.Context) (T, error)) *admissionWork[T] {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	work := &admissionWork[T]{cancel: cancel, done: make(chan struct{})}
	go func() {
		defer close(work.done)
		work.value, work.err = run(ctx)
	}()
	t.Cleanup(func() {
		cancel()
		work.result(t)
	})
	return work
}

func (w *admissionWork[T]) result(t *testing.T) (T, error) {
	t.Helper()
	select {
	case <-w.done:
		return w.value, w.err
	case <-time.After(15 * time.Second):
		t.Fatal("operation did not finish")
		var zero T
		return zero, nil
	}
}

func awaitAdmissionSignal[T any](t *testing.T, signal <-chan struct{}, work *admissionWork[T]) {
	t.Helper()
	select {
	case <-signal:
	case <-work.done:
		t.Fatalf("operation returned before reaching the barrier: %+v, %v", work.value, work.err)
	case <-time.After(15 * time.Second):
		t.Fatal("operation did not reach the barrier")
	}
}

func waitForAdmissionLock(t *testing.T, f stagingFixture, work *admissionWork[syncedroute.Admission]) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	tick := time.NewTicker(20 * time.Millisecond)
	defer tick.Stop()
	for {
		var waiting bool
		if err := f.pool.QueryRow(ctx, `
			SELECT EXISTS (SELECT 1 FROM pg_locks
			WHERE locktype = 'advisory' AND NOT granted
			AND database = (SELECT oid FROM pg_database WHERE datname = current_database()))`).Scan(&waiting); err != nil {
			t.Fatalf("observe admission wait: %v", err)
		}
		if waiting {
			return
		}
		select {
		case <-work.done:
			t.Fatalf("admission returned without waiting: %+v, %v", work.value, work.err)
		case <-ctx.Done():
			t.Fatal("admission did not wait for an advisory lock")
		case <-tick.C:
		}
	}
}
