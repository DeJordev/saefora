// Package contract_test proves that the API's handlers produce only responses
// the published contract documents, and that a response the contract does not
// document fails validation.
//
// These tests need no database. The dependency checker and the route reader
// are stubs because what is under test is the shape of each response, not
// what makes readiness or route eligibility choose one. They carry no build
// tag for the same reason.
package contract_test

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
	"time"

	api "github.com/DeJordev/saefora/internal/generated"
	"github.com/DeJordev/saefora/internal/generated/spec"
	"github.com/DeJordev/saefora/internal/health"
	"github.com/DeJordev/saefora/internal/platform/app"
	"github.com/DeJordev/saefora/internal/platform/httpserver"
	"github.com/DeJordev/saefora/internal/routecatalog/publicroute"
	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/getkin/kin-openapi/routers"
	"github.com/getkin/kin-openapi/routers/legacy"
)

// The composed API handler must satisfy the interface generated from the
// contract.
var _ = api.StrictServerInterface(app.NewHandler(readyChecker{}, nil, nil))

// Every response the handlers can produce is served through the real mounted
// handler and validated against the operation it answers, headers included.
func TestServedResponsesSatisfyTheContract(t *testing.T) {
	cases := []struct {
		name           string
		path           string
		checker        health.DependencyChecker
		expectedStatus int
	}{
		{
			name:           "liveness",
			path:           "/api/v1/health/live",
			checker:        readyChecker{},
			expectedStatus: http.StatusOK,
		},
		{
			name:           "readiness with its dependency available",
			path:           "/api/v1/health/ready",
			checker:        readyChecker{},
			expectedStatus: http.StatusOK,
		},
		{
			name:           "readiness with its dependency unavailable",
			path:           "/api/v1/health/ready",
			checker:        unavailableChecker{},
			expectedStatus: http.StatusServiceUnavailable,
		},
		{
			name:           "published route",
			path:           "/api/v1/routes/" + publishedRouteID.String(),
			checker:        readyChecker{},
			expectedStatus: http.StatusOK,
		},
		{
			name:           "route without a public revision",
			path:           "/api/v1/routes/" + unpublishedRouteID.String(),
			checker:        readyChecker{},
			expectedStatus: http.StatusNotFound,
		},
		{
			name:           "malformed route id",
			path:           "/api/v1/routes/not-a-uuid",
			checker:        readyChecker{},
			expectedStatus: http.StatusBadRequest,
		},
		{
			name:           "route storage failure",
			path:           "/api/v1/routes/" + brokenRouteID.String(),
			checker:        readyChecker{},
			expectedStatus: http.StatusInternalServerError,
		},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet, testCase.path, nil)
			response := serve(t, testCase.checker, request)

			if response.Code != testCase.expectedStatus {
				t.Fatalf("expected status %d, got %d", testCase.expectedStatus, response.Code)
			}
			if err := validateResponse(t, request, response.Code, response.Header(), response.Body.Bytes()); err != nil {
				t.Fatalf("served response does not satisfy the contract: %v", err)
			}
		})
	}
}

// A validator that accepted everything would pass the test above unchanged, so
// each case here must be rejected, and rejected for the stated reason.
//
// The first case is the sharp one: 503 is documented for readiness and not for
// liveness, so the same status must be accepted on one operation and refused
// on the other. Every case carries the contractual headers, which keeps the
// failure attributable to the status or the body rather than to a header.
func TestUndocumentedResponsesFailValidation(t *testing.T) {
	cases := []struct {
		name           string
		path           string
		status         int
		body           string
		expectedReason string
	}{
		{
			name:           "status the operation does not document",
			path:           "/api/v1/health/live",
			status:         http.StatusServiceUnavailable,
			body:           `{"status":"unavailable"}`,
			expectedReason: "status is not supported",
		},
		{
			name:           "status no operation documents",
			path:           "/api/v1/health/ready",
			status:         http.StatusTeapot,
			body:           `{"status":"ready"}`,
			expectedReason: "status is not supported",
		},
		{
			name:           "body outside the liveness enum",
			path:           "/api/v1/health/live",
			status:         http.StatusOK,
			body:           `{"status":"ready"}`,
			expectedReason: "response body doesn't match schema",
		},
		{
			name:           "body outside the readiness enum",
			path:           "/api/v1/health/ready",
			status:         http.StatusOK,
			body:           `{"status":"live"}`,
			expectedReason: "response body doesn't match schema",
		},
		{
			name:           "route detail carrying a private field",
			path:           "/api/v1/routes/" + publishedRouteID.String(),
			status:         http.StatusOK,
			body:           routeDetailWith(`"rightsDescription":"CC-BY-SA 4.0"`),
			expectedReason: "response body doesn't match schema",
		},
		{
			name:           "route error code outside the enum",
			path:           "/api/v1/routes/" + publishedRouteID.String(),
			status:         http.StatusNotFound,
			body:           `{"code":"withdrawn"}`,
			expectedReason: "response body doesn't match schema",
		},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet, testCase.path, nil)

			err := validateResponse(t, request, testCase.status, contractualHeaders(), []byte(testCase.body))

			if err == nil {
				t.Fatal("expected an undocumented response to fail validation")
			}
			var responseError *openapi3filter.ResponseError
			if !errors.As(err, &responseError) {
				t.Fatalf("expected a *openapi3filter.ResponseError, got %T: %v", err, err)
			}
			if !strings.HasPrefix(responseError.Reason, testCase.expectedReason) {
				t.Fatalf("expected the failure reason to start with %q, got %q", testCase.expectedReason, responseError.Reason)
			}
		})
	}
}

func serve(t *testing.T, checker health.DependencyChecker, request *http.Request, options ...app.Option) *httptest.ResponseRecorder {
	t.Helper()

	routes := publicroute.NewUseCase(routeTable{}, time.Now)
	list := publicroute.NewListUseCase(routeTable{}, time.Now)
	server, err := httpserver.New("", app.NewHandler(checker, routes, list, options...), slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatalf("create server: %v", err)
	}

	response := httptest.NewRecorder()
	server.Handler.ServeHTTP(response, request)
	return response
}

// validateResponse checks a response against the operation its request
// resolves to.
//
// IncludeResponseStatus is required: without it the validator accepts any
// status the contract leaves undocumented, which would make every negative
// case here pass for the wrong reason.
func validateResponse(t *testing.T, request *http.Request, status int, header http.Header, body []byte) error {
	t.Helper()

	route, pathParams, err := contractRouter(t).FindRoute(request)
	if err != nil {
		t.Fatalf("resolve %s %s against the contract: %v", request.Method, request.URL.Path, err)
	}

	return openapi3filter.ValidateResponse(context.Background(), &openapi3filter.ResponseValidationInput{
		RequestValidationInput: &openapi3filter.RequestValidationInput{
			Request:    request,
			PathParams: pathParams,
			Route:      route,
		},
		Status:  status,
		Header:  header,
		Body:    io.NopCloser(bytes.NewReader(body)),
		Options: &openapi3filter.Options{IncludeResponseStatus: true},
	})
}

func contractRouter(t *testing.T) routers.Router {
	t.Helper()

	document, err := spec.GetSpec()
	if err != nil {
		t.Fatalf("load the embedded specification: %v", err)
	}

	router, err := legacy.NewRouter(document)
	if err != nil {
		t.Fatalf("build the contract router: %v", err)
	}
	return router
}

func contractualHeaders() http.Header {
	return http.Header{
		"Content-Type":  []string{"application/json"},
		"Cache-Control": []string{"no-store"},
	}
}

type readyChecker struct{}

func (readyChecker) Ready(context.Context) error { return nil }

type unavailableChecker struct{}

func (unavailableChecker) Ready(context.Context) error {
	return errors.New("dependency unavailable")
}
