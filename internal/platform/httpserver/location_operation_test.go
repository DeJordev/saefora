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
	"testing"

	"github.com/getkin/kin-openapi/openapi3filter"

	api "github.com/DeJordev/saefora/internal/generated"
)

// The existing transport test handlers answer the location evaluation
// operation like their other operations.

// EvaluateLocation answers the documented 422, so a request that reaches it is
// distinguishable from one the transport refused or the router did not match.
func (healthyHandler) EvaluateLocation(context.Context, api.EvaluateLocationRequestObject) (api.EvaluateLocationResponseObject, error) {
	return api.EvaluateLocation422JSONResponse{
		Body:    api.LocationApiError{Code: api.LocationApiErrorCodeOutsideGalicia},
		Headers: api.EvaluateLocation422ResponseHeaders{CacheControl: cacheControlNoStore},
	}, nil
}

func (strictFailureHandler) EvaluateLocation(context.Context, api.EvaluateLocationRequestObject) (api.EvaluateLocationResponseObject, error) {
	return nil, errors.New("private strict handler failure")
}

func (invalidResponseHandler) EvaluateLocation(context.Context, api.EvaluateLocationRequestObject) (api.EvaluateLocationResponseObject, error) {
	return nil, errors.New("private strict handler failure")
}

const locationPath = "/api/v1/location-evaluations"

// sentinelLatitude marks a submitted coordinate so tests can prove it never
// reaches a log.
const sentinelLatitude = "42.8806137"

// locationRecorder answers like healthyHandler and records every request body
// the generated dispatch decoded for it.
type locationRecorder struct {
	healthyHandler
	received *[]api.LocationEvaluationRequest
}

func (h locationRecorder) EvaluateLocation(ctx context.Context, request api.EvaluateLocationRequestObject) (api.EvaluateLocationResponseObject, error) {
	*h.received = append(*h.received, *request.Body)
	return h.healthyHandler.EvaluateLocation(ctx, request)
}

func postLocation(target, contentType, body string) *http.Request {
	request := httptest.NewRequest(http.MethodPost, target, strings.NewReader(body))
	if contentType != "" {
		request.Header.Set("Content-Type", contentType)
	}
	return request
}

func TestLocationEvaluationIsDispatchedThroughTheGeneratedRouter(t *testing.T) {
	var received []api.LocationEvaluationRequest
	recorder := httptest.NewRecorder()
	mustNewServer(t, "", locationRecorder{received: &received}, silentLogger()).Handler.ServeHTTP(recorder,
		postLocation(locationPath, "application/json", `{"latitude":42.8806,"longitude":-8.5457,"durationHours":4}`))

	want := api.LocationEvaluationRequest{Latitude: 42.8806, Longitude: -8.5457, DurationHours: api.LocationDurationHours4}
	if len(received) != 1 || received[0] != want {
		t.Fatalf("expected the decoded request %+v once, got %+v", want, received)
	}
	if recorder.Code != http.StatusUnprocessableEntity || recorder.Header().Get("Cache-Control") != cacheControlNoStore ||
		strings.TrimSpace(recorder.Body.String()) != `{"code":"outside_galicia"}` {
		t.Fatalf("expected the handler's 422, got %d %v %q", recorder.Code, recorder.Header(), recorder.Body.String())
	}
}

func TestLocationEvaluationRefusesInvalidRequestsBeforeDispatch(t *testing.T) {
	valid := `{"latitude":` + sentinelLatitude + `,"longitude":-8.5457,"durationHours":2}`
	cases := []struct {
		name, target, contentType, body string
	}{
		{name: "missing body", target: locationPath, contentType: "application/json"},
		{name: "malformed JSON", target: locationPath, contentType: "application/json", body: `{"latitude":` + sentinelLatitude},
		{name: "array body", target: locationPath, contentType: "application/json", body: `[` + valid + `]`},
		{name: "text body", target: locationPath, contentType: "text/plain", body: valid},
		{name: "unknown field", target: locationPath, contentType: "application/json",
			body: `{"latitude":` + sentinelLatitude + `,"longitude":-8.5457,"durationHours":2,"name":"Santiago"}`},
		{name: "missing latitude", target: locationPath, contentType: "application/json", body: `{"longitude":-8.5457,"durationHours":2}`},
		{name: "missing longitude", target: locationPath, contentType: "application/json", body: `{"latitude":` + sentinelLatitude + `,"durationHours":2}`},
		{name: "missing duration", target: locationPath, contentType: "application/json", body: `{"latitude":` + sentinelLatitude + `,"longitude":-8.5457}`},
		{name: "null latitude", target: locationPath, contentType: "application/json", body: `{"latitude":null,"longitude":-8.5457,"durationHours":2}`},
		{name: "string latitude", target: locationPath, contentType: "application/json", body: `{"latitude":"42.88","longitude":-8.5457,"durationHours":2}`},
		{name: "latitude above range", target: locationPath, contentType: "application/json", body: `{"latitude":90.0001,"longitude":-8.5457,"durationHours":2}`},
		{name: "latitude below range", target: locationPath, contentType: "application/json", body: `{"latitude":-90.0001,"longitude":-8.5457,"durationHours":2}`},
		{name: "longitude above range", target: locationPath, contentType: "application/json", body: `{"latitude":` + sentinelLatitude + `,"longitude":180.0001,"durationHours":2}`},
		{name: "longitude below range", target: locationPath, contentType: "application/json", body: `{"latitude":` + sentinelLatitude + `,"longitude":-180.0001,"durationHours":2}`},
		{name: "unlisted duration", target: locationPath, contentType: "application/json", body: `{"latitude":` + sentinelLatitude + `,"longitude":-8.5457,"durationHours":3}`},
		{name: "fractional duration", target: locationPath, contentType: "application/json", body: `{"latitude":` + sentinelLatitude + `,"longitude":-8.5457,"durationHours":2.5}`},
		{name: "string duration", target: locationPath, contentType: "application/json", body: `{"latitude":` + sentinelLatitude + `,"longitude":-8.5457,"durationHours":"2"}`},
		{name: "declared-looking query", target: locationPath + "?latitude=" + sentinelLatitude, contentType: "application/json", body: valid},
		{name: "undeclared query", target: locationPath + "?unknown=1", contentType: "application/json", body: valid},
		{name: "valueless query", target: locationPath + "?durationHours", contentType: "application/json", body: valid},
		{name: "malformed query", target: locationPath + "?%zz", contentType: "application/json", body: valid},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			var logs bytes.Buffer
			var received []api.LocationEvaluationRequest
			recorder := httptest.NewRecorder()
			mustNewServer(t, "", locationRecorder{received: &received}, slog.New(slog.NewJSONHandler(&logs, nil))).Handler.ServeHTTP(
				recorder, postLocation(testCase.target, testCase.contentType, testCase.body))

			if len(received) != 0 {
				t.Fatalf("dispatched a refused request: %+v", received)
			}
			assertInvalidRequest(t, recorder)
			if strings.Count(logs.String(), "contract request validation failed") != 1 || strings.Contains(logs.String(), sentinelLatitude) {
				t.Fatalf("expected one generic refusal log without the coordinate, got %s", logs.String())
			}
		})
	}
}

func TestLocationEvaluationAcceptsAnEmptyQuery(t *testing.T) {
	var received []api.LocationEvaluationRequest
	mustNewServer(t, "", locationRecorder{received: &received}, silentLogger()).Handler.ServeHTTP(httptest.NewRecorder(),
		postLocation(locationPath+"?", "application/json", `{"latitude":42.8806,"longitude":-8.5457,"durationHours":6}`))
	if len(received) != 1 {
		t.Fatalf("expected an empty query to reach the operation, got %d dispatches", len(received))
	}
}

func TestLocationEvaluationLeavesOtherMethodsToTheGeneratedRouter(t *testing.T) {
	for _, method := range []string{http.MethodGet, http.MethodPut, http.MethodDelete} {
		t.Run(method, func(t *testing.T) {
			var received []api.LocationEvaluationRequest
			recorder := httptest.NewRecorder()
			mustNewServer(t, "", locationRecorder{received: &received}, silentLogger()).Handler.ServeHTTP(recorder,
				httptest.NewRequest(method, locationPath, strings.NewReader(`{"latitude":42.8806,"longitude":-8.5457,"durationHours":2}`)))
			if recorder.Code != http.StatusMethodNotAllowed || len(received) != 0 {
				t.Fatalf("%s answered %d after %d dispatches, want the generated router's 405", method, recorder.Code, len(received))
			}
		})
	}
}

func TestLocationEvaluationFailureAnswersTheGenericErrorWithoutDetail(t *testing.T) {
	var logs bytes.Buffer
	recorder := httptest.NewRecorder()
	mustNewServer(t, "", strictFailureHandler{}, slog.New(slog.NewJSONHandler(&logs, nil))).Handler.ServeHTTP(recorder,
		postLocation(locationPath, "application/json", `{"latitude":`+sentinelLatitude+`,"longitude":-8.5457,"durationHours":2}`))

	assertGenericError(t, recorder)
	if strings.Count(logs.String(), "strict handler failure") != 1 ||
		strings.Contains(logs.String(), "private") || strings.Contains(logs.String(), sentinelLatitude) {
		t.Fatalf("expected one generic failure log, got %s", logs.String())
	}
}

const readyLocationExample = `{"selected":{"latitude":42.8806,"longitude":-8.5457},"durationHours":2,
"consultedAt":"2026-10-21T09:12:00Z","evaluation":{"status":"ready","policyVersion":"hiking-2026-10",` +
	forecastExample + `,` + pointExample + `,"candidates":[` + candidateExample + `]}}`

const forecastExample = `"forecast":{"model":"WRF","grid":"1km","referenceTime":"2026-10-21T00:00:00Z","runAgeSeconds":32400,"warnings":[]}`

const pointExample = `"point":{"forecastCoordinate":{"latitude":42.88,"longitude":-8.55},
"effectivePoints":[{"variable":"air_temperature","coordinate":{"latitude":42.88,"longitude":-8.55}}]}`

const candidateExample = `{"start":"2026-10-21T10:00:00Z","end":"2026-10-21T12:00:00Z","category":"favorable",
"indicators":[{"indicator":"precipitation","category":"favorable","absences":[]},{"indicator":"wind","category":"favorable","absences":[]},
{"indicator":"temperature","category":"favorable","absences":[]},{"indicator":"daylight","category":"favorable","absences":[]}],
"snowAbsences":[],"snowReadings":[{"pointOrder":1,"instant":"2026-10-21T10:00:00Z","levelMeters":2400}],"warnings":[]}`

func emptyLocationExample(status, reason string) string {
	return `{"selected":{"latitude":42.8806,"longitude":-8.5457},"durationHours":6,"consultedAt":"2026-10-21T09:12:00Z",
"evaluation":{"status":"` + status + `","reason":"` + reason + `","policyVersion":"hiking-2026-10",` +
		forecastExample + `,` + pointExample + `,"candidates":[]}}`
}

func bareLocationExample(evaluation string) string {
	return `{"selected":{"latitude":42.8806,"longitude":-8.5457},"durationHours":4,"consultedAt":"2026-10-21T09:12:00Z","evaluation":` + evaluation + `}`
}

// Every agreed outcome and error has a wire example that the embedded
// contract accepts, and the constraints that tell the variants apart reject
// each example's nearest mistake.
func TestLocationEvaluationExamplesSatisfyTheContract(t *testing.T) {
	cases := []struct {
		name   string
		status int
		body   string
		valid  bool
	}{
		{name: "ready", status: http.StatusOK, body: readyLocationExample, valid: true},
		{name: "no usable run", status: http.StatusOK, body: bareLocationExample(`{"status":"no_forecast","reason":"no_usable_run"}`), valid: true},
		{name: "no horizon", status: http.StatusOK, body: emptyLocationExample("no_forecast", "no_horizon"), valid: true},
		{name: "insufficient horizon", status: http.StatusOK, body: emptyLocationExample("insufficient_horizon", "horizon_shorter_than_duration"), valid: true},
		{name: "temporary failure", status: http.StatusOK, body: bareLocationExample(`{"status":"temporary_failure"}`), valid: true},
		{name: "invalid request", status: http.StatusBadRequest, body: `{"code":"invalid_request"}`, valid: true},
		{name: "outside Galicia", status: http.StatusUnprocessableEntity, body: `{"code":"outside_galicia"}`, valid: true},
		{name: "eligibility unavailable", status: http.StatusServiceUnavailable, body: `{"code":"eligibility_unavailable"}`, valid: true},
		{name: "busy", status: http.StatusServiceUnavailable, body: `{"code":"busy"}`, valid: true},
		{name: "internal error", status: http.StatusInternalServerError, body: `{"status":"error"}`, valid: true},
		{name: "ready without candidates", status: http.StatusOK,
			body: strings.Replace(readyLocationExample, `"candidates":[`+candidateExample+`]`, `"candidates":[]`, 1)},
		{name: "ready with route points", status: http.StatusOK, body: strings.Replace(readyLocationExample, `"point":`, `"points":`, 1)},
		{name: "empty state with a candidate", status: http.StatusOK,
			body: strings.Replace(emptyLocationExample("no_forecast", "no_horizon"), `"candidates":[]`, `"candidates":[`+candidateExample+`]`, 1)},
		{name: "route no-run reason", status: http.StatusOK, body: bareLocationExample(`{"status":"no_forecast","reason":"no_promoted_run"}`)},
		{name: "no usable run with evidence", status: http.StatusOK,
			body: bareLocationExample(`{"status":"no_forecast","reason":"no_usable_run",` + pointExample + `}`)},
		{name: "route-only status", status: http.StatusOK, body: bareLocationExample(`{"status":"unsupported_duration","maximumDurationHours":12}`)},
		{name: "unlisted duration", status: http.StatusOK, body: strings.Replace(readyLocationExample, `"durationHours":2`, `"durationHours":3`, 1)},
		{name: "route error code", status: http.StatusUnprocessableEntity, body: `{"code":"not_found"}`},
		{name: "error echoing input", status: http.StatusBadRequest, body: `{"code":"invalid_request","latitude":42.8806}`},
	}
	validator := newTestContractValidator(t, silentLogger())
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			request := postLocation(locationPath, "application/json", "")
			route, pathParams, err := validator.router.FindRoute(request)
			if err != nil {
				t.Fatalf("resolve the location operation: %v", err)
			}
			header := http.Header{"Content-Type": {"application/json"}, "Cache-Control": {cacheControlNoStore}}
			err = openapi3filter.ValidateResponse(context.Background(), &openapi3filter.ResponseValidationInput{
				RequestValidationInput: &openapi3filter.RequestValidationInput{Request: request, PathParams: pathParams, Route: route},
				Status:                 testCase.status,
				Header:                 header,
				Body:                   io.NopCloser(strings.NewReader(testCase.body)),
				Options:                &openapi3filter.Options{IncludeResponseStatus: true},
			})
			if testCase.valid && err != nil {
				t.Fatalf("expected the example to satisfy the contract: %v", err)
			}
			if !testCase.valid && err == nil {
				t.Fatal("expected the contract to reject the example")
			}
		})
	}
}
