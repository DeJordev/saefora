package sync

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/DeJordev/saefora/internal/forecast/operations"
)

// fakeRetryCounter stands in for the provider client's lifetime counter. It
// starts above zero so a test proves the job reports a delta, not a total.
type fakeRetryCounter struct {
	value int64
}

func (c *fakeRetryCounter) Retries() int64 {
	return c.value
}

func TestSyncCoordinatorReportsJobRetriesForEveryOutcome(t *testing.T) {
	modelRun := time.Date(2026, 9, 22, 0, 0, 0, 0, time.UTC)
	pointA := Point{Longitude: -8.5, Latitude: 43.2}
	pointB := Point{Longitude: -8.6, Latitude: 43.3}

	tests := []struct {
		name        string
		responses   []NumericForecast
		errs        map[int]error
		cancelAfter bool
		wantOutcome operations.SyncOutcome
	}{
		{
			name:        "complete",
			responses:   []NumericForecast{confirmingForecast(modelRun, pointA), confirmingForecast(modelRun, pointB)},
			wantOutcome: operations.SyncOutcomeComplete,
		},
		{
			name:        "partial",
			responses:   []NumericForecast{confirmingForecast(modelRun, pointA)},
			errs:        map[int]error{1: errors.New("provider unavailable")},
			wantOutcome: operations.SyncOutcomePartial,
		},
		{
			name:        "failed without a confirmed run",
			errs:        map[int]error{0: errors.New("provider unavailable"), 1: errors.New("provider unavailable")},
			wantOutcome: operations.SyncOutcomeFailed,
		},
		{
			name:        "canceled during the first fetch",
			errs:        map[int]error{0: context.Canceled},
			cancelAfter: true,
			wantOutcome: operations.SyncOutcomeCanceled,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			counter := &fakeRetryCounter{value: 5}
			provider := &sequencedNumericProvider{
				responses: test.responses,
				errs:      test.errs,
				afterCall: func(int) {
					counter.value += 3
					if test.cancelAfter {
						cancel()
					}
				},
			}
			store := &fakeOperationalStore{}
			coordinator := newCoordinator(
				&fakeTargetRegistry{active: []TargetReference{activeReference(1, pointA), activeReference(2, pointB)}},
				provider,
				&fakePassCoordinatorStore{promoted: true},
			)
			coordinator.Operations = store
			coordinator.Retries = counter

			result, _ := coordinator.Run(ctx)

			want := 3 * provider.calls
			if store.finished.Outcome != test.wantOutcome {
				t.Fatalf("expected outcome %q, got %+v", test.wantOutcome, store.finished)
			}
			if store.finished.Retries != want || result.Retries != want {
				t.Fatalf("expected %d retries in summary and result, got summary=%d result=%d", want, store.finished.Retries, result.Retries)
			}
		})
	}
}

func TestSyncCoordinatorReportsZeroRetriesWithoutCounter(t *testing.T) {
	point := Point{Longitude: -8.5, Latitude: 43.2}
	store := &fakeOperationalStore{}
	coordinator := newCoordinator(
		&fakeTargetRegistry{active: []TargetReference{activeReference(1, point)}},
		&sequencedNumericProvider{responses: []NumericForecast{confirmingForecast(time.Date(2026, 9, 22, 0, 0, 0, 0, time.UTC), point)}},
		&fakePassCoordinatorStore{promoted: true},
	)
	coordinator.Operations = store

	result, err := coordinator.Run(context.Background())
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if result.Retries != 0 || store.finished.Retries != 0 {
		t.Fatalf("expected zero retries without a counter, got result=%d summary=%d", result.Retries, store.finished.Retries)
	}
}
