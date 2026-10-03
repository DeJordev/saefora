package httpserver

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/getkin/kin-openapi/routers/legacy"

	api "github.com/DeJordev/saefora/internal/generated"
)

// These tests give the boundary its operation metadata explicitly: a minimal
// contract for the query refusal, and the operation id for the cancellation
// middleware. Operation ids appear as the embedded specification and the
// generated strict handler present them, capitalized by oapi-codegen.

const boundaryContract = `
openapi: 3.0.3
info: {title: boundary, version: 0.0.0}
paths:
  /api/v1/routes/{routeId}/evaluation:
    get:
      operationId: GetRouteEvaluation
      parameters:
        - {name: routeId, in: path, required: true, schema: {type: string, format: uuid}}
      responses:
        "200": {description: evaluated}
        "400": {description: invalid}
  /api/v1/routes/{routeId}:
    get:
      operationId: GetRoute
      parameters:
        - {name: routeId, in: path, required: true, schema: {type: string, format: uuid}}
      responses:
        "200": {description: detail}
        "400": {description: invalid}
`

const evaluationPath = "/api/v1/routes/6f1d2c1e-8a8c-4c47-9f61-5d1c8c2a6b10/evaluation"

func boundaryValidator(t *testing.T, logger *slog.Logger) *contractValidator {
	t.Helper()
	loader := openapi3.NewLoader()
	document, err := loader.LoadFromData([]byte(boundaryContract))
	if err != nil {
		t.Fatalf("load boundary contract: %v", err)
	}
	router, err := legacy.NewRouter(document)
	if err != nil {
		t.Fatalf("build boundary router: %v", err)
	}
	return &contractValidator{router: router, logger: logger, validate: openapi3filter.ValidateRequest}
}

func TestRouteEvaluationRefusesEveryQueryString(t *testing.T) {
	for _, query := range []string{"date=2026-10-02", "unknown=1", "duration=", "a=1&a=2", "=", "%zz", "&", "routeId=x"} {
		t.Run(query, func(t *testing.T) {
			var logs bytes.Buffer
			served := false
			response := httptest.NewRecorder()
			boundaryValidator(t, slog.New(slog.NewJSONHandler(&logs, nil))).middleware(recordingHandler(&served)).ServeHTTP(
				response, httptest.NewRequest(http.MethodGet, evaluationPath+"?"+query, nil))

			if served {
				t.Fatal("expected a query to be refused before the operation")
			}
			assertInvalidRequest(t, response)
			if got := strings.Count(logs.String(), "contract request validation failed"); got != 1 || strings.Contains(logs.String(), query) {
				t.Fatalf("expected one generic refusal log, got %s", logs.String())
			}
		})
	}
}

func TestRouteEvaluationAcceptsAnAbsentOrEmptyQuery(t *testing.T) {
	for _, target := range []string{evaluationPath, evaluationPath + "?"} {
		served := false
		boundaryValidator(t, silentLogger()).middleware(recordingHandler(&served)).ServeHTTP(
			httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, target, nil))
		if !served {
			t.Fatalf("expected %q to reach the operation", target)
		}
	}
}

func TestQueryRefusalIsScopedToRouteEvaluation(t *testing.T) {
	served := false
	boundaryValidator(t, silentLogger()).middleware(recordingHandler(&served)).ServeHTTP(
		httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/api/v1/routes/6f1d2c1e-8a8c-4c47-9f61-5d1c8c2a6b10?unknown=1", nil))
	if !served {
		t.Fatal("expected another operation to keep ignoring undeclared query parameters")
	}
}

// untouchedWriter fails the test if a response is attempted in any way.
type untouchedWriter struct{ t *testing.T }

func (w untouchedWriter) Header() http.Header {
	w.t.Fatal("response headers were touched")
	return nil
}

func (w untouchedWriter) Write([]byte) (int, error) {
	w.t.Fatal("a response body was written")
	return 0, nil
}

func (w untouchedWriter) WriteHeader(int) { w.t.Fatal("a response status was written") }

type successResponse struct{}

// serveStrict runs an operation through the cancellation middleware and the
// strict error handler the way the generated strict handler composes them.
func serveStrict(w http.ResponseWriter, ctx context.Context, operationID string, logger *slog.Logger, result func() (any, error)) any {
	handler := callerCancellation(func(context.Context, http.ResponseWriter, *http.Request, any) (any, error) {
		return result()
	}, operationID)
	request := httptest.NewRequest(http.MethodGet, evaluationPath, nil).WithContext(ctx)
	response, err := handler(ctx, w, request, nil)
	if err != nil {
		strictErrorHandler(logger)(w, request, err)
		return nil
	}
	return response
}

func cancelledContext() context.Context {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	return ctx
}

func TestRouteEvaluationStaysSilentForADisconnectedCaller(t *testing.T) {
	tests := map[string]struct {
		result  func() (any, error)
		wantLog bool
	}{
		"cancelled work":         {result: func() (any, error) { return nil, fmt.Errorf("read: %w", context.Canceled) }},
		"completed response":     {result: func() (any, error) { return successResponse{}, nil }},
		"expired deadline":       {result: func() (any, error) { return nil, context.DeadlineExceeded }, wantLog: true},
		"operational failure":    {result: func() (any, error) { return nil, errors.New("database unavailable") }, wantLog: true},
		"deadline and cancelled": {result: func() (any, error) { return nil, errors.Join(context.Canceled, context.DeadlineExceeded) }, wantLog: true},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			var logs bytes.Buffer
			response := serveStrict(untouchedWriter{t}, cancelledContext(), routeEvaluationOperationID,
				slog.New(slog.NewJSONHandler(&logs, nil)), test.result)

			if response != nil {
				t.Fatalf("expected no response for a disconnected caller, got %#v", response)
			}
			if got := strings.Count(logs.String(), "\n"); got != map[bool]int{false: 0, true: 1}[test.wantLog] {
				t.Fatalf("expected log lines for wantLog=%v, got %q", test.wantLog, logs.String())
			}
			if strings.Contains(logs.String(), "database unavailable") {
				t.Fatalf("log reveals the cause: %s", logs.String())
			}
		})
	}
}

func TestRouteEvaluationAnswersDeadlineWithTheGenericError(t *testing.T) {
	tests := map[string]error{
		"deadline":               context.DeadlineExceeded,
		"wrapped deadline":       fmt.Errorf("evaluate: %w", context.DeadlineExceeded),
		"deadline and cancelled": errors.Join(context.Canceled, context.DeadlineExceeded),
		"internal cancellation":  context.Canceled,
		"operational failure":    errors.New("database unavailable"),
	}
	for name, failure := range tests {
		t.Run(name, func(t *testing.T) {
			var logs bytes.Buffer
			recorder := httptest.NewRecorder()
			serveStrict(recorder, context.Background(), routeEvaluationOperationID,
				slog.New(slog.NewJSONHandler(&logs, nil)), func() (any, error) { return nil, failure })

			assertGenericError(t, recorder)
			if got := strings.Count(logs.String(), "strict handler failure"); got != 1 {
				t.Fatalf("expected one failure log, got %q", logs.String())
			}
		})
	}
}

func TestRouteEvaluationPassesThroughAResponseForAConnectedCaller(t *testing.T) {
	response := serveStrict(untouchedWriter{t}, context.Background(), routeEvaluationOperationID, silentLogger(),
		func() (any, error) { return successResponse{}, nil })
	if response != (successResponse{}) {
		t.Fatalf("expected the operation's response, got %#v", response)
	}
}

func TestCallerCancellationLeavesOtherOperationsUnchanged(t *testing.T) {
	var logs bytes.Buffer
	recorder := httptest.NewRecorder()
	serveStrict(recorder, cancelledContext(), "GetRoute", slog.New(slog.NewJSONHandler(&logs, nil)),
		func() (any, error) { return nil, context.Canceled })

	assertGenericError(t, recorder)
	if got := strings.Count(logs.String(), "strict handler failure"); got != 1 {
		t.Fatalf("expected the existing single failure log, got %q", logs.String())
	}
}

func assertGenericError(t *testing.T, recorder *httptest.ResponseRecorder) {
	t.Helper()
	if recorder.Code != http.StatusInternalServerError || recorder.Header().Get("Cache-Control") != "no-store" ||
		strings.TrimSpace(recorder.Body.String()) != `{"status":"`+string(api.Error)+`"}` {
		t.Fatalf("expected the generic 500, got %d %v %q", recorder.Code, recorder.Header(), recorder.Body.String())
	}
}
