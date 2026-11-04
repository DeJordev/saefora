package app

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/DeJordev/saefora/internal/hiking"
	"github.com/DeJordev/saefora/internal/locationexperience"
	locationapi "github.com/DeJordev/saefora/internal/locationexperience/publicapi"
	"github.com/DeJordev/saefora/internal/locationexperience/searchlimit"
	"github.com/DeJordev/saefora/internal/platform/httpserver"
)

const (
	geographicNameSearchesPath    = "/api/v1/geographic-name-searches"
	geographicNameResolutionsPath = "/api/v1/geographic-name-resolutions"
)

// sentinelName is a submitted text no log may carry.
const sentinelName = "Sentinela Ourensá"

// countingSearcher answers every search with one population result and
// counts the searches it receives.
type countingSearcher struct{ calls atomic.Int32 }

func (s *countingSearcher) Search(context.Context, locationexperience.SearchText) (locationexperience.GeographicNameSearchResult, error) {
	s.calls.Add(1)
	return locationexperience.GeographicNameSearchResult{Candidates: []locationexperience.GeographicNameCandidate{{
		Source: locationexperience.SourceCartoCiudadPopulation, ID: "150780001", Name: "San Martiño",
	}}}, nil
}

// countingEvaluator counts the location evaluations it receives and answers
// none usefully; a search must never reach it.
type countingEvaluator struct{ calls atomic.Int32 }

func (e *countingEvaluator) Evaluate(context.Context, locationexperience.Request) (locationexperience.LocationEvaluation, error) {
	e.calls.Add(1)
	return locationexperience.LocationEvaluation{}, context.Canceled
}

func searchServer(t *testing.T, logs *bytes.Buffer, options ...Option) http.Handler {
	t.Helper()
	// No route use cases, database or forecast provider are composed: a
	// search that touched any of them would fail rather than answer.
	server, err := httpserver.New("127.0.0.1:0", NewHandler(&fakeChecker{}, nil, nil, options...),
		slog.New(slog.NewTextHandler(logs, nil)))
	if err != nil {
		t.Fatalf("assemble server: %v", err)
	}
	return server.Handler
}

func postSearch(handler http.Handler) *httptest.ResponseRecorder {
	request := httptest.NewRequest(http.MethodPost, geographicNameSearchesPath,
		strings.NewReader(`{"text":"`+sentinelName+`"}`))
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	return recorder
}

// Without search composition, by default or beside location evaluation, a
// valid search answers the generic 500 without logging its text.
func TestGeographicNameSearchFailsClosedUntilComposed(t *testing.T) {
	cases := []struct {
		name    string
		options []Option
	}{
		{name: "default"},
		{name: "location evaluation only", options: []Option{
			WithLocationEvaluation(locationapi.NewHandler(&countingEvaluator{}, slog.New(slog.DiscardHandler)))}},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			var logs bytes.Buffer
			recorder := postSearch(searchServer(t, &logs, testCase.options...))

			if recorder.Code != http.StatusInternalServerError || recorder.Header().Get("Cache-Control") != "no-store" ||
				strings.TrimSpace(recorder.Body.String()) != `{"status":"error"}` {
				t.Fatalf("got %d %v %q, want the generic 500", recorder.Code, recorder.Header(), recorder.Body.String())
			}
			if !bytes.Contains(logs.Bytes(), []byte("strict handler failure")) || bytes.Contains(logs.Bytes(), []byte(sentinelName)) {
				t.Fatalf("expected the transport's failure log without the text, got %s", logs.String())
			}
		})
	}
}

// Composed search answers through its own adapter alone: location and route
// evaluation stay fail-closed, and nothing else is needed to search.
func TestWithGeographicNameSearchComposesSearchOnly(t *testing.T) {
	searcher := &countingSearcher{}
	var logs bytes.Buffer
	handler := searchServer(t, &logs,
		WithGeographicNameSearch(locationapi.NewSearchHandler(searcher, searchlimit.New(), slog.New(slog.DiscardHandler))))

	searched := postSearch(handler)
	if searched.Code != http.StatusOK || searcher.calls.Load() != 1 ||
		!strings.Contains(searched.Body.String(), `"id":"150780001"`) {
		t.Fatalf("search: got %d %q after %d searches, want one delegated 200", searched.Code, searched.Body.String(), searcher.calls.Load())
	}

	located := postLocation(handler)
	evaluated := httptest.NewRecorder()
	handler.ServeHTTP(evaluated, httptest.NewRequest(http.MethodGet,
		"/api/v1/routes/6f1d2c1e-8a8c-4c47-9f61-5d1c8c2a6b10/evaluation", nil))
	for name, recorder := range map[string]*httptest.ResponseRecorder{"location": located, "route evaluation": evaluated} {
		if recorder.Code != http.StatusInternalServerError {
			t.Errorf("%s: got %d, want the fail-closed generic 500", name, recorder.Code)
		}
	}
	if searcher.calls.Load() != 1 {
		t.Fatalf("searches = %d, want only the search request delegated", searcher.calls.Load())
	}
}

// Location evaluation and search composed together each reach only their
// own adapter.
func TestSearchAndLocationCompositionsDispatchIndependently(t *testing.T) {
	searcher := &countingSearcher{}
	evaluator := &countingEvaluator{}
	var logs bytes.Buffer
	handler := searchServer(t, &logs,
		WithLocationEvaluation(locationapi.NewHandler(evaluator, slog.New(slog.DiscardHandler))),
		WithGeographicNameSearch(locationapi.NewSearchHandler(searcher, searchlimit.New(), slog.New(slog.DiscardHandler))))

	if recorder := postSearch(handler); recorder.Code != http.StatusOK {
		t.Fatalf("search: got %d %q, want 200", recorder.Code, recorder.Body.String())
	}
	if searcher.calls.Load() != 1 || evaluator.calls.Load() != 0 {
		t.Fatalf("after search: %d searches, %d evaluations; want 1, 0", searcher.calls.Load(), evaluator.calls.Load())
	}

	postLocation(handler)
	if searcher.calls.Load() != 1 || evaluator.calls.Load() != 1 {
		t.Fatalf("after location: %d searches, %d evaluations; want 1, 1", searcher.calls.Load(), evaluator.calls.Load())
	}
}

// sentinelResolutionID is a selected identifier no log may carry.
const sentinelResolutionID = "9182736450"

// countingResolver answers every resolution with the selected NGBE item at one
// point and counts the resolutions it receives.
type countingResolver struct{ calls atomic.Int32 }

func (r *countingResolver) Resolve(_ context.Context, selection locationexperience.GeographicNameSelection) (locationexperience.GeographicNameResolution, error) {
	r.calls.Add(1)
	return locationexperience.GeographicNameResolution{
		Source: selection.Source, ID: selection.ID, Name: "Pena Corneira", NGBECode: "2.1.8",
		Coordinate: hiking.Coordinate{Latitude: 42.33, Longitude: -7.86},
	}, nil
}

func withResolution(resolver locationapi.Resolver) Option {
	return WithGeographicNameResolution(locationapi.NewResolutionHandler(resolver, searchlimit.New()))
}

func postResolution(handler http.Handler) *httptest.ResponseRecorder {
	request := httptest.NewRequest(http.MethodPost, geographicNameResolutionsPath,
		strings.NewReader(`{"source":"ngbe","id":"`+sentinelResolutionID+`"}`))
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	return recorder
}

// Without resolution composition, whatever else is composed, a valid selection
// answers the generic 500 without logging its identifier.
func TestGeographicNameResolutionFailsClosedUntilComposed(t *testing.T) {
	searcher := &countingSearcher{}
	cases := []struct {
		name    string
		options []Option
	}{
		{name: "default"},
		{name: "location evaluation only", options: []Option{
			WithLocationEvaluation(locationapi.NewHandler(&countingEvaluator{}, slog.New(slog.DiscardHandler)))}},
		{name: "search only", options: []Option{
			WithGeographicNameSearch(locationapi.NewSearchHandler(searcher, searchlimit.New(), slog.New(slog.DiscardHandler)))}},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			var logs bytes.Buffer
			recorder := postResolution(searchServer(t, &logs, testCase.options...))

			if recorder.Code != http.StatusInternalServerError || recorder.Header().Get("Cache-Control") != "no-store" ||
				strings.TrimSpace(recorder.Body.String()) != `{"status":"error"}` {
				t.Fatalf("got %d %v %q, want the generic 500", recorder.Code, recorder.Header(), recorder.Body.String())
			}
			if !bytes.Contains(logs.Bytes(), []byte("strict handler failure")) || bytes.Contains(logs.Bytes(), []byte(sentinelResolutionID)) {
				t.Fatalf("expected the transport's failure log without the identifier, got %s", logs.String())
			}
		})
	}
	if searcher.calls.Load() != 0 {
		t.Fatalf("searches = %d, want no resolution to reach search", searcher.calls.Load())
	}
}

// Composed resolution answers through its own adapter alone, needing no
// forecast or search composition: the other optional operations fail closed
// and health keeps answering.
func TestWithGeographicNameResolutionComposesResolutionOnly(t *testing.T) {
	resolver := &countingResolver{}
	var logs bytes.Buffer
	handler := searchServer(t, &logs, withResolution(resolver))

	resolved := postResolution(handler)
	if resolved.Code != http.StatusOK || resolver.calls.Load() != 1 ||
		!strings.Contains(resolved.Body.String(), `"id":"`+sentinelResolutionID+`"`) {
		t.Fatalf("resolution: got %d %q after %d resolutions, want one delegated 200", resolved.Code, resolved.Body.String(), resolver.calls.Load())
	}

	evaluated := httptest.NewRecorder()
	handler.ServeHTTP(evaluated, httptest.NewRequest(http.MethodGet,
		"/api/v1/routes/6f1d2c1e-8a8c-4c47-9f61-5d1c8c2a6b10/evaluation", nil))
	refusals := map[string]*httptest.ResponseRecorder{
		"search": postSearch(handler), "location": postLocation(handler), "route evaluation": evaluated,
	}
	for name, recorder := range refusals {
		if recorder.Code != http.StatusInternalServerError {
			t.Errorf("%s: got %d, want the fail-closed generic 500", name, recorder.Code)
		}
	}
	if resolver.calls.Load() != 1 {
		t.Fatalf("resolutions = %d, want only the resolution request delegated", resolver.calls.Load())
	}

	health := httptest.NewRecorder()
	handler.ServeHTTP(health, httptest.NewRequest(http.MethodGet, "/api/v1/health/live", nil))
	if health.Code != http.StatusOK {
		t.Fatalf("health: got %d %q, want 200", health.Code, health.Body.String())
	}
}

// Search and resolution composed together, without any forecast composition,
// each reach only their own adapter.
func TestSearchAndResolutionCompositionsDispatchIndependently(t *testing.T) {
	searcher := &countingSearcher{}
	resolver := &countingResolver{}
	limit := searchlimit.New()
	var logs bytes.Buffer
	handler := searchServer(t, &logs,
		WithGeographicNameSearch(locationapi.NewSearchHandler(searcher, limit, slog.New(slog.DiscardHandler))),
		WithGeographicNameResolution(locationapi.NewResolutionHandler(resolver, limit)))

	if recorder := postSearch(handler); recorder.Code != http.StatusOK {
		t.Fatalf("search: got %d %q, want 200", recorder.Code, recorder.Body.String())
	}
	if searcher.calls.Load() != 1 || resolver.calls.Load() != 0 {
		t.Fatalf("after search: %d searches, %d resolutions; want 1, 0", searcher.calls.Load(), resolver.calls.Load())
	}

	if recorder := postResolution(handler); recorder.Code != http.StatusOK {
		t.Fatalf("resolution: got %d %q, want 200", recorder.Code, recorder.Body.String())
	}
	if searcher.calls.Load() != 1 || resolver.calls.Load() != 1 {
		t.Fatalf("after resolution: %d searches, %d resolutions; want 1, 1", searcher.calls.Load(), resolver.calls.Load())
	}
}
