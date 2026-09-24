package sync

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/DeJordev/saefora/internal/forecast/operations"
)

var boundaryModelRun = time.Date(2026, 9, 22, 0, 0, 0, 0, time.UTC)

// boundaryCoordinator returns a coordinator over one or two active targets
// that confirm the same run, wired to the given stores.
func boundaryCoordinator(targets int, runs *fakePassCoordinatorStore, store *fakeOperationalStore) (*SyncCoordinator, *sequencedNumericProvider) {
	points := []Point{{Longitude: -8.5, Latitude: 43.2}, {Longitude: -8.6, Latitude: 43.3}}
	registry := &fakeTargetRegistry{}
	provider := &sequencedNumericProvider{}
	for i := 0; i < targets; i++ {
		registry.active = append(registry.active, activeReference(TargetRevisionID(i+1), points[i]))
		provider.responses = append(provider.responses, confirmingForecast(boundaryModelRun, points[i]))
	}
	coordinator := newCoordinator(registry, provider, runs)
	if store != nil {
		coordinator.Operations = store
	}
	return coordinator, provider
}

func TestSyncCoordinatorRejectsNilContext(t *testing.T) {
	store := &fakeOperationalStore{}
	coordinator, provider := boundaryCoordinator(1, &fakePassCoordinatorStore{}, store)

	var ctx context.Context
	_, err := coordinator.Run(ctx)
	if err == nil {
		t.Fatal("expected a nil context to be rejected")
	}
	if store.job != 0 || store.finishCalls != 0 || provider.calls != 0 {
		t.Fatalf("expected no effect, got job=%d finishes=%d fetches=%d", store.job, store.finishCalls, provider.calls)
	}
}

func TestSyncCoordinatorStopsWhenJobCannotStart(t *testing.T) {
	startErr := errors.New("start failed")
	store := &fakeOperationalStore{startErr: startErr}
	coordinator, provider := boundaryCoordinator(1, &fakePassCoordinatorStore{}, store)

	_, err := coordinator.Run(context.Background())
	if !errors.Is(err, startErr) || !errors.Is(err, operations.ErrPersistence) {
		t.Fatalf("expected a persistence error wrapping the start cause, got %v", err)
	}
	if store.finishCalls != 0 || provider.calls != 0 {
		t.Fatalf("expected no finish and no fetch, got finishes=%d fetches=%d", store.finishCalls, provider.calls)
	}
}

func TestSyncCoordinatorSummarizesEmptyRegistryAsNoTargets(t *testing.T) {
	store := &fakeOperationalStore{}
	coordinator, _ := boundaryCoordinator(0, &fakePassCoordinatorStore{}, store)

	if _, err := coordinator.Run(context.Background()); err != nil {
		t.Fatalf("run: %v", err)
	}
	if store.finished.Outcome != operations.SyncOutcomeNoTargets || store.finished.RunID != nil || store.finished.FailureCategory != nil {
		t.Fatalf("expected a no-targets summary without run or failure, got %+v", store.finished)
	}
}

func TestSyncCoordinatorReportsRecordedGap(t *testing.T) {
	store := &fakeOperationalStore{gapRecorded: true}
	coordinator, _ := boundaryCoordinator(1, &fakePassCoordinatorStore{promoted: true}, store)

	result, err := coordinator.Run(context.Background())
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if result.Gaps != 1 || store.finished.Gaps != 1 {
		t.Fatalf("expected one gap in result and summary, got result=%d summary=%d", result.Gaps, store.finished.Gaps)
	}
}

// TestSyncCoordinatorStopsOnPassStoreFailures covers each store failure after
// the first run identity is confirmed: none may promote, and every one is a
// persistence failure wrapping its cause.
func TestSyncCoordinatorStopsOnPassStoreFailures(t *testing.T) {
	storeErr := errors.New("store failed")
	cases := []struct {
		name    string
		targets int
		runs    *fakePassCoordinatorStore
		store   *fakeOperationalStore
		fetches int
	}{
		{"observe run", 2, &fakePassCoordinatorStore{}, &fakeOperationalStore{observeErr: storeErr}, 1},
		{"attach job run", 2, &fakePassCoordinatorStore{}, &fakeOperationalStore{attachErr: storeErr}, 1},
		{"record attempt after the pass opened", 2, &fakePassCoordinatorStore{recordErr: storeErr, recordErrFor: 2}, &fakeOperationalStore{}, 2},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			coordinator, provider := boundaryCoordinator(tc.targets, tc.runs, tc.store)

			_, err := coordinator.Run(context.Background())
			if !errors.Is(err, storeErr) || !errors.Is(err, operations.ErrPersistence) {
				t.Fatalf("expected a persistence error wrapping the store cause, got %v", err)
			}
			if tc.runs.promoteCalls != 0 || provider.calls != tc.fetches {
				t.Fatalf("expected no promotion after %d fetches, got promotions=%d fetches=%d", tc.fetches, tc.runs.promoteCalls, provider.calls)
			}
		})
	}
}

func TestSyncCoordinatorStopsWhenFailureCategoryCannotBeRecorded(t *testing.T) {
	failureErr := errors.New("record failure category failed")
	pointA := Point{Longitude: -8.5, Latitude: 43.2}
	pointB := Point{Longitude: -8.6, Latitude: 43.3}
	registry := &fakeTargetRegistry{active: []TargetReference{activeReference(1, pointA), activeReference(2, pointB)}}
	provider := &sequencedNumericProvider{
		responses: []NumericForecast{confirmingForecast(boundaryModelRun, pointA), {}},
		errs:      map[int]error{1: errors.New("provider failed")},
	}
	runs := &fakePassCoordinatorStore{}
	coordinator := newCoordinator(registry, provider, runs)
	coordinator.Operations = &fakeOperationalStore{failureErr: failureErr}

	_, err := coordinator.Run(context.Background())
	if !errors.Is(err, failureErr) || !errors.Is(err, operations.ErrPersistence) {
		t.Fatalf("expected a persistence error wrapping the failure-category cause, got %v", err)
	}
	if runs.promoteCalls != 0 {
		t.Fatalf("expected no promotion, got %d", runs.promoteCalls)
	}
}
