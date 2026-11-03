package publicapi_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"

	api "github.com/DeJordev/saefora/internal/generated"
	"github.com/DeJordev/saefora/internal/locationexperience"
	"github.com/DeJordev/saefora/internal/locationexperience/publicapi"
	"github.com/DeJordev/saefora/internal/locationexperience/searchlimit"
)

// sentinelSearchText is submitted text that must never be disclosed.
const sentinelSearchText = "Texto Secreto"

// fakeSearcher answers every search with answer and records the texts it
// received.
type fakeSearcher struct {
	mu     sync.Mutex
	texts  []string
	answer func(context.Context, locationexperience.SearchText) (locationexperience.GeographicNameSearchResult, error)
}

func (f *fakeSearcher) Search(ctx context.Context, text locationexperience.SearchText) (locationexperience.GeographicNameSearchResult, error) {
	f.mu.Lock()
	f.texts = append(f.texts, text.Value())
	f.mu.Unlock()
	return f.answer(ctx, text)
}

func (f *fakeSearcher) received() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.texts...)
}

func searchAnswering(result locationexperience.GeographicNameSearchResult, err error) *fakeSearcher {
	return &fakeSearcher{answer: func(context.Context, locationexperience.SearchText) (locationexperience.GeographicNameSearchResult, error) {
		return result, err
	}}
}

func newSearchHandler(searcher publicapi.Searcher) publicapi.SearchHandler {
	logger, _ := newLogger()
	return publicapi.NewSearchHandler(searcher, searchlimit.New(), logger)
}

func searchRequest(text string) api.SearchGeographicNamesRequestObject {
	return api.SearchGeographicNamesRequestObject{Body: &api.GeographicNameSearchRequest{Text: text}}
}

// searchRefusal returns the status and code of a documented search refusal,
// failing for any other response.
func searchRefusal(t *testing.T, response api.SearchGeographicNamesResponseObject) (int, api.GeographicNameSearchApiErrorCode) {
	t.Helper()
	switch r := response.(type) {
	case api.SearchGeographicNames400JSONResponse:
		assertNoStore(t, r.Headers.CacheControl)
		return 400, r.Body.Code
	case api.SearchGeographicNames503JSONResponse:
		assertNoStore(t, r.Headers.CacheControl)
		return 503, r.Body.Code
	default:
		t.Fatalf("response = %#v, want a search refusal", response)
		return 0, ""
	}
}

// searchBody returns the JSON of a successful search response.
func searchBody(t *testing.T, response api.SearchGeographicNamesResponseObject) string {
	t.Helper()
	ok, isOK := response.(api.SearchGeographicNames200JSONResponse)
	if !isOK {
		t.Fatalf("response = %#v, want 200", response)
	}
	assertNoStore(t, ok.Headers.CacheControl)
	body, err := json.Marshal(ok.Body)
	if err != nil {
		t.Fatalf("encode: %v", err)
	}
	return string(body)
}

func TestSearchGeographicNamesSearchesTheTrimmedTextOnceAndProjectsItsResult(t *testing.T) {
	searcher := searchAnswering(locationexperience.GeographicNameSearchResult{
		Candidates: []locationexperience.GeographicNameCandidate{
			population("15030000101", "San Martiño", "Ourense", ""),
			ngbeName("77", "San Martiño", "4.1", 42.5, -8.1),
		},
		MayBeIncomplete: true,
		Diagnostics:     locationexperience.SearchDiagnostics{Lookups: 1, JoinMismatches: 1},
	}, nil)

	response, err := newSearchHandler(searcher).SearchGeographicNames(context.Background(), searchRequest("  San Martiño \t"))
	if err != nil {
		t.Fatalf("SearchGeographicNames: %v", err)
	}

	if got := searcher.received(); len(got) != 1 || got[0] != "San Martiño" {
		t.Fatalf("searched %q, want the trimmed text once", got)
	}
	want := `{"mayBeIncomplete":true,"results":[` +
		`{"id":"15030000101","kind":{"code":"population"},"municipality":"Ourense","name":"San Martiño","source":"cartociudad_population"},` +
		`{"coordinate":{"latitude":42.5,"longitude":-8.1},"id":"77","kind":{"code":"ngbe","ngbeCode":"4.1"},"name":"San Martiño","source":"ngbe"}]}`
	if got := searchBody(t, response); got != want {
		t.Fatalf("body = %s\nwant   %s", got, want)
	}
}

func TestSearchGeographicNamesAnswersAnEmptySearchWithItsIncompleteness(t *testing.T) {
	for _, incomplete := range []bool{false, true} {
		t.Run(fmt.Sprint(incomplete), func(t *testing.T) {
			searcher := searchAnswering(locationexperience.GeographicNameSearchResult{MayBeIncomplete: incomplete}, nil)

			response, err := newSearchHandler(searcher).SearchGeographicNames(context.Background(), searchRequest("Lugo"))
			if err != nil {
				t.Fatalf("SearchGeographicNames: %v", err)
			}

			want := fmt.Sprintf(`{"mayBeIncomplete":%t,"results":[]}`, incomplete)
			if got := searchBody(t, response); got != want {
				t.Fatalf("body = %s, want %s", got, want)
			}
		})
	}
}

func TestSearchGeographicNamesRefusesInvalidTextBeforeSearching(t *testing.T) {
	tests := map[string]api.SearchGeographicNamesRequestObject{
		"missing body":      {},
		"empty text":        searchRequest(""),
		"blank text":        searchRequest(" \t\n "),
		"one code point":    searchRequest("  ñ  "),
		"101 code points":   searchRequest(strings.Repeat("ñ", 101)),
		"control character": searchRequest("San\x00Martiño"),
		"invalid UTF-8":     searchRequest("San \xff Martiño"),
	}
	for name, request := range tests {
		t.Run(name, func(t *testing.T) {
			searcher := searchAnswering(locationexperience.GeographicNameSearchResult{}, nil)

			response, err := newSearchHandler(searcher).SearchGeographicNames(context.Background(), request)
			if err != nil {
				t.Fatalf("SearchGeographicNames: %v", err)
			}

			if status, code := searchRefusal(t, response); status != 400 || code != api.GeographicNameSearchApiErrorCodeInvalidRequest {
				t.Fatalf("refusal = %d %s, want 400 invalid_request", status, code)
			}
			if calls := len(searcher.received()); calls != 0 {
				t.Fatalf("searched %d times, want none", calls)
			}
		})
	}
}

func TestSearchGeographicNamesAcceptsTheInclusiveLengthLimits(t *testing.T) {
	for _, text := range []string{"ñá", strings.Repeat("ñ", 100), " " + strings.Repeat("ñ", 100) + " "} {
		searcher := searchAnswering(locationexperience.GeographicNameSearchResult{}, nil)

		response, err := newSearchHandler(searcher).SearchGeographicNames(context.Background(), searchRequest(text))
		if err != nil {
			t.Fatalf("SearchGeographicNames(%d bytes): %v", len(text), err)
		}

		searchBody(t, response)
	}
}

func TestSearchGeographicNamesAnswersAnUnavailableSourceAsTemporaryRefusal(t *testing.T) {
	searcher := searchAnswering(locationexperience.GeographicNameSearchResult{
		Diagnostics: locationexperience.SearchDiagnostics{Lookups: 2, LookupFailures: 2},
	}, fmt.Errorf("read province: %w", locationexperience.ErrSearchUnavailable))

	response, err := newSearchHandler(searcher).SearchGeographicNames(context.Background(), searchRequest("Lugo"))
	if err != nil {
		t.Fatalf("SearchGeographicNames: %v", err)
	}

	if status, code := searchRefusal(t, response); status != 503 || code != api.GeographicNameSearchApiErrorCodeSourceUnavailable {
		t.Fatalf("refusal = %d %s, want 503 source_unavailable", status, code)
	}
}

func TestSearchGeographicNamesReturnsDefectsWithoutTheirCause(t *testing.T) {
	hostile := errors.New("GET https://upstream.example/" + sentinelSearchText + " " + sentinelSearchID)
	tests := map[string]*fakeSearcher{
		"unexpected search error": searchAnswering(locationexperience.GeographicNameSearchResult{}, hostile),
		"unprojectable result": searchAnswering(locationexperience.GeographicNameSearchResult{
			Candidates: []locationexperience.GeographicNameCandidate{population(sentinelSearchID, "", "", "")},
		}, nil),
	}
	for name, searcher := range tests {
		t.Run(name, func(t *testing.T) {
			response, err := newSearchHandler(searcher).SearchGeographicNames(context.Background(), searchRequest(sentinelSearchText))

			if err == nil || response != nil {
				t.Fatalf("SearchGeographicNames = %#v, %v; want only an error", response, err)
			}
			for _, text := range []string{err.Error(), fmt.Sprintf("%+v", err), fmt.Sprintf("%#v", err)} {
				for _, private := range []string{sentinelSearchText, sentinelSearchID, "upstream.example"} {
					if strings.Contains(text, private) {
						t.Fatalf("error %q discloses %q", text, private)
					}
				}
			}
		})
	}
}

func TestSearchGeographicNamesLetsTheCallerPrevailOverALateOutcome(t *testing.T) {
	late := map[string]error{
		"success":     nil,
		"unavailable": locationexperience.ErrSearchUnavailable,
		"defect":      errors.New("late defect"),
	}
	for name, lateErr := range late {
		for _, end := range []error{context.Canceled, context.DeadlineExceeded} {
			t.Run(name+"/"+end.Error(), func(t *testing.T) {
				ctx, cancel := context.WithCancel(context.Background())
				defer cancel()
				searcher := &fakeSearcher{answer: func(context.Context, locationexperience.SearchText) (locationexperience.GeographicNameSearchResult, error) {
					cancel()
					return locationexperience.GeographicNameSearchResult{
						Candidates: []locationexperience.GeographicNameCandidate{population("1", "Lugo", "", "")},
					}, lateErr
				}}

				response, err := newSearchHandler(searcher).SearchGeographicNames(ctxEndingWith(ctx, end), searchRequest("Lugo"))

				if response != nil || !errors.Is(err, end) {
					t.Fatalf("SearchGeographicNames = %#v, %v; want only %v", response, err, end)
				}
			})
		}
	}
}

func TestSearchGeographicNamesDoesNotSearchForAnEndedCaller(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	searcher := searchAnswering(locationexperience.GeographicNameSearchResult{}, nil)

	response, err := newSearchHandler(searcher).SearchGeographicNames(ctx, searchRequest("Lugo"))

	if response != nil || !errors.Is(err, context.Canceled) {
		t.Fatalf("SearchGeographicNames = %#v, %v; want only the cancellation", response, err)
	}
	if calls := len(searcher.received()); calls != 0 {
		t.Fatalf("searched %d times, want none", calls)
	}
}

// endingContext reports end, rather than its cancellation cause, once its
// parent is done, so one helper models both a cancellation and a deadline.
type endingContext struct {
	context.Context
	end error
}

func (c endingContext) Err() error {
	if c.Context.Err() == nil {
		return nil
	}
	return c.end
}

func ctxEndingWith(ctx context.Context, end error) context.Context {
	return endingContext{Context: ctx, end: end}
}
