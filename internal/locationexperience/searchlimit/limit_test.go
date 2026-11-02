package searchlimit

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
)

// blockingOperation holds every admitted operation until release is closed,
// so a test controls exactly how many operations occupy the limit.
type blockingOperation struct {
	calls   atomic.Int32
	started chan struct{}
	release chan struct{}
}

func newBlockingOperation() *blockingOperation {
	return &blockingOperation{started: make(chan struct{}, Capacity+1), release: make(chan struct{})}
}

func (b *blockingOperation) run(context.Context) error {
	b.calls.Add(1)
	b.started <- struct{}{}
	<-b.release
	return nil
}

// occupy starts Capacity operations and returns once all of them hold a slot.
func occupy(t *testing.T, ctx context.Context, limit Limit, operation *blockingOperation) *sync.WaitGroup {
	t.Helper()
	var running sync.WaitGroup
	for range Capacity {
		running.Go(func() {
			if err := limit.Do(ctx, operation.run); err != nil {
				t.Errorf("admitted operation failed: %v", err)
			}
		})
	}
	for range Capacity {
		<-operation.started
	}
	return &running
}

func TestLimitAdmitsFourOperationsAndRefusesTheFifthWithoutRunningIt(t *testing.T) {
	operation := newBlockingOperation()
	limit := New()
	running := occupy(t, context.Background(), limit, operation)

	copied := limit
	for _, candidate := range []Limit{limit, copied} {
		if err := candidate.Do(context.Background(), operation.run); !errors.Is(err, ErrBusy) {
			t.Fatalf("operation beyond capacity = %v, want ErrBusy", err)
		}
	}
	if got := operation.calls.Load(); got != Capacity {
		t.Fatalf("operations run = %d, want %d", got, Capacity)
	}

	close(operation.release)
	running.Wait()
	if err := limit.Do(context.Background(), func(context.Context) error { return nil }); err != nil {
		t.Fatalf("operation after release = %v", err)
	}
}

func TestLimitInstancesDoNotShareSlots(t *testing.T) {
	operation := newBlockingOperation()
	occupied := New()
	running := occupy(t, context.Background(), occupied, operation)

	if err := New().Do(context.Background(), func(context.Context) error { return nil }); err != nil {
		t.Fatalf("operation on another instance = %v", err)
	}

	close(operation.release)
	running.Wait()
}

func TestLimitHoldsSlotsUntilCancelledOperationsFinishTheirCleanup(t *testing.T) {
	limit := New()
	ctx, cancel := context.WithCancel(context.Background())
	admitted := make(chan struct{}, Capacity)
	observedCancel := make(chan struct{}, Capacity)
	finishCleanup := make(chan struct{})
	var running sync.WaitGroup
	for range Capacity {
		running.Go(func() {
			err := limit.Do(ctx, func(ctx context.Context) error {
				admitted <- struct{}{}
				<-ctx.Done()
				observedCancel <- struct{}{}
				<-finishCleanup
				return ctx.Err()
			})
			if !errors.Is(err, context.Canceled) {
				t.Errorf("cancelled operation = %v, want context.Canceled", err)
			}
		})
	}

	for range Capacity {
		<-admitted
	}
	cancel()
	for range Capacity {
		<-observedCancel
	}
	if err := limit.Do(context.Background(), func(context.Context) error { return nil }); !errors.Is(err, ErrBusy) {
		t.Fatalf("operation during delayed cleanup = %v, want ErrBusy", err)
	}

	close(finishCleanup)
	running.Wait()
	if err := limit.Do(context.Background(), func(context.Context) error { return nil }); err != nil {
		t.Fatalf("operation after cleanup = %v", err)
	}
}

func TestLimitReleasesTheSlotWhenTheOperationReturns(t *testing.T) {
	sourceFailure := errors.New("source failure")
	tests := []struct {
		name string
		err  error
		want error
	}{
		{name: "success"},
		{name: "operation error", err: fmt.Errorf("search: %w", sourceFailure), want: sourceFailure},
		{name: "caller cancellation", err: context.Canceled, want: context.Canceled},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			limit := New()
			calls := 0
			for range Capacity + 1 {
				err := limit.Do(context.Background(), func(context.Context) error {
					calls++
					return test.err
				})
				if !errors.Is(err, test.want) {
					t.Fatalf("operation error = %v, want %v", err, test.want)
				}
			}
			if calls != Capacity+1 {
				t.Fatalf("operations run = %d, want %d", calls, Capacity+1)
			}
		})
	}
}

func TestLimitReleasesTheSlotWhenTheOperationPanics(t *testing.T) {
	limit := New()
	for range Capacity + 1 {
		func() {
			defer func() {
				if recover() == nil {
					t.Fatal("operation panic was not propagated")
				}
			}()
			_ = limit.Do(context.Background(), func(context.Context) error { panic("operation panic") })
		}()
	}
	if err := limit.Do(context.Background(), func(context.Context) error { return nil }); err != nil {
		t.Fatalf("operation after panics = %v", err)
	}
}

func TestLimitDoesNotStartWorkForAnEndedContext(t *testing.T) {
	limit := New()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	calls := 0
	for range Capacity + 1 {
		err := limit.Do(ctx, func(context.Context) error {
			calls++
			return nil
		})
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("operation with cancelled context = %v, want context.Canceled", err)
		}
	}
	if calls != 0 {
		t.Fatalf("operations run = %d, want none", calls)
	}
	if err := limit.Do(context.Background(), func(context.Context) error { return nil }); err != nil {
		t.Fatalf("ended contexts consumed a slot: %v", err)
	}
}

func TestLimitPassesTheCallerContextToTheOperation(t *testing.T) {
	type key struct{}
	ctx := context.WithValue(context.Background(), key{}, "caller")
	var got any
	if err := New().Do(ctx, func(ctx context.Context) error {
		got = ctx.Value(key{})
		return nil
	}); err != nil {
		t.Fatalf("operation = %v", err)
	}
	if got != "caller" {
		t.Fatalf("operation context value = %v, want the caller's", got)
	}
}

func TestZeroLimitAdmitsNothing(t *testing.T) {
	calls := 0
	err := Limit{}.Do(context.Background(), func(context.Context) error {
		calls++
		return nil
	})
	if !errors.Is(err, ErrBusy) || calls != 0 {
		t.Fatalf("zero limit = %v after %d operations, want ErrBusy and none", err, calls)
	}
}
