package providerlimit

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/DeJordev/saefora/internal/forecast"
	"github.com/DeJordev/saefora/internal/forecast/pointquery"
)

var _ pointquery.NumericProvider = NumericProvider{}

// blockingNumeric holds every admitted fetch until release is closed, so a
// test controls exactly how many fetches occupy the limiter.
type blockingNumeric struct {
	calls   atomic.Int32
	started chan struct{}
	release chan struct{}
}

func newBlockingNumeric() *blockingNumeric {
	return &blockingNumeric{started: make(chan struct{}, Capacity+1), release: make(chan struct{})}
}

func (b *blockingNumeric) FetchPointNumeric(context.Context, forecast.Point) (forecast.NumericForecast, error) {
	b.calls.Add(1)
	b.started <- struct{}{}
	<-b.release
	return forecast.NumericForecast{Model: "WRF"}, nil
}

// occupy starts Capacity fetches and returns once all of them hold a slot.
func occupy(t *testing.T, limiter NumericProvider, upstream *blockingNumeric, ctx context.Context) *sync.WaitGroup {
	t.Helper()
	var running sync.WaitGroup
	for range Capacity {
		running.Go(func() {
			if _, err := limiter.FetchPointNumeric(ctx, forecast.Point{}); err != nil {
				t.Errorf("admitted fetch failed: %v", err)
			}
		})
	}
	for range Capacity {
		<-upstream.started
	}
	return &running
}

func TestLimiterAdmitsFourFetchesAndRefusesTheFifthWithoutCallingUpstream(t *testing.T) {
	upstream := newBlockingNumeric()
	limiter := New(upstream)
	running := occupy(t, limiter, upstream, context.Background())

	copied := limiter
	for _, candidate := range []NumericProvider{limiter, copied} {
		if _, err := candidate.FetchPointNumeric(context.Background(), forecast.Point{}); !errors.Is(err, ErrBusy) {
			t.Fatalf("fetch beyond capacity = %v, want ErrBusy", err)
		}
	}
	if got := upstream.calls.Load(); got != Capacity {
		t.Fatalf("upstream calls = %d, want %d", got, Capacity)
	}

	close(upstream.release)
	running.Wait()
	if _, err := limiter.FetchPointNumeric(context.Background(), forecast.Point{}); err != nil {
		t.Fatalf("fetch after release = %v", err)
	}
}

func TestLimiterKeepsSlotsWhileCancelledUpstreamWorkRemainsActive(t *testing.T) {
	upstream := newBlockingNumeric()
	limiter := New(upstream)
	ctx, cancel := context.WithCancel(context.Background())
	running := occupy(t, limiter, upstream, ctx)

	cancel()
	if _, err := limiter.FetchPointNumeric(context.Background(), forecast.Point{}); !errors.Is(err, ErrBusy) {
		t.Fatalf("fetch while cancelled work is active = %v, want ErrBusy", err)
	}

	close(upstream.release)
	running.Wait()
}

type outcomeNumeric struct {
	calls  int
	result func(context.Context) error
}

func (o *outcomeNumeric) FetchPointNumeric(ctx context.Context, _ forecast.Point) (forecast.NumericForecast, error) {
	o.calls++
	return forecast.NumericForecast{}, o.result(ctx)
}

func TestLimiterReleasesTheSlotWhenTheDelegateReturns(t *testing.T) {
	upstreamFailure := errors.New("upstream failure")
	tests := []struct {
		name   string
		result func(context.Context) error
		want   error
	}{
		{name: "success", result: func(context.Context) error { return nil }},
		{name: "provider error", result: func(context.Context) error { return fmt.Errorf("fetch: %w", upstreamFailure) }, want: upstreamFailure},
		{name: "caller cancellation", result: func(context.Context) error { return context.Canceled }, want: context.Canceled},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			upstream := &outcomeNumeric{result: test.result}
			limiter := New(upstream)
			for range Capacity + 1 {
				_, err := limiter.FetchPointNumeric(context.Background(), forecast.Point{})
				if test.want == nil && err != nil || test.want != nil && !errors.Is(err, test.want) {
					t.Fatalf("fetch error = %v, want %v", err, test.want)
				}
			}
			if upstream.calls != Capacity+1 {
				t.Fatalf("upstream calls = %d, want %d", upstream.calls, Capacity+1)
			}
		})
	}
}

func TestLimiterDoesNotStartWorkForAnEndedContext(t *testing.T) {
	upstream := &outcomeNumeric{result: func(context.Context) error { return nil }}
	limiter := New(upstream)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	for range Capacity + 1 {
		if _, err := limiter.FetchPointNumeric(ctx, forecast.Point{}); !errors.Is(err, context.Canceled) {
			t.Fatalf("fetch with cancelled context = %v, want context.Canceled", err)
		}
	}
	if upstream.calls != 0 {
		t.Fatalf("upstream calls = %d, want none", upstream.calls)
	}
	if _, err := limiter.FetchPointNumeric(context.Background(), forecast.Point{}); err != nil {
		t.Fatalf("ended contexts consumed a slot: %v", err)
	}
}

func TestBusyKeepsItsIdentityWhenWrappedByTheCaller(t *testing.T) {
	upstream := newBlockingNumeric()
	limiter := New(upstream)
	running := occupy(t, limiter, upstream, context.Background())

	_, err := limiter.FetchPointNumeric(context.Background(), forecast.Point{})
	if wrapped := fmt.Errorf("forecast point query: %w", err); !errors.Is(wrapped, ErrBusy) {
		t.Fatalf("wrapped busy error lost its identity: %v", wrapped)
	}

	close(upstream.release)
	running.Wait()
}

func TestLimiterDoesNotOfferASolarPort(t *testing.T) {
	if _, ok := any(New(nil)).(forecast.SolarProvider); ok {
		t.Fatal("the numeric limiter must not wrap solar fetches")
	}
}
