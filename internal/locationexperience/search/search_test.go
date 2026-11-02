package search

import (
	"context"
	"errors"
	"reflect"
	"strconv"
	"sync/atomic"
	"testing"

	"github.com/DeJordev/saefora/internal/locationexperience"
)

// candidatesFunc adapts a function to the candidate port.
type candidatesFunc func(context.Context, locationexperience.SearchText, locationexperience.SearchProvince) (locationexperience.CandidateBatch, error)

func (f candidatesFunc) Candidates(ctx context.Context, text locationexperience.SearchText, province locationexperience.SearchProvince) (locationexperience.CandidateBatch, error) {
	return f(ctx, text, province)
}

// itemsFunc adapts a function to the NGBE item port.
type itemsFunc func(context.Context, string) (locationexperience.NGBEItem, error)

func (f itemsFunc) Item(ctx context.Context, id string) (locationexperience.NGBEItem, error) {
	return f(ctx, id)
}

var errProvider = errors.New("provider failed")

func searchText(t *testing.T) locationexperience.SearchText {
	t.Helper()
	text, err := locationexperience.ParseSearchText("San Martiño")
	if err != nil {
		t.Fatalf("ParseSearchText() error = %v", err)
	}
	return text
}

func population(id string) locationexperience.SourceCandidate {
	return locationexperience.SourceCandidate{Source: locationexperience.SourceCartoCiudadPopulation, ID: id, Name: "Lugar " + id}
}

func ngbeCandidate(id string) locationexperience.SourceCandidate {
	point := pindo
	return locationexperience.SourceCandidate{Source: locationexperience.SourceNGBE, ID: id, Point: &point}
}

func populations(count int) []locationexperience.SourceCandidate {
	candidates := make([]locationexperience.SourceCandidate, count)
	for i := range candidates {
		candidates[i] = population(strconv.Itoa(i))
	}
	return candidates
}

func ngbeCandidates(province locationexperience.SearchProvince, count int) []locationexperience.SourceCandidate {
	candidates := make([]locationexperience.SourceCandidate, count)
	for i := range candidates {
		candidates[i] = ngbeCandidate(string(province) + strconv.Itoa(i))
	}
	return candidates
}

// byProvince serves each province its batch; an absent province is empty.
func byProvince(batches map[locationexperience.SearchProvince]locationexperience.CandidateBatch) candidatesFunc {
	return func(_ context.Context, _ locationexperience.SearchText, province locationexperience.SearchProvince) (locationexperience.CandidateBatch, error) {
		return batches[province], nil
	}
}

// permittedItems answers every identifier with a matching orography item.
func permittedItems(_ context.Context, id string) (locationexperience.NGBEItem, error) {
	return locationexperience.NGBEItem{ID: id, Code: "4.2", Name: "Monte " + id, Point: pindo}, nil
}

func unusedItems(t *testing.T) itemsFunc {
	return func(context.Context, string) (locationexperience.NGBEItem, error) {
		t.Error("unexpected NGBE lookup")
		return locationexperience.NGBEItem{}, errProvider
	}
}

func idsOf(candidates []locationexperience.GeographicNameCandidate) []string {
	ids := make([]string, len(candidates))
	for i, candidate := range candidates {
		ids[i] = candidate.ID
	}
	return ids
}

func TestSearchRejectsInvalidTextBeforeAnyRequest(t *testing.T) {
	candidates := candidatesFunc(func(context.Context, locationexperience.SearchText, locationexperience.SearchProvince) (locationexperience.CandidateBatch, error) {
		t.Error("unexpected candidate request")
		return locationexperience.CandidateBatch{}, nil
	})
	searcher := New(candidates, unusedItems(t))

	got, err := searcher.Search(context.Background(), locationexperience.SearchText{})

	if !errors.Is(err, locationexperience.ErrInvalidSearch) || !reflect.DeepEqual(got, locationexperience.GeographicNameSearchResult{}) {
		t.Fatalf("Search() = %+v, %v; want empty, ErrInvalidSearch", got, err)
	}
}

func TestSearchMergesProvincesInFixedOrder(t *testing.T) {
	batches := map[locationexperience.SearchProvince]locationexperience.CandidateBatch{}
	for _, province := range locationexperience.SearchProvinces() {
		batches[province] = locationexperience.CandidateBatch{Candidates: []locationexperience.SourceCandidate{population(string(province))}}
	}
	searcher := New(byProvince(batches), unusedItems(t))

	got, err := searcher.Search(context.Background(), searchText(t))

	want := []string{"a_coruna", "lugo", "ourense", "pontevedra"}
	if err != nil || !reflect.DeepEqual(idsOf(got.Candidates), want) || got.MayBeIncomplete {
		t.Fatalf("Search() = %v, %v, %v; want %v, complete", idsOf(got.Candidates), got.MayBeIncomplete, err, want)
	}
}

func TestSearchReturnsAtMostTenAdmittedResults(t *testing.T) {
	tests := []struct {
		admitted       int
		wantCount      int
		wantIncomplete bool
	}{
		{admitted: 0, wantCount: 0},
		{admitted: 3, wantCount: 3},
		{admitted: 10, wantCount: 10},
		{admitted: 11, wantCount: 10, wantIncomplete: true},
	}
	for _, test := range tests {
		t.Run(strconv.Itoa(test.admitted), func(t *testing.T) {
			searcher := New(byProvince(map[locationexperience.SearchProvince]locationexperience.CandidateBatch{
				locationexperience.ProvinceACoruna: {Candidates: populations(test.admitted)},
			}), unusedItems(t))

			got, err := searcher.Search(context.Background(), searchText(t))

			if err != nil || len(got.Candidates) != test.wantCount || got.MayBeIncomplete != test.wantIncomplete {
				t.Fatalf("Search() = %d results, incomplete %v, %v; want %d, %v", len(got.Candidates), got.MayBeIncomplete, err, test.wantCount, test.wantIncomplete)
			}
			if got.Candidates == nil {
				t.Fatal("Search() candidates = nil, want an empty list")
			}
		})
	}
}

func TestSearchKeepsTheFirstTenInSourceOrder(t *testing.T) {
	searcher := New(byProvince(map[locationexperience.SearchProvince]locationexperience.CandidateBatch{
		locationexperience.ProvinceACoruna: {Candidates: populations(11)},
	}), unusedItems(t))

	got, err := searcher.Search(context.Background(), searchText(t))

	want := []string{"0", "1", "2", "3", "4", "5", "6", "7", "8", "9"}
	if err != nil || !reflect.DeepEqual(idsOf(got.Candidates), want) {
		t.Fatalf("Search() = %v, %v; want %v", idsOf(got.Candidates), err, want)
	}
}

func TestSearchMarksSourceMaximumsIncomplete(t *testing.T) {
	searcher := New(byProvince(map[locationexperience.SearchProvince]locationexperience.CandidateBatch{
		locationexperience.ProvinceLugo: {Candidates: populations(2), MayBeIncomplete: true},
	}), unusedItems(t))

	got, err := searcher.Search(context.Background(), searchText(t))

	if err != nil || len(got.Candidates) != 2 || !got.MayBeIncomplete {
		t.Fatalf("Search() = %d results, incomplete %v, %v; want 2, true", len(got.Candidates), got.MayBeIncomplete, err)
	}
}

func TestSearchConsidersAtMostTwentyCandidates(t *testing.T) {
	batch := append(populations(19), ngbeCandidates(locationexperience.ProvinceACoruna, 2)...)
	searcher := New(byProvince(map[locationexperience.SearchProvince]locationexperience.CandidateBatch{
		locationexperience.ProvinceACoruna: {Candidates: batch},
	}), itemsFunc(permittedItems))

	got, err := searcher.Search(context.Background(), searchText(t))

	if err != nil || got.Diagnostics.Lookups != 1 || !got.MayBeIncomplete {
		t.Fatalf("Search() lookups %d, incomplete %v, %v; want 1, true", got.Diagnostics.Lookups, got.MayBeIncomplete, err)
	}
}

func TestSearchLooksUpAtMostTwelveItems(t *testing.T) {
	batches := map[locationexperience.SearchProvince]locationexperience.CandidateBatch{}
	for _, province := range locationexperience.SearchProvinces() {
		batches[province] = locationexperience.CandidateBatch{Candidates: ngbeCandidates(province, 4)}
	}
	var calls atomic.Int32
	items := itemsFunc(func(ctx context.Context, id string) (locationexperience.NGBEItem, error) {
		calls.Add(1)
		return permittedItems(ctx, id)
	})
	searcher := New(byProvince(batches), items)

	got, err := searcher.Search(context.Background(), searchText(t))

	if err != nil || calls.Load() != 12 || got.Diagnostics.Lookups != 12 || len(got.Candidates) != 10 || !got.MayBeIncomplete {
		t.Fatalf("Search() = %d results, %d calls, %+v, %v; want 10, 12 calls, incomplete", len(got.Candidates), calls.Load(), got, err)
	}
}

func TestSearchShowsOfficialNGBEResults(t *testing.T) {
	searcher := New(byProvince(map[locationexperience.SearchProvince]locationexperience.CandidateBatch{
		locationexperience.ProvinceACoruna: {Candidates: []locationexperience.SourceCandidate{pindoCandidate()}},
	}), itemsFunc(func(context.Context, string) (locationexperience.NGBEItem, error) {
		return pindoItem("4.2.1"), nil
	}))

	got, err := searcher.Search(context.Background(), searchText(t))

	point := pindo
	want := []locationexperience.GeographicNameCandidate{{
		Source: locationexperience.SourceNGBE, ID: "55117", Name: "Monte do Pindo", NGBECode: "4.2.1",
		Municipality: "Carnota", Province: "A Coruña", Coordinate: &point,
	}}
	if err != nil || !reflect.DeepEqual(got.Candidates, want) || got.Diagnostics.Lookups != 1 {
		t.Fatalf("Search() = %+v, %v; want %+v", got, err, want)
	}
}

func TestSearchOutcomes(t *testing.T) {
	tests := map[string]struct {
		batches         map[locationexperience.SearchProvince]locationexperience.CandidateBatch
		failing         map[locationexperience.SearchProvince]bool
		items           itemsFunc
		wantIDs         []string
		wantIncomplete  bool
		wantUnavailable bool
		wantDiagnostics locationexperience.SearchDiagnostics
	}{
		"no matches": {wantIDs: []string{}},
		"only excluded classes": {
			batches: map[locationexperience.SearchProvince]locationexperience.CandidateBatch{
				locationexperience.ProvinceLugo: {Candidates: []locationexperience.SourceCandidate{ngbeCandidate("7")}},
			},
			items: func(_ context.Context, id string) (locationexperience.NGBEItem, error) {
				return locationexperience.NGBEItem{ID: id, Code: "3.1", Name: "Rúa", Point: pindo}, nil
			},
			wantIDs: []string{}, wantDiagnostics: locationexperience.SearchDiagnostics{Lookups: 1},
		},
		"unknown class only": {
			batches: map[locationexperience.SearchProvince]locationexperience.CandidateBatch{
				locationexperience.ProvinceLugo: {Candidates: []locationexperience.SourceCandidate{ngbeCandidate("7")}},
			},
			items: func(_ context.Context, id string) (locationexperience.NGBEItem, error) {
				return locationexperience.NGBEItem{ID: id, Code: "9.1", Name: "Algo", Point: pindo}, nil
			},
			wantIDs: []string{}, wantIncomplete: true, wantDiagnostics: locationexperience.SearchDiagnostics{Lookups: 1},
		},
		"join mismatch only": {
			batches: map[locationexperience.SearchProvince]locationexperience.CandidateBatch{
				locationexperience.ProvinceLugo: {Candidates: []locationexperience.SourceCandidate{ngbeCandidate("7")}},
			},
			items: func(context.Context, string) (locationexperience.NGBEItem, error) {
				return locationexperience.NGBEItem{ID: "8", Code: "4.2", Name: "Monte", Point: pindo}, nil
			},
			wantIDs: []string{}, wantIncomplete: true,
			wantDiagnostics: locationexperience.SearchDiagnostics{Lookups: 1, JoinMismatches: 1},
		},
		"results with a failed province": {
			batches: map[locationexperience.SearchProvince]locationexperience.CandidateBatch{
				locationexperience.ProvinceLugo: {Candidates: []locationexperience.SourceCandidate{population("1")}},
			},
			failing: map[locationexperience.SearchProvince]bool{locationexperience.ProvinceACoruna: true},
			wantIDs: []string{"1"}, wantIncomplete: true,
		},
		"results with a failed lookup": {
			batches: map[locationexperience.SearchProvince]locationexperience.CandidateBatch{
				locationexperience.ProvinceLugo: {Candidates: []locationexperience.SourceCandidate{ngbeCandidate("7"), population("1")}},
			},
			items: func(context.Context, string) (locationexperience.NGBEItem, error) {
				return locationexperience.NGBEItem{}, errProvider
			},
			wantIDs: []string{"1"}, wantIncomplete: true,
			wantDiagnostics: locationexperience.SearchDiagnostics{Lookups: 1, LookupFailures: 1},
		},
		"every province failed": {
			failing: map[locationexperience.SearchProvince]bool{
				locationexperience.ProvinceACoruna: true, locationexperience.ProvinceLugo: true,
				locationexperience.ProvinceOurense: true, locationexperience.ProvincePontevedra: true,
			},
			wantUnavailable: true,
		},
		"failed province and nothing admitted": {
			failing:         map[locationexperience.SearchProvince]bool{locationexperience.ProvinceOurense: true},
			wantUnavailable: true,
		},
		"every lookup failed": {
			batches: map[locationexperience.SearchProvince]locationexperience.CandidateBatch{
				locationexperience.ProvinceLugo: {Candidates: []locationexperience.SourceCandidate{ngbeCandidate("7"), ngbeCandidate("8")}},
			},
			items: func(context.Context, string) (locationexperience.NGBEItem, error) {
				return locationexperience.NGBEItem{}, errProvider
			},
			wantUnavailable: true,
			wantDiagnostics: locationexperience.SearchDiagnostics{Lookups: 2, LookupFailures: 2},
		},
		"failed lookup after a join mismatch": {
			batches: map[locationexperience.SearchProvince]locationexperience.CandidateBatch{
				locationexperience.ProvinceLugo: {Candidates: []locationexperience.SourceCandidate{ngbeCandidate("7"), ngbeCandidate("8")}},
			},
			items: func(_ context.Context, id string) (locationexperience.NGBEItem, error) {
				if id == "8" {
					return locationexperience.NGBEItem{}, errProvider
				}
				return locationexperience.NGBEItem{ID: "9", Code: "4.2", Name: "Monte", Point: pindo}, nil
			},
			wantUnavailable: true,
			wantDiagnostics: locationexperience.SearchDiagnostics{Lookups: 2, LookupFailures: 1, JoinMismatches: 1},
		},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			items := test.items
			if items == nil {
				items = unusedItems(t)
			}

			got, err := New(failingProvinces(test.batches, test.failing), items).Search(context.Background(), searchText(t))

			if test.wantUnavailable {
				assertUnavailable(t, got, err, test.wantDiagnostics)
				return
			}
			if err != nil || !reflect.DeepEqual(idsOf(got.Candidates), test.wantIDs) || got.MayBeIncomplete != test.wantIncomplete || got.Diagnostics != test.wantDiagnostics {
				t.Fatalf("Search() = %v, incomplete %v, %+v, %v; want %v, %v, %+v", idsOf(got.Candidates), got.MayBeIncomplete, got.Diagnostics, err, test.wantIDs, test.wantIncomplete, test.wantDiagnostics)
			}
		})
	}
}

// failingProvinces serves batches, failing each province in failing.
func failingProvinces(batches map[locationexperience.SearchProvince]locationexperience.CandidateBatch, failing map[locationexperience.SearchProvince]bool) candidatesFunc {
	return func(_ context.Context, _ locationexperience.SearchText, province locationexperience.SearchProvince) (locationexperience.CandidateBatch, error) {
		if failing[province] {
			return locationexperience.CandidateBatch{}, errProvider
		}
		return batches[province], nil
	}
}

// assertUnavailable requires ErrSearchUnavailable wrapping the provider
// cause, with only diagnostics in the result.
func assertUnavailable(t *testing.T, got locationexperience.GeographicNameSearchResult, err error, diagnostics locationexperience.SearchDiagnostics) {
	t.Helper()
	want := locationexperience.GeographicNameSearchResult{Diagnostics: diagnostics}
	if !errors.Is(err, locationexperience.ErrSearchUnavailable) || !errors.Is(err, errProvider) || !reflect.DeepEqual(got, want) {
		t.Fatalf("Search() = %+v, %v; want %+v, ErrSearchUnavailable wrapping the cause", got, err, want)
	}
}
