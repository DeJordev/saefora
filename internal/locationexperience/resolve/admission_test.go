package resolve_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/DeJordev/saefora/internal/locationexperience"
	"github.com/DeJordev/saefora/internal/locationexperience/search"
	"github.com/DeJordev/saefora/internal/locationexperience/searchlimit"
)

// gatedTransport holds every request until release is closed, ignoring
// cancellation meanwhile, so delegated work outlives its caller's context.
type gatedTransport struct {
	entered chan struct{}
	release chan struct{}
}

func (g gatedTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	g.entered <- struct{}{}
	<-g.release
	return http.DefaultTransport.RoundTrip(request)
}

// runSearch searches text through the composed use case under limit.
func runSearch(ctx context.Context, searcher *search.Searcher, limit searchlimit.Limit, text locationexperience.SearchText) error {
	return limit.Do(ctx, func(ctx context.Context) error {
		_, searchErr := searcher.Search(ctx, text)
		return searchErr
	})
}

// slotHolders are two searches and two resolutions admitted through a limit
// and one of its copies, each held inside its provider requests by a gate.
type slotHolders struct {
	cancel    context.CancelFunc
	release   chan struct{}
	stop      sync.Once
	errs      chan error
	remaining int
	results   []error
}

// holdEverySlot registers cleanup before launching the four operations. Setup
// observes early completion as well as a local watchdog, so a regression cannot
// strand the transport gate until the suite's global timeout.
func holdEverySlot(t *testing.T, p *providers, limit searchlimit.Limit, text locationexperience.SearchText) *slotHolders {
	t.Helper()
	const heldRequests = 2*4 + 2
	gate := gatedTransport{entered: make(chan struct{}, heldRequests), release: make(chan struct{})}
	searcher, resolver := newSearcher(t, p, gate), newResolver(t, p, gate)
	ctx, cancel := context.WithCancel(context.Background())
	h := &slotHolders{cancel: cancel, release: gate.release, errs: make(chan error, 4), remaining: 4}
	t.Cleanup(func() { h.finish(t) })
	copied := limit
	for _, holderLimit := range []searchlimit.Limit{limit, copied} {
		go func() { h.errs <- runSearch(ctx, searcher, holderLimit, text) }()
		go func() {
			_, resolveErr := runResolve(ctx, resolver, holderLimit, monteDoPindo)
			h.errs <- resolveErr
		}()
	}
	setup, stop := context.WithTimeout(ctx, 5*time.Second)
	defer stop()
	if err := h.waitForRequests(setup, gate.entered, heldRequests); err != nil {
		t.Fatal(err)
	}
	return h
}

func (h *slotHolders) waitForRequests(ctx context.Context, entered <-chan struct{}, count int) error {
	for range count {
		select {
		case <-entered:
		case err := <-h.errs:
			h.remaining--
			return fmt.Errorf("operation ended before all requests were held: %v", err)
		case <-ctx.Done():
			return fmt.Errorf("waiting for held requests: %w", ctx.Err())
		}
	}
	return nil
}

// finish cancels and releases once, then observes every remaining operation's
// completion. Its watchdog reports cleanup failure without hanging the suite.
func (h *slotHolders) finish(t *testing.T) []error {
	t.Helper()
	h.stop.Do(func() {
		h.cancel()
		close(h.release)
		timer := time.NewTimer(5 * time.Second)
		defer timer.Stop()
		for h.remaining > 0 {
			select {
			case err := <-h.errs:
				h.remaining--
				h.results = append(h.results, err)
			case <-timer.C:
				t.Errorf("admission cleanup: %d operations did not finish", h.remaining)
				return
			}
		}
	})
	return h.results
}

func TestSearchAndResolutionShareOneOperationLimit(t *testing.T) {
	p := serveProviders(t,
		map[string]reply{"1200004099": found(sanMartinoPopulation)},
		map[string]reply{"55117": found(pindoItem)})
	text, err := locationexperience.ParseSearchText("San Martiño")
	if err != nil {
		t.Fatalf("ParseSearchText() error = %v", err)
	}
	limit := searchlimit.New()
	copied := limit
	holders := holdEverySlot(t, p, limit, text)
	resolver := newResolver(t, p, nil)

	_, busyResolution := runResolve(context.Background(), resolver, limit, sanMartino)
	busySearch := runSearch(context.Background(), newSearcher(t, p, nil), copied, text)
	holders.cancel()
	_, busyDuringCleanup := runResolve(context.Background(), resolver, limit, sanMartino)
	holderErrors := holders.finish(t)
	resolution, afterRelease := runResolve(context.Background(), resolver, limit, sanMartino)

	for _, busy := range []error{busyResolution, busySearch, busyDuringCleanup} {
		if !errors.Is(busy, searchlimit.ErrBusy) {
			t.Fatalf("fifth operation error = %v, want ErrBusy", busy)
		}
	}
	for _, holderErr := range holderErrors {
		if !errors.Is(holderErr, context.Canceled) {
			t.Errorf("cancelled holder error = %v, want context.Canceled", holderErr)
		}
	}
	if afterRelease != nil || resolution.ID != sanMartino.ID {
		t.Fatalf("Resolve() after release = %+v, %v, want San Martiño", resolution, afterRelease)
	}
	// Requests released after cancellation never reach the server.
	requests := p.requestsReceived()
	if len(requests) != 1 || requests[0].URL.Path != findPath {
		t.Errorf("requests = %d, want only the find after release", len(requests))
	}
}
