package search

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/DeJordev/saefora/internal/locationexperience"
)

// gathering lets calls wait until a given number of them are in flight at
// once. It records the peak, and a call released by cancellation instead
// reports the context's error.
type gathering struct {
	mu      sync.Mutex
	size    int
	active  int
	peak    int
	calls   int
	full    bool
	arrived chan struct{}
}

func newGathering(size int) *gathering {
	return &gathering{size: size, arrived: make(chan struct{})}
}

// enter waits until size calls are active together, or ctx ends.
func (g *gathering) enter(ctx context.Context) error {
	g.mu.Lock()
	g.active++
	g.calls++
	g.peak = max(g.peak, g.active)
	if g.active == g.size && !g.full {
		g.full = true
		close(g.arrived)
	}
	g.mu.Unlock()
	select {
	case <-g.arrived:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (g *gathering) leave() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.active--
}

func (g *gathering) counts() (calls, peak, active int) {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.calls, g.peak, g.active
}

func ngbeInEveryProvince(perProvince int) byProvinceBatches {
	batches := byProvinceBatches{}
	for _, province := range locationexperience.SearchProvinces() {
		batches[province] = locationexperience.CandidateBatch{Candidates: ngbeCandidates(province, perProvince)}
	}
	return batches
}

type byProvinceBatches = map[locationexperience.SearchProvince]locationexperience.CandidateBatch

func TestSearchRequestsEveryProvinceInParallel(t *testing.T) {
	provinces := newGathering(len(locationexperience.SearchProvinces()))
	candidates := candidatesFunc(func(ctx context.Context, _ locationexperience.SearchText, province locationexperience.SearchProvince) (locationexperience.CandidateBatch, error) {
		defer provinces.leave()
		if err := provinces.enter(ctx); err != nil {
			return locationexperience.CandidateBatch{}, err
		}
		return locationexperience.CandidateBatch{Candidates: []locationexperience.SourceCandidate{population(string(province))}}, nil
	})

	got, err := New(candidates, unusedItems(t)).Search(context.Background(), searchText(t))

	calls, peak, _ := provinces.counts()
	if err != nil || len(got.Candidates) != 4 || calls != 4 || peak != 4 {
		t.Fatalf("Search() = %d results, %v; %d calls, peak %d; want 4 results, 4 parallel calls", len(got.Candidates), err, calls, peak)
	}
}

func TestSearchLooksUpFourItemsAtOnceUpToTwelve(t *testing.T) {
	lookups := newGathering(lookupConcurrency)
	var candidateCalls atomic.Int32
	candidates := candidatesFunc(func(ctx context.Context, text locationexperience.SearchText, province locationexperience.SearchProvince) (locationexperience.CandidateBatch, error) {
		candidateCalls.Add(1)
		return byProvince(ngbeInEveryProvince(3))(ctx, text, province)
	})
	items := itemsFunc(func(ctx context.Context, id string) (locationexperience.NGBEItem, error) {
		defer lookups.leave()
		if err := lookups.enter(ctx); err != nil {
			return locationexperience.NGBEItem{}, err
		}
		return permittedItems(ctx, id)
	})

	got, err := New(candidates, items).Search(context.Background(), searchText(t))

	calls, peak, _ := lookups.counts()
	if err != nil || candidateCalls.Load() != 4 || calls != 12 || peak != 4 || got.Diagnostics.Lookups != 12 {
		t.Fatalf("Search() %+v, %v; %d candidate calls, %d lookups, peak %d; want 4, 12, peak 4", got.Diagnostics, err, candidateCalls.Load(), calls, peak)
	}
	if len(got.Candidates) != 10 || !got.MayBeIncomplete {
		t.Fatalf("Search() = %d results, incomplete %v; want the first 10, incomplete", len(got.Candidates), got.MayBeIncomplete)
	}
}

// reverseRelay makes calls keyed by province complete in reverse province
// order: each waits until the following province's call has completed.
type reverseRelay map[locationexperience.SearchProvince]chan struct{}

func newReverseRelay() reverseRelay {
	relay := reverseRelay{}
	for _, province := range locationexperience.SearchProvinces() {
		relay[province] = make(chan struct{})
	}
	return relay
}

// await waits for the following province and returns the call's completion.
func (r reverseRelay) await(province locationexperience.SearchProvince) (complete func()) {
	provinces := locationexperience.SearchProvinces()
	if i := slices.Index(provinces[:], province); i+1 < len(provinces) {
		<-r[provinces[i+1]]
	}
	return func() { close(r[province]) }
}

func TestSearchOrderIgnoresCompletionOrder(t *testing.T) {
	requests, lookups := newReverseRelay(), newReverseRelay()
	candidates := candidatesFunc(func(_ context.Context, _ locationexperience.SearchText, province locationexperience.SearchProvince) (locationexperience.CandidateBatch, error) {
		complete := requests.await(province)
		defer complete()
		return locationexperience.CandidateBatch{Candidates: []locationexperience.SourceCandidate{ngbeCandidate(string(province)), population(string(province))}}, nil
	})
	items := itemsFunc(func(ctx context.Context, id string) (locationexperience.NGBEItem, error) {
		complete := lookups.await(locationexperience.SearchProvince(id))
		defer complete()
		return permittedItems(ctx, id)
	})

	got, err := New(candidates, items).Search(context.Background(), searchText(t))

	want := []string{"a_coruna", "a_coruna", "lugo", "lugo", "ourense", "ourense", "pontevedra", "pontevedra"}
	if err != nil || !reflect.DeepEqual(idsOf(got.Candidates), want) {
		t.Fatalf("Search() = %v, %v; want %v", idsOf(got.Candidates), err, want)
	}
	if got.Candidates[0].Source != locationexperience.SourceNGBE || got.Candidates[1].Source != locationexperience.SourceCartoCiudadPopulation {
		t.Fatalf("Search() sources = %v, %v; want NGBE before population", got.Candidates[0].Source, got.Candidates[1].Source)
	}
}

func TestSearchStartsNoLookupAfterCancellationAndJoinsWorkers(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	lookups := newGathering(lookupConcurrency)
	items := itemsFunc(func(ctx context.Context, _ string) (locationexperience.NGBEItem, error) {
		defer lookups.leave()
		if err := lookups.enter(ctx); err != nil {
			return locationexperience.NGBEItem{}, err
		}
		cancel()
		<-ctx.Done()
		return locationexperience.NGBEItem{}, ctx.Err()
	})

	got, err := New(byProvince(ngbeInEveryProvince(3)), items).Search(ctx, searchText(t))

	calls, _, active := lookups.counts()
	if !errors.Is(err, context.Canceled) || !reflect.DeepEqual(got, locationexperience.GeographicNameSearchResult{}) {
		t.Fatalf("Search() = %+v, %v; want empty, context.Canceled", got, err)
	}
	if calls != lookupConcurrency || active != 0 {
		t.Fatalf("lookups = %d started, %d still active; want %d started, none active", calls, active, lookupConcurrency)
	}
}

func TestSearchJoinsProvinceWorkersBeforeReturning(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	provinces := newGathering(len(locationexperience.SearchProvinces()))
	candidates := candidatesFunc(func(ctx context.Context, _ locationexperience.SearchText, _ locationexperience.SearchProvince) (locationexperience.CandidateBatch, error) {
		defer provinces.leave()
		if err := provinces.enter(ctx); err != nil {
			return locationexperience.CandidateBatch{}, err
		}
		cancel()
		<-ctx.Done()
		return locationexperience.CandidateBatch{}, ctx.Err()
	})

	_, err := New(candidates, unusedItems(t)).Search(ctx, searchText(t))

	if _, _, active := provinces.counts(); !errors.Is(err, context.Canceled) || active != 0 {
		t.Fatalf("Search() error = %v with %d requests active; want context.Canceled, none active", err, active)
	}
}
