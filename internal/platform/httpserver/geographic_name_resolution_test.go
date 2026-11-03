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
