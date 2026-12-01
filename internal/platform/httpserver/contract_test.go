package httpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	observationapi "github.com/DeJordev/saefora/internal/observationhistory/publicapi"
	"io"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	api "github.com/DeJordev/saefora/internal/generated"
	statusapi "github.com/DeJordev/saefora/internal/trustandmethodology/publicapi"
	"github.com/getkin/kin-openapi/openapi3filter"
)

func TestContractValidationPassesDocumentedRequestsToTheHandler(t *testing.T) {
	cases := []struct {
		name string
		path string
	}{
		{name: "liveness", path: "/api/v1/health/live"},
		{name: "readiness", path: "/api/v1/health/ready"},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			var logs bytes.Buffer
			validator := newTestContractValidator(t, slog.New(slog.NewJSONHandler(&logs, nil)))

			served := false
			validator.middleware(recordingHandler(&served)).ServeHTTP(
				httptest.NewRecorder(),
				httptest.NewRequest(http.MethodGet, testCase.path, nil),
			)

			if !served {
				t.Fatal("expected a documented request to reach the handler")
			}
			if logs.Len() != 0 {
				t.Fatalf("expected no log output, got %s", logs.String())
			}
		})
	}
}

// The generated router, not this middleware, owns the response to a request
// the contract does not describe. An undocumented path never reaches an
// operation's middleware, but an undocumented method does: the generated mux
// answers HEAD with the handler registered for GET.
func TestContractValidationLeavesUndocumentedRequestsToTheNextHandler(t *testing.T) {
	cases := []struct {
		name   string
		method string
		path   string
	}{
		{name: "undocumented path", method: http.MethodGet, path: "/api/v1/unknown"},
		{name: "undocumented method", method: http.MethodHead, path: "/api/v1/health/live"},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			var logs bytes.Buffer
			validator := newTestContractValidator(t, slog.New(slog.NewJSONHandler(&logs, nil)))

			served := false
			response := httptest.NewRecorder()
			validator.middleware(recordingHandler(&served)).ServeHTTP(
				response,
				httptest.NewRequest(testCase.method, testCase.path, nil),
			)

			if !served {
				t.Fatal("expected an undocumented request to fall through to the next handler")
			}
			if response.Code != http.StatusOK {
				t.Fatalf("expected the middleware to write nothing, got status %d", response.Code)
			}
			if logs.Len() != 0 {
				t.Fatalf("expected no log output, got %s", logs.String())
			}
		})
	}
}

func TestContractValidationAnswersInvalidRequestsWithTheGenericError(t *testing.T) {
	var logs bytes.Buffer
	validator := failingContractValidator(t, slog.New(slog.NewJSONHandler(&logs, nil)))

	served := httptest.NewRecorder()
	validator.middleware(refusedHandler(t)).ServeHTTP(
		served,
		httptest.NewRequest(http.MethodGet, "/api/v1/health/live", nil),
	)

	expected := httptest.NewRecorder()
	contract := api.GetLiveness500JSONResponse{InternalErrorJSONResponse: api.InternalErrorJSONResponse{
		Body:    api.ErrorHealth{Status: api.Error},
		Headers: api.InternalErrorResponseHeaders{CacheControl: cacheControlNoStore},
	}}
	if err := contract.VisitGetLivenessResponse(expected); err != nil {
		t.Fatalf("render generated contract response: %v", err)
	}

	if served.Code != expected.Code {
		t.Errorf("expected status %d, got %d", expected.Code, served.Code)
	}
	if got, want := served.Header(), expected.Header(); !maps.EqualFunc(got, want, slices.Equal) {
		t.Errorf("expected headers %v, got %v", want, got)
	}
	if got, want := served.Body.String(), expected.Body.String(); got != want {
		t.Errorf("expected body %q, got %q", want, got)
	}
}

func TestContractValidationLogsAnInvalidRequestOnceWithoutDetail(t *testing.T) {
	var logs bytes.Buffer
	validator := failingContractValidator(t, slog.New(slog.NewJSONHandler(&logs, nil)))

	validator.middleware(refusedHandler(t)).ServeHTTP(
		httptest.NewRecorder(),
		httptest.NewRequest(http.MethodGet, "/api/v1/health/live", nil),
	)

	decoder := json.NewDecoder(strings.NewReader(logs.String()))
	var records []map[string]any
	for decoder.More() {
		var record map[string]any
		if err := decoder.Decode(&record); err != nil {
			t.Fatalf("decode log record: %v", err)
		}
		records = append(records, record)
	}

	if len(records) != 1 {
		t.Fatalf("expected one log record, got %d: %s", len(records), logs.String())
	}
	if got := records[0]["level"]; got != "ERROR" {
		t.Fatalf("expected ERROR log level, got %v", got)
	}
	if strings.Contains(logs.String(), "private validation failure") {
		t.Fatalf("validation log must not expose the failure: %s", logs.String())
	}
}

func newTestContractValidator(t *testing.T, logger *slog.Logger) *contractValidator {
	t.Helper()

	validator, err := newContractValidator(logger)
	if err != nil {
		t.Fatalf("create contract validator: %v", err)
	}
	return validator
}

// failingContractValidator builds a real validator over the embedded contract
// and then substitutes its request check. The generated router rejects a
// malformed route id before validation runs, so no real request reaches the
// validator invalid today; substitution is the only way to exercise it.
func failingContractValidator(t *testing.T, logger *slog.Logger) *contractValidator {
	t.Helper()

	validator := newTestContractValidator(t, logger)
	validator.validate = func(context.Context, *openapi3filter.RequestValidationInput) error {
		return errors.New("private validation failure")
	}
	return validator
}

func recordingHandler(served *bool) http.Handler {
	return http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		*served = true
	})
}

func refusedHandler(t *testing.T) http.Handler {
	t.Helper()

	return http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Error("an invalid request must not reach the handler")
	})
}

func TestNewServesDocumentedRequestsThroughValidation(t *testing.T) {
	cases := []struct {
		name string
		path string
		body string
	}{
		{name: "liveness", path: "/api/v1/health/live", body: "{\"status\":\"live\"}\n"},
		{name: "readiness", path: "/api/v1/health/ready", body: "{\"status\":\"ready\"}\n"},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			server := mustNewServer(t, "", healthyHandler{}, silentLogger())

			response := httptest.NewRecorder()
			server.Handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, testCase.path, nil))

			if response.Code != http.StatusOK {
				t.Fatalf("expected status %d, got %d", http.StatusOK, response.Code)
			}
			if got := response.Body.String(); got != testCase.body {
				t.Fatalf("expected body %q, got %q", testCase.body, got)
			}
			if got := response.Header().Get("Cache-Control"); got != cacheControlNoStore {
				t.Fatalf("expected Cache-Control %q, got %q", cacheControlNoStore, got)
			}
		})
	}
}

// Installing validation must not take the generated router's 404 away from an
// undocumented request, nor turn one into the contract's error response.
func TestNewLeavesUndocumentedRequestsToTheGeneratedRouter(t *testing.T) {
	cases := []struct {
		name           string
		method         string
		path           string
		expectedStatus int
	}{
		{name: "undocumented path", method: http.MethodGet, path: "/api/v1/unknown", expectedStatus: http.StatusNotFound},
		{name: "undocumented method", method: http.MethodPost, path: "/api/v1/health/live", expectedStatus: http.StatusMethodNotAllowed},
		{name: "method the mux accepts", method: http.MethodHead, path: "/api/v1/health/live", expectedStatus: http.StatusOK},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			var logs bytes.Buffer
			server := mustNewServer(t, "", healthyHandler{}, slog.New(slog.NewJSONHandler(&logs, nil)))

			response := httptest.NewRecorder()
			server.Handler.ServeHTTP(response, httptest.NewRequest(testCase.method, testCase.path, nil))

			if response.Code != testCase.expectedStatus {
				t.Fatalf("expected status %d, got %d", testCase.expectedStatus, response.Code)
			}
			if logs.Len() != 0 {
				t.Fatalf("expected no log output, got %s", logs.String())
			}
		})
	}
}

type healthyHandler struct {
	observationapi.Handler
	statusapi.ForecastStatusHandler
}

func (healthyHandler) GetLiveness(context.Context, api.GetLivenessRequestObject) (api.GetLivenessResponseObject, error) {
	return api.GetLiveness200JSONResponse{
		Body:    api.LiveHealth{Status: api.Live},
		Headers: api.GetLiveness200ResponseHeaders{CacheControl: cacheControlNoStore},
	}, nil
}

func (healthyHandler) GetReadiness(context.Context, api.GetReadinessRequestObject) (api.GetReadinessResponseObject, error) {
	return api.GetReadiness200JSONResponse{
		Body:    api.ReadyHealth{Status: api.Ready},
		Headers: api.GetReadiness200ResponseHeaders{CacheControl: cacheControlNoStore},
	}, nil
}

// GetRoute answers the documented 404, so a request that reaches it is
// distinguishable from one the transport refused.
func (healthyHandler) GetRoute(context.Context, api.GetRouteRequestObject) (api.GetRouteResponseObject, error) {
	return api.GetRoute404JSONResponse{NotFoundJSONResponse: api.NotFoundJSONResponse{
		Body:    api.ApiError{Code: api.ApiErrorCodeNotFound},
		Headers: api.NotFoundResponseHeaders{CacheControl: cacheControlNoStore},
	}}, nil
}

// ListRoutes answers an empty final page, so a request that reaches it is
// distinguishable from one the transport refused.
func (healthyHandler) ListRoutes(context.Context, api.ListRoutesRequestObject) (api.ListRoutesResponseObject, error) {
	return api.ListRoutes200JSONResponse{
		Body:    api.RouteList{Items: []api.RouteSummary{}},
		Headers: api.ListRoutes200ResponseHeaders{CacheControl: cacheControlNoStore},
	}, nil
}

func silentLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

// Nothing a real client can send fails validation today, so the proof that
// validation is mounted in front of every operation is that a validator which
// refuses everything stops every operation from answering.
func TestNewMountsValidationInFrontOfEveryOperation(t *testing.T) {
	cases := []struct {
		name       string
		path       string
		wantStatus int
		wantBody   string
	}{
		{name: "liveness", path: "/api/v1/health/live", wantStatus: http.StatusInternalServerError, wantBody: "{\"status\":\"error\"}\n"},
		{name: "readiness", path: "/api/v1/health/ready", wantStatus: http.StatusInternalServerError, wantBody: "{\"status\":\"error\"}\n"},
		{name: "route", path: "/api/v1/routes/" + validRouteID, wantStatus: http.StatusBadRequest, wantBody: "{\"code\":\"invalid_request\"}\n"},
		{name: "route list", path: "/api/v1/routes", wantStatus: http.StatusBadRequest, wantBody: "{\"code\":\"invalid_request\"}\n"},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			logger := silentLogger()
			handler := newHandler(healthyHandler{}, logger, failingContractValidator(t, logger))

			response := httptest.NewRecorder()
			handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, testCase.path, nil))

			if response.Code != testCase.wantStatus {
				t.Fatalf("expected status %d, got %d", testCase.wantStatus, response.Code)
			}
			if got := response.Body.String(); got != testCase.wantBody {
				t.Fatalf("expected body %q, got %q", testCase.wantBody, got)
			}
		})
	}
}

const validRouteID = "6f1d2c1e-8a8c-4c47-9f61-5d1c8c2a6b10"

// An operation that documents a 400 answers a refused request with it; the
// health operations document none and keep the generic 500.
func TestContractValidationAnswersAnOperationThatDocumentsA400WithIt(t *testing.T) {
	validator := failingContractValidator(t, silentLogger())

	served := httptest.NewRecorder()
	validator.middleware(refusedHandler(t)).ServeHTTP(
		served,
		httptest.NewRequest(http.MethodGet, "/api/v1/routes/"+validRouteID, nil),
	)

	assertInvalidRequest(t, served)
}

func TestNewAnswersAMalformedRouteIDWithTheDocumentedInvalidRequest(t *testing.T) {
	for _, routeID := range []string{"not-a-uuid", "6f1d2c1e-8a8c-4c47-9f61", "%20"} {
		t.Run(routeID, func(t *testing.T) {
			var logs bytes.Buffer
			server := mustNewServer(t, "", healthyHandler{}, slog.New(slog.NewJSONHandler(&logs, nil)))

			served := httptest.NewRecorder()
			server.Handler.ServeHTTP(served, httptest.NewRequest(http.MethodGet, "/api/v1/routes/"+routeID, nil))

			assertInvalidRequest(t, served)
			if strings.Count(logs.String(), "\n") != 1 || !strings.Contains(logs.String(), `"level":"WARN"`) {
				t.Fatalf("expected one WARN record, got %s", logs.String())
			}
			if strings.Contains(logs.String(), "routeId") {
				t.Fatalf("log must not describe the rejected parameter: %s", logs.String())
			}
		})
	}
}

// assertInvalidRequest compares a response with the generated rendering of
// getRoute's documented 400.
func assertInvalidRequest(t *testing.T, served *httptest.ResponseRecorder) {
	t.Helper()
	expected := httptest.NewRecorder()
	contract := api.GetRoute400JSONResponse{InvalidRequestJSONResponse: api.InvalidRequestJSONResponse{
		Body:    api.ApiError{Code: api.ApiErrorCodeInvalidRequest},
		Headers: api.InvalidRequestResponseHeaders{CacheControl: cacheControlNoStore},
	}}
	if err := contract.VisitGetRouteResponse(expected); err != nil {
		t.Fatalf("render generated contract response: %v", err)
	}
	if served.Code != expected.Code {
		t.Errorf("expected status %d, got %d", expected.Code, served.Code)
	}
	if got, want := served.Header(), expected.Header(); !maps.EqualFunc(got, want, slices.Equal) {
		t.Errorf("expected headers %v, got %v", want, got)
	}
	if got, want := served.Body.String(), expected.Body.String(); got != want {
		t.Errorf("expected body %q, got %q", want, got)
	}
}
