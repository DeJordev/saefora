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
func occupy(t *testing.T, ctx context.Context, limiter NumericProvider, upstream *blockingNumeric) *sync.WaitGroup {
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
	running := occupy(t, context.Background(), limiter, upstream)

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
	running := occupy(t, ctx, limiter, upstream)

	cancel()
	if _, err := limiter.FetchPointNumeric(context.Background(), forecast.Point{}); !errors.Is(err, ErrBusy) {
		t.Fatalf("fetch while cancelled work is active = %v, want ErrBusy", err)
	}

	close(upstream.release)
	running.Wait()
}

type outcomeNumeric struct {
	calls int
	err   error
}

func (o *outcomeNumeric) FetchPointNumeric(context.Context, forecast.Point) (forecast.NumericForecast, error) {
	o.calls++
	return forecast.NumericForecast{}, o.err
}

func TestLimiterReleasesTheSlotWhenTheDelegateReturns(t *testing.T) {
	upstreamFailure := errors.New("upstream failure")
	tests := []struct {
		name string
		err  error
		want error
	}{
		{name: "success"},
		{name: "provider error", err: fmt.Errorf("fetch: %w", upstreamFailure), want: upstreamFailure},
		{name: "caller cancellation", err: context.Canceled, want: context.Canceled},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			upstream := &outcomeNumeric{err: test.err}
			limiter := New(upstream)
			for range Capacity + 1 {
				_, err := limiter.FetchPointNumeric(context.Background(), forecast.Point{})
				if !errors.Is(err, test.want) {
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
	upstream := &outcomeNumeric{}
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

func TestLimiterDoesNotOfferASolarPort(t *testing.T) {
	if _, ok := any(New(nil)).(forecast.SolarProvider); ok {
		t.Fatal("the numeric limiter must not wrap solar fetches")
	}
}
