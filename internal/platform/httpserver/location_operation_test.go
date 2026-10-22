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

	"github.com/getkin/kin-openapi/openapi3filter"

	api "github.com/DeJordev/saefora/internal/generated"
	"github.com/DeJordev/saefora/internal/hiking"
	"github.com/DeJordev/saefora/internal/locationexperience"
	locationapi "github.com/DeJordev/saefora/internal/locationexperience/publicapi"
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
	request.Header.Set("Content-Type", contentType)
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
		name, query, contentType, body string
	}{
		{name: "missing body", contentType: "application/json"},
		{name: "malformed JSON", contentType: "application/json", body: `{"latitude":` + sentinelLatitude},
		{name: "array body", contentType: "application/json", body: `[` + valid + `]`},
		{name: "text body", contentType: "text/plain", body: valid},
		{name: "unknown field", contentType: "application/json",
			body: `{"latitude":` + sentinelLatitude + `,"longitude":-8.5457,"durationHours":2,"name":"Santiago"}`},
		{name: "missing latitude", contentType: "application/json", body: `{"longitude":-8.5457,"durationHours":2}`},
		{name: "missing longitude", contentType: "application/json", body: `{"latitude":` + sentinelLatitude + `,"durationHours":2}`},
		{name: "missing duration", contentType: "application/json", body: `{"latitude":` + sentinelLatitude + `,"longitude":-8.5457}`},
		{name: "null latitude", contentType: "application/json", body: `{"latitude":null,"longitude":-8.5457,"durationHours":2}`},
		{name: "string latitude", contentType: "application/json", body: `{"latitude":"42.88","longitude":-8.5457,"durationHours":2}`},
		{name: "latitude above range", contentType: "application/json", body: `{"latitude":90.0001,"longitude":-8.5457,"durationHours":2}`},
		{name: "latitude below range", contentType: "application/json", body: `{"latitude":-90.0001,"longitude":-8.5457,"durationHours":2}`},
		{name: "longitude above range", contentType: "application/json", body: `{"latitude":` + sentinelLatitude + `,"longitude":180.0001,"durationHours":2}`},
		{name: "longitude below range", contentType: "application/json", body: `{"latitude":` + sentinelLatitude + `,"longitude":-180.0001,"durationHours":2}`},
		{name: "unlisted duration", contentType: "application/json", body: `{"latitude":` + sentinelLatitude + `,"longitude":-8.5457,"durationHours":3}`},
		{name: "fractional duration", contentType: "application/json", body: `{"latitude":` + sentinelLatitude + `,"longitude":-8.5457,"durationHours":2.5}`},
		{name: "string duration", contentType: "application/json", body: `{"latitude":` + sentinelLatitude + `,"longitude":-8.5457,"durationHours":"2"}`},
		{name: "declared-looking query", query: "?latitude=" + sentinelLatitude, contentType: "application/json", body: valid},
		{name: "undeclared query", query: "?unknown=1", contentType: "application/json", body: valid},
		{name: "valueless query", query: "?durationHours", contentType: "application/json", body: valid},
		{name: "malformed query", query: "?%zz", contentType: "application/json", body: valid},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			var logs bytes.Buffer
			var received []api.LocationEvaluationRequest
			recorder := httptest.NewRecorder()
			mustNewServer(t, "", locationRecorder{received: &received}, slog.New(slog.NewJSONHandler(&logs, nil))).Handler.ServeHTTP(
				recorder, postLocation(locationPath+testCase.query, testCase.contentType, testCase.body))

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
	request := postLocation(locationPath, "application/json", "")
	route, pathParams, err := newTestContractValidator(t, silentLogger()).router.FindRoute(request)
	if err != nil {
		t.Fatalf("resolve the location operation: %v", err)
	}
	header := http.Header{"Content-Type": {"application/json"}, "Cache-Control": {cacheControlNoStore}}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			err := openapi3filter.ValidateResponse(context.Background(), &openapi3filter.ResponseValidationInput{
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

// locationConsultation answers every consultation through answer and counts
// them, so no test passes on a request the composed operation never saw.
type locationConsultation struct {
	answer func(context.Context, locationexperience.Request) (locationexperience.LocationEvaluation, error)
	calls  atomic.Int32
}

func (c *locationConsultation) Evaluate(ctx context.Context, request locationexperience.Request) (locationexperience.LocationEvaluation, error) {
	c.calls.Add(1)
	return c.answer(ctx, request)
}

// composedLocation serves the operation through location-experience's real
// adapter; after, when set, runs once the adapter has answered, the moment a
// caller may still leave before the response is handed off.
type composedLocation struct {
	healthyHandler
	location locationapi.Handler
	after    func()
}

func (h composedLocation) EvaluateLocation(ctx context.Context, request api.EvaluateLocationRequestObject) (api.EvaluateLocationResponseObject, error) {
	response, err := h.location.EvaluateLocation(ctx, request)
	if h.after != nil {
		h.after()
	}
	return response, err
}

func composed(evaluator *locationConsultation, logger *slog.Logger, after func()) composedLocation {
	return composedLocation{location: locationapi.NewHandler(evaluator, logger), after: after}
}

func locationAnswering(evaluation locationexperience.Evaluation, err error) *locationConsultation {
	return &locationConsultation{answer: func(_ context.Context, request locationexperience.Request) (locationexperience.LocationEvaluation, error) {
		return locationexperience.LocationEvaluation{Selected: request.Selected, Duration: request.Duration,
			ConsultedAt: time.Date(2026, 10, 21, 9, 12, 0, 0, time.UTC), Evaluation: evaluation}, err
	}}
}

var locationTemporaryFailure = locationexperience.Evaluation{Status: locationexperience.StatusTemporaryFailure, Cause: errors.New("private cause")}

// sentinelBody is a valid request whose latitude is the logged-coordinate
// sentinel, padded with trailing whitespace to size bytes when size is larger.
func sentinelBody(size int) string {
	body := `{"latitude":` + sentinelLatitude + `,"longitude":-8.5457,"durationHours":4}`
	return body + strings.Repeat(" ", max(0, size-len(body)))
}

// streamed hides the body's length, so the transport cannot rely on it.
func streamed(body string) io.Reader { return io.MultiReader(strings.NewReader(body)) }

func TestComposedLocationConsultationIsReachedThroughTheGeneratedRouter(t *testing.T) {
	var logs bytes.Buffer
	evaluator := locationAnswering(locationTemporaryFailure, nil)
	recorder := httptest.NewRecorder()
	mustNewServer(t, "", composed(evaluator, slog.New(slog.NewJSONHandler(&logs, nil)), nil), silentLogger()).Handler.ServeHTTP(
		recorder, postLocation(locationPath, "application/json", sentinelBody(0)))

	if evaluator.calls.Load() != 1 || recorder.Code != http.StatusOK || recorder.Header().Get("Cache-Control") != cacheControlNoStore ||
		!strings.Contains(recorder.Body.String(), `"evaluation":{"status":"temporary_failure"}`) {
		t.Fatalf("expected one consultation answered 200, got %d after %d: %v %s",
			recorder.Code, evaluator.calls.Load(), recorder.Header(), recorder.Body)
	}
	if strings.Count(logs.String(), "\n") != 1 || strings.Contains(logs.String(), sentinelLatitude) || strings.Contains(logs.String(), "private") {
		t.Fatalf("expected one safe temporary-failure log, got %s", logs.String())
	}
}

func TestComposedLocationConsultationHonoursTheBodyBound(t *testing.T) {
	cases := []struct {
		name      string
		body      io.Reader
		consulted bool
	}{
		{name: "1024 bytes", body: strings.NewReader(sentinelBody(1024)), consulted: true},
		{name: "1024 streamed bytes", body: streamed(sentinelBody(1024)), consulted: true},
		{name: "1025 bytes", body: strings.NewReader(sentinelBody(1025))},
		{name: "1025 streamed bytes", body: streamed(sentinelBody(1025))},
		{name: "null body", body: strings.NewReader("null")},
		{name: "empty object", body: strings.NewReader("{}")},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			var logs bytes.Buffer
			evaluator := locationAnswering(locationTemporaryFailure, nil)
			request := httptest.NewRequest(http.MethodPost, locationPath, testCase.body)
			request.Header.Set("Content-Type", "application/json")
			recorder := httptest.NewRecorder()
			mustNewServer(t, "", composed(evaluator, silentLogger(), nil), slog.New(slog.NewJSONHandler(&logs, nil))).Handler.ServeHTTP(recorder, request)

			if testCase.consulted {
				if evaluator.calls.Load() != 1 || recorder.Code != http.StatusOK {
					t.Fatalf("expected one consultation answered 200, got %d after %d", recorder.Code, evaluator.calls.Load())
				}
				return
			}
			if evaluator.calls.Load() != 0 {
				t.Fatalf("consulted a refused request %d times", evaluator.calls.Load())
			}
			assertInvalidRequest(t, recorder)
			if strings.Contains(logs.String(), sentinelLatitude) {
				t.Fatalf("refusal log discloses the coordinate: %s", logs.String())
			}
		})
	}
}

func TestComposedLocationWritesNothingForACallerWhoCancelled(t *testing.T) {
	cases := map[string]struct {
		evaluation locationexperience.Evaluation
		err        error
		during     bool
	}{
		"after a completed outcome":      {evaluation: locationTemporaryFailure},
		"after a completed refusal":      {err: locationexperience.ErrOutsideGalicia},
		"after a completed defect":       {err: errors.New("private defect")},
		"during the consultation":        {evaluation: locationTemporaryFailure, during: true},
		"during a consultation refusing": {err: locationexperience.ErrEligibilityUnavailable, during: true},
	}
	for name, testCase := range cases {
		t.Run(name, func(t *testing.T) {
			var logs bytes.Buffer
			logger := slog.New(slog.NewJSONHandler(&logs, nil))
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			evaluator := locationAnswering(testCase.evaluation, testCase.err)
			after := cancel
			if testCase.during {
				answer := evaluator.answer
				evaluator.answer = func(ctx context.Context, request locationexperience.Request) (locationexperience.LocationEvaluation, error) {
					cancel()
					return answer(ctx, request)
				}
				after = nil
			}
			mustNewServer(t, "", composed(evaluator, logger, after), logger).Handler.ServeHTTP(untouchedWriter{t},
				postLocation(locationPath, "application/json", sentinelBody(0)).WithContext(ctx))

			if evaluator.calls.Load() != 1 {
				t.Fatalf("expected one consultation, got %d", evaluator.calls.Load())
			}
			if testCase.during && logs.Len() != 0 {
				t.Fatalf("expected no log for a caller who left during consultation, got %s", logs.String())
			}
			if strings.Count(logs.String(), "\n") > 1 || strings.Contains(logs.String(), sentinelLatitude) || strings.Contains(logs.String(), "private") {
				t.Fatalf("expected at most one safe log, got %s", logs.String())
			}
		})
	}
}

func TestComposedLocationAnswersTheCallerDeadlineWithTheGenericError(t *testing.T) {
	var logs bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logs, nil))
	ctx, cancel := context.WithDeadline(context.Background(), time.Unix(0, 0))
	defer cancel()
	evaluator := locationAnswering(locationTemporaryFailure, nil)
	recorder := httptest.NewRecorder()
	mustNewServer(t, "", composed(evaluator, logger, nil), logger).Handler.ServeHTTP(recorder,
		postLocation(locationPath, "application/json", sentinelBody(0)).WithContext(ctx))

	assertGenericError(t, recorder)
	if strings.Count(logs.String(), "\n") != 1 || strings.Count(logs.String(), "strict handler failure") != 1 ||
		strings.Contains(logs.String(), sentinelLatitude) {
		t.Fatalf("expected one safe transport failure log, got %s", logs.String())
	}
}

func TestComposedLocationLogsEachDecidedOutcomeOnceWithoutTheCoordinate(t *testing.T) {
	cases := map[string]struct {
		evaluation locationexperience.Evaluation
		err        error
		status     int
		message    string
	}{
		"eligibility unavailable": {err: locationexperience.ErrEligibilityUnavailable, status: http.StatusServiceUnavailable,
			message: "location eligibility unavailable"},
		"temporary failure": {evaluation: locationTemporaryFailure, status: http.StatusOK,
			message: "location forecast evaluation temporarily failed"},
		"consultation defect": {err: errors.New("private defect " + sentinelLatitude), status: http.StatusInternalServerError,
			message: "strict handler failure"},
		"projection failure": {evaluation: locationexperience.Evaluation{Status: locationexperience.StatusReady,
			Result: &hiking.Result{PolicyVersion: "private " + sentinelLatitude}}, status: http.StatusInternalServerError,
			message: "strict handler failure"},
	}
	for name, testCase := range cases {
		t.Run(name, func(t *testing.T) {
			var logs bytes.Buffer
			logger := slog.New(slog.NewJSONHandler(&logs, nil))
			recorder := httptest.NewRecorder()
			mustNewServer(t, "", composed(locationAnswering(testCase.evaluation, testCase.err), logger, nil), logger).Handler.ServeHTTP(
				recorder, postLocation(locationPath, "application/json", sentinelBody(0)))

			if recorder.Code != testCase.status || strings.Contains(recorder.Body.String(), "private") {
				t.Fatalf("expected a safe %d, got %d %s", testCase.status, recorder.Code, recorder.Body)
			}
			if strings.Count(logs.String(), "\n") != 1 || strings.Count(logs.String(), testCase.message) != 1 ||
				strings.Contains(logs.String(), sentinelLatitude) || strings.Contains(logs.String(), "private") {
				t.Fatalf("expected one safe %q log, got %s", testCase.message, logs.String())
			}
		})
	}
}
