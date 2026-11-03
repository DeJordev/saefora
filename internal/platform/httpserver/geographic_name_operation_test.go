package httpserver

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	api "github.com/DeJordev/saefora/internal/generated"
	"github.com/DeJordev/saefora/internal/locationexperience"
	locationapi "github.com/DeJordev/saefora/internal/locationexperience/publicapi"
	"github.com/DeJordev/saefora/internal/locationexperience/searchlimit"
)

// The existing transport test handlers answer the name search operation like
// their other operations.

// SearchGeographicNames answers an empty, possibly incomplete result, so a
// request that reaches it is distinguishable from a refusal or an unmatched
// route.
func (healthyHandler) SearchGeographicNames(context.Context, api.SearchGeographicNamesRequestObject) (api.SearchGeographicNamesResponseObject, error) {
	return api.SearchGeographicNames200JSONResponse{
		Body:    api.GeographicNameSearchResponse{Results: []api.GeographicNameCandidate{}, MayBeIncomplete: true},
		Headers: api.SearchGeographicNames200ResponseHeaders{CacheControl: cacheControlNoStore},
	}, nil
}

func (strictFailureHandler) SearchGeographicNames(context.Context, api.SearchGeographicNamesRequestObject) (api.SearchGeographicNamesResponseObject, error) {
	return nil, errors.New("private strict handler failure")
}

func (invalidResponseHandler) SearchGeographicNames(context.Context, api.SearchGeographicNamesRequestObject) (api.SearchGeographicNamesResponseObject, error) {
	return nil, errors.New("private strict handler failure")
}

const geographicNameSearchPath = "/api/v1/geographic-name-searches"

// sentinelSearchText marks submitted search text so tests can prove it never
// reaches a log.
const sentinelSearchText = "Sentinela Martiño"

// searchRecorder answers like healthyHandler and records every request body
// the generated dispatch decoded for it.
type searchRecorder struct {
	healthyHandler
	received *[]api.GeographicNameSearchRequest
}

func (h searchRecorder) SearchGeographicNames(ctx context.Context, request api.SearchGeographicNamesRequestObject) (api.SearchGeographicNamesResponseObject, error) {
	*h.received = append(*h.received, *request.Body)
	return h.healthyHandler.SearchGeographicNames(ctx, request)
}

func TestGeographicNameSearchIsDispatchedThroughTheGeneratedRouter(t *testing.T) {
	var received []api.GeographicNameSearchRequest
	recorder := httptest.NewRecorder()
	mustNewServer(t, "", searchRecorder{received: &received}, silentLogger()).Handler.ServeHTTP(recorder,
		postLocation(geographicNameSearchPath, "application/json", `{"text":"  `+sentinelSearchText+` "}`))

	want := api.GeographicNameSearchRequest{Text: "  " + sentinelSearchText + " "}
	if len(received) != 1 || received[0] != want {
		t.Fatalf("expected the untrimmed decoded request %+v once, got %+v", want, received)
	}
	if recorder.Code != http.StatusOK || recorder.Header().Get("Cache-Control") != cacheControlNoStore ||
		strings.TrimSpace(recorder.Body.String()) != `{"mayBeIncomplete":true,"results":[]}` {
		t.Fatalf("expected the handler's 200, got %d %v %q", recorder.Code, recorder.Header(), recorder.Body.String())
	}
}

func TestGeographicNameSearchRefusesInvalidRequestsBeforeDispatch(t *testing.T) {
	valid := `{"text":"` + sentinelSearchText + `"}`
	cases := []struct {
		name, query, contentType, body string
	}{
		{name: "missing body", contentType: "application/json"},
		{name: "malformed JSON", contentType: "application/json", body: `{"text":"` + sentinelSearchText},
		{name: "array body", contentType: "application/json", body: `[` + valid + `]`},
		{name: "text body", contentType: "text/plain", body: valid},
		{name: "unknown field", contentType: "application/json", body: `{"text":"` + sentinelSearchText + `","province":"lugo"}`},
		{name: "missing text", contentType: "application/json", body: `{}`},
		{name: "null text", contentType: "application/json", body: `{"text":null}`},
		{name: "numeric text", contentType: "application/json", body: `{"text":42}`},
		{name: "raw invalid UTF-8 in the text", contentType: "application/json", body: `{"text":"Sentinela` + "\xff" + `Martiño"}`},
		{name: "raw invalid UTF-8 after the value", contentType: "application/json", body: valid + "\xff"},
		{name: "trailing garbage", contentType: "application/json", body: valid + ` x`},
		{name: "trailing second value", contentType: "application/json", body: valid + `{}`},
		{name: "trailing malformed value", contentType: "application/json", body: valid + `{"`},
		{name: "declared-looking query", query: "?text=Sentinela%20Marti%C3%B1o", contentType: "application/json", body: valid},
		{name: "undeclared query", query: "?unknown=1", contentType: "application/json", body: valid},
		{name: "valueless query", query: "?text", contentType: "application/json", body: valid},
		{name: "empty-valued query", query: "?text=", contentType: "application/json", body: valid},
		{name: "repeated query", query: "?a=1&a=1", contentType: "application/json", body: valid},
		{name: "separator-only query", query: "?&", contentType: "application/json", body: valid},
		{name: "malformed query", query: "?%zz", contentType: "application/json", body: valid},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			var logs bytes.Buffer
			var received []api.GeographicNameSearchRequest
			recorder := httptest.NewRecorder()
			mustNewServer(t, "", searchRecorder{received: &received}, slog.New(slog.NewJSONHandler(&logs, nil))).Handler.ServeHTTP(
				recorder, postLocation(geographicNameSearchPath+testCase.query, testCase.contentType, testCase.body))

			if len(received) != 0 {
				t.Fatalf("dispatched a refused request: %+v", received)
			}
			assertInvalidRequest(t, recorder)
			if strings.Count(logs.String(), "contract request validation failed") != 1 || strings.Count(logs.String(), "\n") != 1 ||
				strings.Contains(logs.String(), "Sentinela") {
				t.Fatalf("expected one generic refusal log without the text, got %s", logs.String())
			}
		})
	}
}

func TestGeographicNameSearchAcceptsAnEmptyQuery(t *testing.T) {
	var received []api.GeographicNameSearchRequest
	mustNewServer(t, "", searchRecorder{received: &received}, silentLogger()).Handler.ServeHTTP(httptest.NewRecorder(),
		postLocation(geographicNameSearchPath+"?", "application/json", `{"text":"`+sentinelSearchText+`"}`))
	if len(received) != 1 {
		t.Fatalf("expected an empty query to reach the operation, got %d dispatches", len(received))
	}
}

// The raw-body check belongs to the search operation alone: another documented
// body keeps the decoder's existing treatment of the same bytes.
func TestWellFormedBodyCheckIsScopedToGeographicNameSearch(t *testing.T) {
	served := false
	newBodyContractValidator(t, silentLogger()).middleware(recordingHandler(&served)).ServeHTTP(httptest.NewRecorder(),
		newJSONRequest(bodyPath, strings.NewReader(`{"padding":"x`+"\xff"+`"} `)))
	if !served {
		t.Fatal("expected another operation to keep its existing body validation")
	}
}

func TestGeographicNameSearchFailureAnswersTheGenericErrorWithoutDetail(t *testing.T) {
	var logs bytes.Buffer
	recorder := httptest.NewRecorder()
	mustNewServer(t, "", strictFailureHandler{}, slog.New(slog.NewJSONHandler(&logs, nil))).Handler.ServeHTTP(recorder,
		postLocation(geographicNameSearchPath, "application/json", `{"text":"`+sentinelSearchText+`"}`))

	assertGenericError(t, recorder)
	if strings.Count(logs.String(), "strict handler failure") != 1 ||
		strings.Contains(logs.String(), "private") || strings.Contains(logs.String(), sentinelSearchText) {
		t.Fatalf("expected one generic failure log, got %s", logs.String())
	}
}

// searchSource is a controlled search source: it answers every search
// through answer and counts them, so no test passes on a request the composed
// operation never saw.
type searchSource struct {
	answer func(context.Context, locationexperience.SearchText) (locationexperience.GeographicNameSearchResult, error)
	calls  atomic.Int32
}

func (s *searchSource) Search(ctx context.Context, text locationexperience.SearchText) (locationexperience.GeographicNameSearchResult, error) {
	s.calls.Add(1)
	return s.answer(ctx, text)
}

func searchAnswering(err error) *searchSource {
	return &searchSource{answer: func(context.Context, locationexperience.SearchText) (locationexperience.GeographicNameSearchResult, error) {
		return locationexperience.GeographicNameSearchResult{Diagnostics: locationexperience.SearchDiagnostics{Lookups: 1}}, err
	}}
}

// composedSearch serves the operation through location-experience's real
// search adapter; after, when set, runs once the adapter has answered, the
// moment a caller may still leave before the response is handed off.
type composedSearch struct {
	healthyHandler
	search locationapi.SearchHandler
	after  func()
}

func (h composedSearch) SearchGeographicNames(ctx context.Context, request api.SearchGeographicNamesRequestObject) (api.SearchGeographicNamesResponseObject, error) {
	response, err := h.search.SearchGeographicNames(ctx, request)
	if h.after != nil {
		h.after()
	}
	return response, err
}

func composedSearchOf(source *searchSource, limit searchlimit.Limit, logger *slog.Logger, after func()) composedSearch {
	return composedSearch{search: locationapi.NewSearchHandler(source, limit, logger), after: after}
}

// searchBody is a valid request carrying the sentinel text, padded with
// trailing whitespace to size bytes when size is larger.
func searchBody(size int) string {
	body := `{"text":"` + sentinelSearchText + `"}`
	return body + strings.Repeat(" ", max(0, size-len(body)))
}

func TestComposedGeographicNameSearchHonoursTheBodyBound(t *testing.T) {
	understated := strings.NewReader(searchBody(maxRequestBodyBytes + 1))
	cases := []struct {
		name      string
		body      io.Reader
		announced int64
		searched  bool
	}{
		{name: "1024 bytes", body: strings.NewReader(searchBody(maxRequestBodyBytes)), searched: true},
		{name: "1024 streamed bytes", body: streamed(searchBody(maxRequestBodyBytes)), searched: true},
		{name: "1025 bytes", body: strings.NewReader(searchBody(maxRequestBodyBytes + 1))},
		{name: "1025 streamed bytes", body: streamed(searchBody(maxRequestBodyBytes + 1))},
		{name: "1025 bytes announced as 16", body: understated, announced: 16},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			var logs bytes.Buffer
			source := searchAnswering(nil)
			request := newJSONRequest(geographicNameSearchPath, testCase.body)
			if testCase.announced != 0 {
				request.ContentLength = testCase.announced
			}
			recorder := httptest.NewRecorder()
			mustNewServer(t, "", composedSearchOf(source, searchlimit.New(), silentLogger(), nil),
				slog.New(slog.NewJSONHandler(&logs, nil))).Handler.ServeHTTP(recorder, request)

			if testCase.searched {
				if source.calls.Load() != 1 || recorder.Code != http.StatusOK {
					t.Fatalf("expected one search answered 200, got %d after %d", recorder.Code, source.calls.Load())
				}
				return
			}
			if source.calls.Load() != 0 {
				t.Fatalf("searched a refused request %d times", source.calls.Load())
			}
			assertInvalidRequest(t, recorder)
			if strings.Contains(logs.String(), "Sentinela") {
				t.Fatalf("refusal log discloses the text: %s", logs.String())
			}
		})
	}
}

func TestComposedGeographicNameSearchReadsAnEndlessBodyOnlyUpToTheBound(t *testing.T) {
	source := searchAnswering(nil)
	body := &countingReader{}
	recorder := httptest.NewRecorder()
	mustNewServer(t, "", composedSearchOf(source, searchlimit.New(), silentLogger(), nil), silentLogger()).Handler.ServeHTTP(
		recorder, newJSONRequest(geographicNameSearchPath, body))

	assertInvalidRequest(t, recorder)
	if source.calls.Load() != 0 || body.read > maxRequestBodyBytes+1 {
		t.Fatalf("expected no search and at most %d bytes read, got %d searches and %d bytes",
			maxRequestBodyBytes+1, source.calls.Load(), body.read)
	}
}

func TestComposedGeographicNameSearchRefusesBadTextSafely(t *testing.T) {
	cases := map[string]string{
		"one code point":    `{"text":" ñ "}`,
		"blank":             `{"text":"   "}`,
		"101 code points":   `{"text":"` + strings.Repeat("ñ", 101) + `"}`,
		"control character": `{"text":"Sentinela\u0007Martiño"}`,
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			var logs bytes.Buffer
			logger := slog.New(slog.NewJSONHandler(&logs, nil))
			source := searchAnswering(nil)
			recorder := httptest.NewRecorder()
			mustNewServer(t, "", composedSearchOf(source, searchlimit.New(), logger, nil), logger).Handler.ServeHTTP(
				recorder, postLocation(geographicNameSearchPath, "application/json", body))

			if source.calls.Load() != 0 {
				t.Fatalf("searched invalid text %d times", source.calls.Load())
			}
			assertInvalidRequest(t, recorder)
			if logs.Len() != 0 {
				t.Fatalf("expected the adapter's refusal to log nothing, got %s", logs.String())
			}
		})
	}
}

func TestComposedGeographicNameSearchWritesNothingForACallerWhoCancelled(t *testing.T) {
	cases := map[string]struct {
		err      error
		limit    searchlimit.Limit
		during   bool
		searches int32
	}{
		"after a completed result":      {limit: searchlimit.New(), searches: 1},
		"after a completed unavailable": {err: locationexperience.ErrSearchUnavailable, limit: searchlimit.New(), searches: 1},
		"after a completed defect":      {err: errors.New("private defect " + sentinelSearchText), limit: searchlimit.New(), searches: 1},
		"after a busy refusal":          {limit: searchlimit.Limit{}},
		"during a search succeeding":    {limit: searchlimit.New(), during: true, searches: 1},
		"during a search failing":       {err: locationexperience.ErrSearchUnavailable, limit: searchlimit.New(), during: true, searches: 1},
	}
	for name, testCase := range cases {
		t.Run(name, func(t *testing.T) {
			var logs bytes.Buffer
			logger := slog.New(slog.NewJSONHandler(&logs, nil))
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			source := searchAnswering(testCase.err)
			after := cancel
			if testCase.during {
				answer := source.answer
				source.answer = func(ctx context.Context, text locationexperience.SearchText) (locationexperience.GeographicNameSearchResult, error) {
					cancel()
					return answer(ctx, text)
				}
				after = nil
			}
			mustNewServer(t, "", composedSearchOf(source, testCase.limit, logger, after), logger).Handler.ServeHTTP(untouchedWriter{t},
				postLocation(geographicNameSearchPath, "application/json", searchBody(0)).WithContext(ctx))

			if source.calls.Load() != testCase.searches {
				t.Fatalf("expected %d searches, got %d", testCase.searches, source.calls.Load())
			}
			if testCase.during && logs.Len() != 0 {
				t.Fatalf("expected no log for a caller who left during the search, got %s", logs.String())
			}
			if strings.Count(logs.String(), "\n") > 1 || strings.Contains(logs.String(), "Sentinela") || strings.Contains(logs.String(), "private") {
				t.Fatalf("expected at most one safe log, got %s", logs.String())
			}
		})
	}
}

func TestComposedGeographicNameSearchAnswersTheCallerDeadlineWithTheGenericError(t *testing.T) {
	var logs bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logs, nil))
	ctx, cancel := context.WithDeadline(context.Background(), time.Unix(0, 0))
	defer cancel()
	source := searchAnswering(nil)
	recorder := httptest.NewRecorder()
	mustNewServer(t, "", composedSearchOf(source, searchlimit.New(), logger, nil), logger).Handler.ServeHTTP(recorder,
		postLocation(geographicNameSearchPath, "application/json", searchBody(0)).WithContext(ctx))

	assertGenericError(t, recorder)
	if source.calls.Load() != 0 || strings.Count(logs.String(), "\n") != 1 || strings.Count(logs.String(), "strict handler failure") != 1 ||
		strings.Contains(logs.String(), "Sentinela") {
		t.Fatalf("expected no search and one safe transport failure log, got %d searches and %s", source.calls.Load(), logs.String())
	}
}

func TestGeographicNameSearchDeadlineAtHandoffUsesTheGenericError(t *testing.T) {
	cases := map[string]struct {
		err   error
		limit searchlimit.Limit
	}{
		"result":      {limit: searchlimit.New()},
		"unavailable": {err: locationexperience.ErrSearchUnavailable, limit: searchlimit.New()},
		"busy":        {limit: searchlimit.Limit{}},
		"defect":      {err: errors.New("private defect " + sentinelSearchText), limit: searchlimit.New()},
	}
	for name, testCase := range cases {
		t.Run(name, func(t *testing.T) {
			var logs bytes.Buffer
			logger := slog.New(slog.NewJSONHandler(&logs, nil))
			ctx := &handoffDeadline{Context: context.Background(), done: make(chan struct{})}
			handler := composedSearchOf(searchAnswering(testCase.err), testCase.limit, logger, func() {
				ctx.expired = true
				close(ctx.done)
			})
			recorder := httptest.NewRecorder()
			mustNewServer(t, "", handler, logger).Handler.ServeHTTP(recorder,
				postLocation(geographicNameSearchPath, "application/json", searchBody(0)).WithContext(ctx))

			assertGenericError(t, recorder)
			if strings.Count(logs.String(), "strict handler failure") != 1 ||
				strings.Contains(logs.String(), "private") || strings.Contains(logs.String(), "Sentinela") {
				t.Fatalf("expected one safe transport error, got %s", logs.String())
			}
		})
	}
}
