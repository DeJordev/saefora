package search

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/DeJordev/saefora/internal/locationexperience"
)

// expiringBudget replaces the five-second budget with one the test expires
// at a chosen point, so no wall-clock timing decides the outcome.
func expiringBudget(searcher *Searcher) (expire func()) {
	var cancel context.CancelFunc
	searcher.withBudget = func(ctx context.Context) (context.Context, context.CancelFunc) {
		var budget context.Context
		budget, cancel = context.WithCancel(ctx)
		return budget, cancel
	}
	return func() { cancel() }
}

func TestSearchReturnsAnAlreadyCancelledCallerWithoutRequests(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	candidates := candidatesFunc(func(context.Context, locationexperience.SearchText, locationexperience.SearchProvince) (locationexperience.CandidateBatch, error) {
		t.Error("unexpected candidate request")
		return locationexperience.CandidateBatch{}, nil
	})

	got, err := New(candidates, unusedItems(t)).Search(ctx, searchText(t))

	if !errors.Is(err, context.Canceled) || !reflect.DeepEqual(got, locationexperience.GeographicNameSearchResult{}) {
		t.Fatalf("Search() = %+v, %v; want empty, context.Canceled", got, err)
	}
}

func TestSearchCallerCancellationDiscardsPartialResults(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	candidates := candidatesFunc(func(ctx context.Context, _ locationexperience.SearchText, province locationexperience.SearchProvince) (locationexperience.CandidateBatch, error) {
		if province == locationexperience.ProvinceACoruna {
			return locationexperience.CandidateBatch{Candidates: []locationexperience.SourceCandidate{population("1"), ngbeCandidate("7")}}, nil
		}
		return locationexperience.CandidateBatch{}, nil
	})
	items := itemsFunc(func(ctx context.Context, _ string) (locationexperience.NGBEItem, error) {
		cancel()
		<-ctx.Done()
		return locationexperience.NGBEItem{}, ctx.Err()
	})

	got, err := New(candidates, items).Search(ctx, searchText(t))

	if !errors.Is(err, context.Canceled) || errors.Is(err, locationexperience.ErrSearchUnavailable) || !reflect.DeepEqual(got, locationexperience.GeographicNameSearchResult{}) {
		t.Fatalf("Search() = %+v, %v; want empty, the caller's context.Canceled", got, err)
	}
}

func TestSearchCallerCancellationDominatesAdmittedResults(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	candidates := candidatesFunc(func(_ context.Context, _ locationexperience.SearchText, province locationexperience.SearchProvince) (locationexperience.CandidateBatch, error) {
		if province == locationexperience.ProvincePontevedra {
			cancel()
		}
		return locationexperience.CandidateBatch{Candidates: []locationexperience.SourceCandidate{population(string(province))}}, nil
	})

	got, err := New(candidates, unusedItems(t)).Search(ctx, searchText(t))

	if !errors.Is(err, context.Canceled) || !reflect.DeepEqual(got, locationexperience.GeographicNameSearchResult{}) {
		t.Fatalf("Search() = %+v, %v; want empty, context.Canceled", got, err)
	}
}

func TestSearchReturnsAnExpiredCallerDeadlineWithoutRequests(t *testing.T) {
	ctx, cancel := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
	defer cancel()
	candidates := candidatesFunc(func(context.Context, locationexperience.SearchText, locationexperience.SearchProvince) (locationexperience.CandidateBatch, error) {
		t.Error("unexpected candidate request")
		return locationexperience.CandidateBatch{}, nil
	})

	got, err := New(candidates, unusedItems(t)).Search(ctx, searchText(t))

	if !errors.Is(err, context.DeadlineExceeded) || !reflect.DeepEqual(got, locationexperience.GeographicNameSearchResult{}) {
		t.Fatalf("Search() = %+v, %v; want empty, context.DeadlineExceeded", got, err)
	}
}

func TestSearchKeepsAnEarlierCallerDeadline(t *testing.T) {
	deadline := time.Now().Add(time.Second)
	ctx, cancel := context.WithDeadline(context.Background(), deadline)
	defer cancel()
	seen := make(chan time.Time, len(locationexperience.SearchProvinces()))
	candidates := candidatesFunc(func(ctx context.Context, _ locationexperience.SearchText, _ locationexperience.SearchProvince) (locationexperience.CandidateBatch, error) {
		requestDeadline, _ := ctx.Deadline()
		seen <- requestDeadline
		return locationexperience.CandidateBatch{}, nil
	})

	if _, err := New(candidates, unusedItems(t)).Search(ctx, searchText(t)); err != nil {
		t.Fatalf("Search() error = %v", err)
	}

	close(seen)
	for requestDeadline := range seen {
		if !requestDeadline.Equal(deadline) {
			t.Fatalf("request deadline = %v, want the caller's %v", requestDeadline, deadline)
		}
	}
}

func TestSearchOwnsAFiveSecondBudget(t *testing.T) {
	seen := make(chan time.Time, len(locationexperience.SearchProvinces()))
	candidates := candidatesFunc(func(ctx context.Context, _ locationexperience.SearchText, _ locationexperience.SearchProvince) (locationexperience.CandidateBatch, error) {
		requestDeadline, ok := ctx.Deadline()
		if !ok {
			t.Error("request has no deadline")
		}
		seen <- requestDeadline
		return locationexperience.CandidateBatch{}, nil
	})

	before := time.Now()
	_, err := New(candidates, unusedItems(t)).Search(context.Background(), searchText(t))
	after := time.Now()

	if err != nil {
		t.Fatalf("Search() error = %v", err)
	}
	close(seen)
	for requestDeadline := range seen {
		if requestDeadline.Before(before.Add(5*time.Second)) || requestDeadline.After(after.Add(5*time.Second)) {
			t.Fatalf("request deadline = %v, want five seconds after the search started", requestDeadline)
		}
	}
}

func TestSearchInternalExpiryKeepsAlreadyAdmittedResults(t *testing.T) {
	candidates := byProvince(map[locationexperience.SearchProvince]locationexperience.CandidateBatch{
		locationexperience.ProvinceACoruna: {Candidates: []locationexperience.SourceCandidate{ngbeCandidate("7"), population("1")}},
	})
	var expire func()
	items := itemsFunc(func(ctx context.Context, _ string) (locationexperience.NGBEItem, error) {
		expire()
		<-ctx.Done()
		return locationexperience.NGBEItem{}, ctx.Err()
	})
	searcher := New(candidates, items)
	expire = expiringBudget(searcher)

	got, err := searcher.Search(context.Background(), searchText(t))

	if err != nil || !reflect.DeepEqual(idsOf(got.Candidates), []string{"1"}) || !got.MayBeIncomplete {
		t.Fatalf("Search() = %v, incomplete %v, %v; want [1], incomplete", idsOf(got.Candidates), got.MayBeIncomplete, err)
	}
}

func TestSearchInternalExpiryWithoutResultsIsUnavailable(t *testing.T) {
	var expire func()
	candidates := candidatesFunc(func(ctx context.Context, _ locationexperience.SearchText, province locationexperience.SearchProvince) (locationexperience.CandidateBatch, error) {
		if province == locationexperience.ProvinceLugo {
			expire()
		}
		<-ctx.Done()
		return locationexperience.CandidateBatch{}, ctx.Err()
	})
	searcher := New(candidates, unusedItems(t))
	expire = expiringBudget(searcher)

	got, err := searcher.Search(context.Background(), searchText(t))

	if !errors.Is(err, locationexperience.ErrSearchUnavailable) || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Search() error = %v; want ErrSearchUnavailable, not a caller context error", err)
	}
	if !reflect.DeepEqual(got, locationexperience.GeographicNameSearchResult{}) {
		t.Fatalf("Search() = %+v, want only empty diagnostics", got)
	}
}

func TestSearchStartsNoLookupAfterInternalExpiry(t *testing.T) {
	candidates := byProvince(map[locationexperience.SearchProvince]locationexperience.CandidateBatch{
		locationexperience.ProvinceACoruna: {Candidates: append(ngbeCandidates(locationexperience.ProvinceACoruna, 3), population("1"))},
	})
	var expire func()
	searcher := New(candidates, nil)
	expire = expiringBudget(searcher)
	searcher.candidates = candidatesFunc(func(ctx context.Context, text locationexperience.SearchText, province locationexperience.SearchProvince) (locationexperience.CandidateBatch, error) {
		batch, err := candidates(ctx, text, province)
		if province == locationexperience.ProvincePontevedra {
			expire()
		}
		return batch, err
	})
	searcher.items = unusedItems(t)

	got, err := searcher.Search(context.Background(), searchText(t))

	if err != nil || !reflect.DeepEqual(idsOf(got.Candidates), []string{"1"}) || !got.MayBeIncomplete || got.Diagnostics.Lookups != 0 {
		t.Fatalf("Search() = %v, %+v, %v; want [1], incomplete, no lookups", idsOf(got.Candidates), got, err)
	}
}
