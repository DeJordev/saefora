package publicapi_test

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	api "github.com/DeJordev/saefora/internal/generated"
	"github.com/DeJordev/saefora/internal/locationexperience"
	"github.com/DeJordev/saefora/internal/locationexperience/publicapi"
	"github.com/DeJordev/saefora/internal/locationexperience/searchlimit"
)

// workerBound bounds every wait on a test worker, so a broken limit fails
// the test instead of hanging it.
const workerBound = 5 * time.Second

// holdingSearcher holds each of the first searchlimit.Capacity searches,
// after reporting it on entered, until release is closed, whatever its
// context says; later searches answer empty at once. A held search models
// work that is still cleaning up after its caller has gone.
func holdingSearcher() (searcher *fakeSearcher, entered <-chan struct{}, release chan struct{}) {
	enteredCh := make(chan struct{}, searchlimit.Capacity)
	release = make(chan struct{})
	var held atomic.Int32
	searcher = &fakeSearcher{answer: func(context.Context, locationexperience.SearchText) (locationexperience.GeographicNameSearchResult, error) {
		if held.Add(1) <= searchlimit.Capacity {
			enteredCh <- struct{}{}
			<-release
		}
		return locationexperience.GeographicNameSearchResult{}, nil
	}}
	return searcher, enteredCh, release
}

// occupySearches starts one search per context, alternating between the
// handlers, and returns once each is inside the searcher. The returned
// finish releases them, joins every worker within workerBound and returns
// each worker's error in start order; a cleanup releases and joins them if
// the test stops first.
func occupySearches(t *testing.T, handlers []publicapi.SearchHandler, contexts []context.Context,
	entered <-chan struct{}, release chan struct{},
) (finish func() []error) {
	t.Helper()
	results := make([]error, len(contexts))
	var workers sync.WaitGroup
	for i, ctx := range contexts {
		workers.Go(func() {
			response, err := handlers[i%len(handlers)].SearchGeographicNames(ctx, searchRequest("Lugo"))
			if _, ok := response.(api.SearchGeographicNames200JSONResponse); err == nil && !ok {
				err = fmt.Errorf("response = %#v, want 200", response)
			}
			results[i] = err
		})
	}
	var once sync.Once
	finish = func() []error {
		once.Do(func() { close(release) })
		joined := make(chan struct{})
		go func() { workers.Wait(); close(joined) }()
		select {
		case <-joined:
		case <-time.After(workerBound):
			t.Fatal("held searches did not settle")
		}
		return results
	}
	t.Cleanup(func() { finish() })
	for range contexts {
		select {
		case <-entered:
		case <-time.After(workerBound):
			t.Fatal("searches were not admitted")
		}
	}
	return finish
}

func backgrounds(n int) []context.Context {
	contexts := make([]context.Context, n)
	for i := range contexts {
		contexts[i] = context.Background()
	}
	return contexts
}

func TestSearchGeographicNamesSharesFourSlotsAcrossCopiesAndRefusesTheFifth(t *testing.T) {
	searcher, entered, release := holdingSearcher()
	logger, _ := newLogger()
	limit := searchlimit.New()
	first := publicapi.NewSearchHandler(searcher, limit, logger)
	second := publicapi.NewSearchHandler(searcher, limit, logger)
	finish := occupySearches(t, []publicapi.SearchHandler{first, second}, backgrounds(searchlimit.Capacity), entered, release)

	response, err := second.SearchGeographicNames(context.Background(), searchRequest("Lugo"))
	if err != nil {
		t.Fatalf("fifth search: %v", err)
	}

	if status, code := searchRefusal(t, response); status != 503 || code != api.GeographicNameSearchApiErrorCodeBusy {
		t.Fatalf("fifth search = %d %s, want 503 busy", status, code)
	}
	if calls := len(searcher.received()); calls != searchlimit.Capacity {
		t.Fatalf("searched %d times, want only the %d admitted", calls, searchlimit.Capacity)
	}
	for i, err := range finish() {
		if err != nil {
			t.Fatalf("held search %d: %v", i, err)
		}
	}
	reused, err := first.SearchGeographicNames(context.Background(), searchRequest("Lugo"))
	if err != nil {
		t.Fatalf("search after cleanup: %v", err)
	}
	searchBody(t, reused)
}

func TestSearchGeographicNamesHoldsTheSlotOfACancelledSearchUntilItSettles(t *testing.T) {
	searcher, entered, release := holdingSearcher()
	handler := newSearchHandler(searcher)
	abandoned, cancel := context.WithCancel(context.Background())
	defer cancel()
	contexts := append(backgrounds(searchlimit.Capacity-1), abandoned)
	finish := occupySearches(t, []publicapi.SearchHandler{handler}, contexts, entered, release)

	cancel()
	response, err := handler.SearchGeographicNames(context.Background(), searchRequest("Lugo"))
	if err != nil {
		t.Fatalf("search while cancelled work runs: %v", err)
	}

	if status, code := searchRefusal(t, response); status != 503 || code != api.GeographicNameSearchApiErrorCodeBusy {
		t.Fatalf("search while cancelled work runs = %d %s, want 503 busy", status, code)
	}
	results := finish()
	if err := results[len(results)-1]; !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled search = %v, want its cancellation", err)
	}
	reused, err := handler.SearchGeographicNames(context.Background(), searchRequest("Lugo"))
	if err != nil {
		t.Fatalf("search after the cancelled work settled: %v", err)
	}
	searchBody(t, reused)
}

func TestSearchGeographicNamesLetsAnEndedCallerPrevailOverBusy(t *testing.T) {
	searcher, entered, release := holdingSearcher()
	handler := newSearchHandler(searcher)
	finish := occupySearches(t, []publicapi.SearchHandler{handler}, backgrounds(searchlimit.Capacity), entered, release)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	response, err := handler.SearchGeographicNames(ctx, searchRequest("Lugo"))

	if response != nil || !errors.Is(err, context.Canceled) {
		t.Fatalf("SearchGeographicNames = %#v, %v; want only the cancellation", response, err)
	}
	finish()
}

func TestSearchGeographicNamesRefusesEverySearchWithAZeroLimit(t *testing.T) {
	searcher := searchAnswering(locationexperience.GeographicNameSearchResult{}, nil)
	logger, _ := newLogger()
	handler := publicapi.NewSearchHandler(searcher, searchlimit.Limit{}, logger)

	response, err := handler.SearchGeographicNames(context.Background(), searchRequest("Lugo"))
	if err != nil {
		t.Fatalf("SearchGeographicNames: %v", err)
	}

	if status, code := searchRefusal(t, response); status != 503 || code != api.GeographicNameSearchApiErrorCodeBusy {
		t.Fatalf("refusal = %d %s, want 503 busy", status, code)
	}
	if calls := len(searcher.received()); calls != 0 {
		t.Fatalf("searched %d times, want none", calls)
	}
}
