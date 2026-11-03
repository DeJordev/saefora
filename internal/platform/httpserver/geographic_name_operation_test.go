package httpserver

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	api "github.com/DeJordev/saefora/internal/generated"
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

func TestGeographicNameSearchRefusesAContractViolationBeforeDispatch(t *testing.T) {
	var received []api.GeographicNameSearchRequest
	recorder := httptest.NewRecorder()
	mustNewServer(t, "", searchRecorder{received: &received}, silentLogger()).Handler.ServeHTTP(recorder,
		postLocation(geographicNameSearchPath, "application/json", `{"text":"`+sentinelSearchText+`","province":"lugo"}`))

	if len(received) != 0 {
		t.Fatalf("dispatched a refused request: %+v", received)
	}
	assertInvalidRequest(t, recorder)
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
