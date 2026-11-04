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

	api "github.com/DeJordev/saefora/internal/generated"
	"github.com/DeJordev/saefora/internal/hiking"
	"github.com/DeJordev/saefora/internal/locationexperience"
	locationapi "github.com/DeJordev/saefora/internal/locationexperience/publicapi"
	"github.com/DeJordev/saefora/internal/locationexperience/searchlimit"
)

// The existing transport test handlers answer the name resolution operation
// like their other operations.

// ResolveGeographicName answers a resolved population, so a request that
// reaches it is distinguishable from a refusal or an unmatched route.
func (healthyHandler) ResolveGeographicName(context.Context, api.ResolveGeographicNameRequestObject) (api.ResolveGeographicNameResponseObject, error) {
	var resolved api.ResolvedGeographicName
	err := resolved.FromResolvedPopulationGeographicName(api.ResolvedPopulationGeographicName{
		Source: api.ResolvedPopulationSource, Id: "1", Name: "Lugo",
		Kind:       api.PopulationGeographicNameKind{Code: api.Population},
		Coordinate: api.Coordinate{Latitude: 43.01, Longitude: -7.55},
	})
	if err != nil {
		return nil, err
	}
	return api.ResolveGeographicName200JSONResponse{
		Body:    resolved,
		Headers: api.ResolveGeographicName200ResponseHeaders{CacheControl: cacheControlNoStore},
	}, nil
}

func (strictFailureHandler) ResolveGeographicName(context.Context, api.ResolveGeographicNameRequestObject) (api.ResolveGeographicNameResponseObject, error) {
	return nil, errors.New("private strict handler failure")
}

func (invalidResponseHandler) ResolveGeographicName(context.Context, api.ResolveGeographicNameRequestObject) (api.ResolveGeographicNameResponseObject, error) {
	return nil, errors.New("private strict handler failure")
}

const geographicNameResolutionPath = "/api/v1/geographic-name-resolutions"

// sentinelResolutionID marks a selected identifier so tests can prove it never
// reaches a log.
const sentinelResolutionID = "0000123456"

// resolutionRecorder answers like healthyHandler and records every selection
// the generated dispatch decoded for it.
type resolutionRecorder struct {
	healthyHandler
	received *[]any
}

func (h resolutionRecorder) ResolveGeographicName(ctx context.Context, request api.ResolveGeographicNameRequestObject) (api.ResolveGeographicNameResponseObject, error) {
	selection, err := request.Body.ValueByDiscriminator()
	if err != nil {
		return nil, err
	}
	*h.received = append(*h.received, selection)
	return h.healthyHandler.ResolveGeographicName(ctx, request)
}

func TestGeographicNameResolutionIsDispatchedThroughTheGeneratedRouter(t *testing.T) {
	cases := map[string]struct {
		body string
		want any
	}{
		"population": {
			body: `{"source":"cartociudad_population","id":"pop:15.078_0-1"}`,
			want: api.PopulationGeographicNameSelection{Source: api.PopulationSelectionSource, Id: "pop:15.078_0-1"},
		},
		"NGBE keeping leading zeros": {
			body: `{"source":"ngbe","id":"` + sentinelResolutionID + `"}`,
			want: api.NGBEGeographicNameSelection{Source: api.NGBEGeographicNameSelectionSourceNgbe, Id: sentinelResolutionID},
		},
	}
	for name, testCase := range cases {
		t.Run(name, func(t *testing.T) {
			var received []any
			recorder := httptest.NewRecorder()
			mustNewServer(t, "", resolutionRecorder{received: &received}, silentLogger()).Handler.ServeHTTP(recorder,
				postLocation(geographicNameResolutionPath, "application/json", testCase.body))

			if len(received) != 1 || received[0] != testCase.want {
				t.Fatalf("expected the decoded selection %+v once, got %+v", testCase.want, received)
			}
			if recorder.Code != http.StatusOK || recorder.Header().Get("Cache-Control") != cacheControlNoStore ||
				!strings.Contains(recorder.Body.String(), `"coordinate":{"latitude":43.01,"longitude":-7.55}`) {
				t.Fatalf("expected the handler's 200, got %d %v %q", recorder.Code, recorder.Header(), recorder.Body.String())
			}
		})
	}
}

func TestGeographicNameResolutionRefusesSchemaViolationsBeforeDispatch(t *testing.T) {
	cases := map[string]string{
		"missing body":   ``,
		"null body":      `null`,
		"unknown source": `{"source":"cartociudad_address","id":"` + sentinelResolutionID + `"}`,
		"unknown field":  `{"source":"ngbe","id":"` + sentinelResolutionID + `","name":"Sentinela"}`,
		"NGBE id shape":  `{"source":"ngbe","id":"Sentinela"}`,
		"population id":  `{"source":"cartociudad_population","id":"Sentinela 1"}`,
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			var logs bytes.Buffer
			var received []any
			recorder := httptest.NewRecorder()
			mustNewServer(t, "", resolutionRecorder{received: &received}, slog.New(slog.NewJSONHandler(&logs, nil))).Handler.ServeHTTP(
				recorder, postLocation(geographicNameResolutionPath, "application/json", body))

			if len(received) != 0 {
				t.Fatalf("dispatched a refused request: %+v", received)
			}
			assertInvalidRequest(t, recorder)
			if strings.Contains(logs.String(), "Sentinela") || strings.Contains(logs.String(), sentinelResolutionID) {
				t.Fatalf("refusal log discloses the selection: %s", logs.String())
			}
		})
	}
}

func TestGeographicNameResolutionFailureAnswersTheGenericErrorWithoutDetail(t *testing.T) {
	var logs bytes.Buffer
	recorder := httptest.NewRecorder()
	mustNewServer(t, "", strictFailureHandler{}, slog.New(slog.NewJSONHandler(&logs, nil))).Handler.ServeHTTP(recorder,
		postLocation(geographicNameResolutionPath, "application/json", `{"source":"ngbe","id":"`+sentinelResolutionID+`"}`))

	assertGenericError(t, recorder)
	if strings.Count(logs.String(), "strict handler failure") != 1 ||
		strings.Contains(logs.String(), "private") || strings.Contains(logs.String(), sentinelResolutionID) {
		t.Fatalf("expected one generic failure log, got %s", logs.String())
	}
}

func TestGeographicNameResolutionRefusesRawBodiesAndQueriesBeforeDispatch(t *testing.T) {
	valid := resolutionBody(0)
	cases := []struct {
		name, query, contentType, body string
	}{
		{name: "malformed JSON", contentType: "application/json", body: `{"source":"ngbe","id":"` + sentinelResolutionID},
		{name: "array body", contentType: "application/json", body: `[` + valid + `]`},
		{name: "text body", contentType: "text/plain", body: valid},
		{name: "raw invalid UTF-8 in the identifier", contentType: "application/json", body: `{"source":"cartociudad_population","id":"Sentinela` + "\xff" + `"}`},
		{name: "raw invalid UTF-8 after the value", contentType: "application/json", body: valid + "\xff"},
		{name: "trailing garbage", contentType: "application/json", body: valid + ` x`},
		{name: "trailing second value", contentType: "application/json", body: valid + `{}`},
		{name: "trailing malformed value", contentType: "application/json", body: valid + `{"`},
		{name: "declared-looking query", query: "?id=" + sentinelResolutionID, contentType: "application/json", body: valid},
		{name: "undeclared query", query: "?unknown=1", contentType: "application/json", body: valid},
		{name: "valueless query", query: "?id", contentType: "application/json", body: valid},
		{name: "empty-valued query", query: "?id=", contentType: "application/json", body: valid},
		{name: "repeated query", query: "?a=1&a=1", contentType: "application/json", body: valid},
		{name: "separator-only query", query: "?&", contentType: "application/json", body: valid},
		{name: "malformed query", query: "?%zz", contentType: "application/json", body: valid},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			var logs bytes.Buffer
			var received []any
			recorder := httptest.NewRecorder()
			mustNewServer(t, "", resolutionRecorder{received: &received}, slog.New(slog.NewJSONHandler(&logs, nil))).Handler.ServeHTTP(
				recorder, postLocation(geographicNameResolutionPath+testCase.query, testCase.contentType, testCase.body))

			if len(received) != 0 {
				t.Fatalf("dispatched a refused request: %+v", received)
			}
			assertInvalidRequest(t, recorder)
			if strings.Count(logs.String(), "contract request validation failed") != 1 || strings.Count(logs.String(), "\n") != 1 ||
				strings.Contains(logs.String(), "Sentinela") || strings.Contains(logs.String(), sentinelResolutionID) {
				t.Fatalf("expected one generic refusal log without the selection, got %s", logs.String())
			}
		})
	}
}

func TestGeographicNameResolutionAcceptsAnEmptyQuery(t *testing.T) {
	var received []any
	mustNewServer(t, "", resolutionRecorder{received: &received}, silentLogger()).Handler.ServeHTTP(httptest.NewRecorder(),
		postLocation(geographicNameResolutionPath+"?", "application/json", resolutionBody(0)))
	if len(received) != 1 {
		t.Fatalf("expected an empty query to reach the operation, got %d dispatches", len(received))
	}
}

// resolutionSource is a controlled resolver: it counts its calls, runs during
// while resolving, and echoes the selection unless err is set.
type resolutionSource struct {
	err    error
	during func()
	calls  atomic.Int32
}

func (s *resolutionSource) Resolve(_ context.Context, selection locationexperience.GeographicNameSelection) (locationexperience.GeographicNameResolution, error) {
	s.calls.Add(1)
	if s.during != nil {
		s.during()
	}
	if s.err != nil {
		return locationexperience.GeographicNameResolution{}, s.err
	}
	return locationexperience.GeographicNameResolution{Source: selection.Source, ID: selection.ID, Name: "Sentinela", NGBECode: "2.1.8",
		Coordinate: hiking.Coordinate{Latitude: 43.01, Longitude: -7.55}}, nil
}

// composedResolution serves the operation through the real adapter; after, when
// set, runs once the adapter has answered, the moment a caller may still leave
// before the response is handed off.
type composedResolution struct {
	healthyHandler
	resolution locationapi.ResolutionHandler
	after      func()
}

func (h composedResolution) ResolveGeographicName(ctx context.Context, request api.ResolveGeographicNameRequestObject) (api.ResolveGeographicNameResponseObject, error) {
	response, err := h.resolution.ResolveGeographicName(ctx, request)
	if h.after != nil {
		h.after()
	}
	return response, err
}

// resolutionBody is a valid NGBE selection carrying the sentinel identifier,
// padded with trailing whitespace to size bytes when size is larger.
func resolutionBody(size int) string {
	body := `{"source":"ngbe","id":"` + sentinelResolutionID + `"}`
	return body + strings.Repeat(" ", max(0, size-len(body)))
}

func TestComposedGeographicNameResolutionHonoursTheBodyBoundAndReplaysValidBodies(t *testing.T) {
	cases := []struct {
		name      string
		body      io.Reader
		announced int64
		resolved  bool
	}{
		{name: "1024 bytes", body: strings.NewReader(resolutionBody(maxRequestBodyBytes)), resolved: true},
		{name: "1024 streamed bytes", body: streamed(resolutionBody(maxRequestBodyBytes)), resolved: true},
		{name: "1025 bytes", body: strings.NewReader(resolutionBody(maxRequestBodyBytes + 1))},
		{name: "1025 streamed bytes", body: streamed(resolutionBody(maxRequestBodyBytes + 1))},
		{name: "1025 bytes announced as 16", body: strings.NewReader(resolutionBody(maxRequestBodyBytes + 1)), announced: 16},
		{name: "endless body", body: &countingReader{}},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			source := &resolutionSource{}
			request := newJSONRequest(geographicNameResolutionPath, testCase.body)
			if testCase.announced != 0 {
				request.ContentLength = testCase.announced
			}
			recorder := httptest.NewRecorder()
			handler := composedResolution{resolution: locationapi.NewResolutionHandler(source, searchlimit.New())}
			mustNewServer(t, "", handler, silentLogger()).Handler.ServeHTTP(recorder, request)

			if !testCase.resolved {
				assertInvalidRequest(t, recorder)
				endless, isEndless := testCase.body.(*countingReader)
				if source.calls.Load() != 0 || isEndless && endless.read > maxRequestBodyBytes+1 {
					t.Fatalf("resolved a refused request %d times, or read past the bound", source.calls.Load())
				}
				return
			}
			if source.calls.Load() != 1 || recorder.Code != http.StatusOK || !strings.Contains(recorder.Body.String(), `"id":"`+sentinelResolutionID+`"`) {
				t.Fatalf("expected the unchanged selection resolved once, got %d after %d: %q", recorder.Code, source.calls.Load(), recorder.Body.String())
			}
		})
	}
}

// lateResolutionOutcome is an adapter answer a caller may outlast.
type lateResolutionOutcome struct {
	err   error
	limit searchlimit.Limit
}

// lateResolutionOutcomes must each yield to the caller's cancellation or
// deadline at response handoff.
func lateResolutionOutcomes() map[string]lateResolutionOutcome {
	return map[string]lateResolutionOutcome{
		"result":      {limit: searchlimit.New()},
		"absent":      {err: locationexperience.ErrResultUnavailable, limit: searchlimit.New()},
		"unavailable": {err: locationexperience.ErrResolutionUnavailable, limit: searchlimit.New()},
		"busy":        {limit: searchlimit.Limit{}},
		"defect":      {err: errors.New("private defect " + sentinelResolutionID), limit: searchlimit.New()},
	}
}

func TestComposedGeographicNameResolutionWritesNothingForACallerWhoCancelled(t *testing.T) {
	for name, outcome := range lateResolutionOutcomes() {
		t.Run(name, func(t *testing.T) {
			var logs bytes.Buffer
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			handler := composedResolution{resolution: locationapi.NewResolutionHandler(&resolutionSource{err: outcome.err}, outcome.limit), after: cancel}
			mustNewServer(t, "", handler, slog.New(slog.NewJSONHandler(&logs, nil))).Handler.ServeHTTP(untouchedWriter{t},
				postLocation(geographicNameResolutionPath, "application/json", resolutionBody(0)).WithContext(ctx))

			if strings.Count(logs.String(), "\n") > 1 || strings.Contains(logs.String(), "private") || strings.Contains(logs.String(), sentinelResolutionID) {
				t.Fatalf("expected at most one safe log, got %s", logs.String())
			}
		})
	}
}

func TestComposedGeographicNameResolutionLogsNothingWhenTheCallerLeavesDuringIt(t *testing.T) {
	var logs bytes.Buffer
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	source := &resolutionSource{during: cancel}
	handler := composedResolution{resolution: locationapi.NewResolutionHandler(source, searchlimit.New())}
	mustNewServer(t, "", handler, slog.New(slog.NewJSONHandler(&logs, nil))).Handler.ServeHTTP(untouchedWriter{t},
		postLocation(geographicNameResolutionPath, "application/json", resolutionBody(0)).WithContext(ctx))

	if source.calls.Load() != 1 || logs.Len() != 0 {
		t.Fatalf("expected one resolution and no log, got %d and %s", source.calls.Load(), logs.String())
	}
}

func TestGeographicNameResolutionDeadlineAtHandoffUsesTheGenericError(t *testing.T) {
	for name, outcome := range lateResolutionOutcomes() {
		t.Run(name, func(t *testing.T) {
			var logs bytes.Buffer
			ctx := &handoffDeadline{Context: context.Background(), done: make(chan struct{})}
			handler := composedResolution{resolution: locationapi.NewResolutionHandler(&resolutionSource{err: outcome.err}, outcome.limit), after: func() {
				ctx.expired = true
				close(ctx.done)
			}}
			recorder := httptest.NewRecorder()
			mustNewServer(t, "", handler, slog.New(slog.NewJSONHandler(&logs, nil))).Handler.ServeHTTP(recorder,
				postLocation(geographicNameResolutionPath, "application/json", resolutionBody(0)).WithContext(ctx))

			assertGenericError(t, recorder)
			if strings.Count(logs.String(), "strict handler failure") != 1 ||
				strings.Contains(logs.String(), "private") || strings.Contains(logs.String(), sentinelResolutionID) {
				t.Fatalf("expected one safe transport error, got %s", logs.String())
			}
		})
	}
}
