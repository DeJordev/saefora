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

// holdingResolver holds each of the first searchlimit.Capacity resolutions,
// after reporting it on entered, until release is closed, whatever its context
// says; later resolutions answer at once. A held resolution models work still
// cleaning up after its caller has gone.
func holdingResolver() (resolver *fakeResolver, entered <-chan struct{}, release chan struct{}) {
	enteredCh := make(chan struct{}, searchlimit.Capacity)
	release = make(chan struct{})
	var held atomic.Int32
	resolver = &fakeResolver{answer: func(_ context.Context, selection locationexperience.GeographicNameSelection) (locationexperience.GeographicNameResolution, error) {
		if held.Add(1) <= searchlimit.Capacity {
			enteredCh <- struct{}{}
			<-release
		}
		return resolvedNGBE(selection.ID, "2.1.8", 42.88, -8.54), nil
	}}
	return resolver, enteredCh, release
}

// occupyResolutions starts one resolution per context, alternating between the
// handlers, and returns once each is inside the resolver. The returned finish
// releases them, joins every worker within workerBound and returns each
// worker's error in start order; a cleanup releases and joins them if the test
// stops first.
func occupyResolutions(t *testing.T, handlers []publicapi.ResolutionHandler, contexts []context.Context,
	entered <-chan struct{}, release chan struct{},
) (finish func() []error) {
	t.Helper()
	request := ngbeRequest(t, "77")
	results := make([]error, len(contexts))
	var workers sync.WaitGroup
	for i, ctx := range contexts {
		workers.Go(func() {
			response, err := handlers[i%len(handlers)].ResolveGeographicName(ctx, request)
			if _, ok := response.(api.ResolveGeographicName200JSONResponse); err == nil && !ok {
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
			t.Fatal("held resolutions did not settle")
		}
		return results
	}
	t.Cleanup(func() { finish() })
	for range contexts {
		select {
		case <-entered:
		case <-time.After(workerBound):
			t.Fatal("resolutions were not admitted")
		}
	}
	return finish
}

func assertResolutionBusy(t *testing.T, handler publicapi.ResolutionHandler, request api.ResolveGeographicNameRequestObject) {
	t.Helper()
	response, err := handler.ResolveGeographicName(context.Background(), request)
	if err != nil {
		t.Fatalf("ResolveGeographicName: %v", err)
	}
	if status, code := resolutionRefusal(t, response); status != 503 || code != api.GeographicNameResolutionApiErrorCodeBusy {
		t.Fatalf("refusal = %d %s, want 503 busy", status, code)
	}
}

func TestResolveGeographicNameSharesFourSlotsAcrossCopiesAndRefusesTheFifth(t *testing.T) {
	resolver, entered, release := holdingResolver()
	limit := searchlimit.New()
	first := publicapi.NewResolutionHandler(resolver, limit)
	second := publicapi.NewResolutionHandler(resolver, limit)
	finish := occupyResolutions(t, []publicapi.ResolutionHandler{first, second}, backgrounds(searchlimit.Capacity), entered, release)

	assertResolutionBusy(t, second, ngbeRequest(t, "77"))

	if calls := len(resolver.received()); calls != searchlimit.Capacity {
		t.Fatalf("resolved %d times, want only the %d admitted", calls, searchlimit.Capacity)
	}
	for i, err := range finish() {
		if err != nil {
			t.Fatalf("held resolution %d: %v", i, err)
		}
	}
	reused, err := first.ResolveGeographicName(context.Background(), ngbeRequest(t, "77"))
	if err != nil {
		t.Fatalf("resolution after cleanup: %v", err)
	}
	resolutionBody(t, reused)
}

func TestSearchAndResolutionShareOneLimit(t *testing.T) {
	searcher, searchEntered, searchRelease := holdingSearcher()
	resolver, resolutionEntered, resolutionRelease := holdingResolver()
	logger, _ := newLogger()
	limit := searchlimit.New()
	search := publicapi.NewSearchHandler(searcher, limit, logger)
	resolution := publicapi.NewResolutionHandler(resolver, limit)
	finishSearches := occupySearches(t, []publicapi.SearchHandler{search}, backgrounds(searchlimit.Capacity/2), searchEntered, searchRelease)
	finishResolutions := occupyResolutions(t, []publicapi.ResolutionHandler{resolution}, backgrounds(searchlimit.Capacity/2), resolutionEntered, resolutionRelease)

	// The probes answer at once, so a broken limit fails here instead of hanging.
	searchProbe := searchAnswering(locationexperience.GeographicNameSearchResult{}, nil)
	resolutionProbe := resolverAnswering(resolvedNGBE("77", "2.1.8", 42.88, -8.54), nil)
	assertResolutionBusy(t, publicapi.NewResolutionHandler(resolutionProbe, limit), ngbeRequest(t, "77"))
	busySearch, err := publicapi.NewSearchHandler(searchProbe, limit, logger).SearchGeographicNames(context.Background(), searchRequest("Lugo"))
	if err != nil {
		t.Fatalf("fifth search: %v", err)
	}
	if status, code := searchRefusal(t, busySearch); status != 503 || code != api.GeographicNameSearchApiErrorCodeBusy {
		t.Fatalf("fifth search = %d %s, want 503 busy", status, code)
	}

	if probes := len(searchProbe.received()) + len(resolutionProbe.received()); probes != 0 {
		t.Fatalf("refused operations reached a provider %d times, want none", probes)
	}
	for _, results := range [][]error{finishSearches(), finishResolutions()} {
		for i, err := range results {
			if err != nil {
				t.Fatalf("held operation %d: %v", i, err)
			}
		}
	}
	reused, err := resolution.ResolveGeographicName(context.Background(), ngbeRequest(t, "77"))
	if err != nil {
		t.Fatalf("resolution after cleanup: %v", err)
	}
	resolutionBody(t, reused)
}

func TestResolveGeographicNameReleasesItsSlotAfterEveryOutcome(t *testing.T) {
	tests := map[string]struct {
		resolution locationexperience.GeographicNameResolution
		err        error
	}{
		"success":           {resolution: resolvedNGBE("77", "2.1.8", 42.88, -8.54)},
		"absent result":     {err: locationexperience.ErrResultUnavailable},
		"source failure":    {err: locationexperience.ErrResolutionUnavailable},
		"unexpected error":  {err: errors.New("defect")},
		"incoherent result": {resolution: resolvedNGBE("78", "2.1.8", 42.88, -8.54)},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			resolver := resolverAnswering(test.resolution, test.err)
			handler := newResolutionHandler(resolver)
			calls := searchlimit.Capacity * 2

			for range calls {
				_, _ = handler.ResolveGeographicName(context.Background(), ngbeRequest(t, "77"))
			}

			if got := len(resolver.received()); got != calls {
				t.Fatalf("resolved %d of %d sequential requests; a slot leaked", got, calls)
			}
		})
	}
}

func TestResolveGeographicNameHoldsTheSlotOfACancelledResolutionUntilItSettles(t *testing.T) {
	resolver, entered, release := holdingResolver()
	handler := newResolutionHandler(resolver)
	abandoned, cancel := context.WithCancel(context.Background())
	defer cancel()
	contexts := append(backgrounds(searchlimit.Capacity-1), abandoned)
	finish := occupyResolutions(t, []publicapi.ResolutionHandler{handler}, contexts, entered, release)

	cancel()
	assertResolutionBusy(t, handler, ngbeRequest(t, "77"))

	results := finish()
	if err := results[len(results)-1]; !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled resolution = %v, want its cancellation", err)
	}
	reused, err := handler.ResolveGeographicName(context.Background(), ngbeRequest(t, "77"))
	if err != nil {
		t.Fatalf("resolution after the cancelled work settled: %v", err)
	}
	resolutionBody(t, reused)
}

func TestResolveGeographicNameLetsAnEndedCallerPrevailOverBusy(t *testing.T) {
	resolver, entered, release := holdingResolver()
	handler := newResolutionHandler(resolver)
	finish := occupyResolutions(t, []publicapi.ResolutionHandler{handler}, backgrounds(searchlimit.Capacity), entered, release)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	response, err := handler.ResolveGeographicName(ctx, ngbeRequest(t, "77"))

	if response != nil || !errors.Is(err, context.Canceled) {
		t.Fatalf("ResolveGeographicName = %#v, %v; want only the cancellation", response, err)
	}
	finish()
}

func TestResolveGeographicNameRefusesEveryResolutionWithAZeroLimit(t *testing.T) {
	resolver := resolverAnswering(resolvedNGBE("77", "2.1.8", 42.88, -8.54), nil)

	assertResolutionBusy(t, publicapi.NewResolutionHandler(resolver, searchlimit.Limit{}), ngbeRequest(t, "77"))

	if calls := len(resolver.received()); calls != 0 {
		t.Fatalf("resolved %d times, want none", calls)
	}
}
