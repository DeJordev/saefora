package publicapi_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/getkin/kin-openapi/routers"
	"github.com/getkin/kin-openapi/routers/legacy"
	"github.com/google/uuid"

	"github.com/DeJordev/saefora/internal/forecast"
	"github.com/DeJordev/saefora/internal/hiking"
	"github.com/DeJordev/saefora/internal/hiking/targeteval"
	"github.com/DeJordev/saefora/internal/platform/app"
	"github.com/DeJordev/saefora/internal/platform/httpserver"
	"github.com/DeJordev/saefora/internal/routecatalog/publicroute"
	"github.com/DeJordev/saefora/internal/routeexperience/evaluate"
	"github.com/DeJordev/saefora/internal/routeexperience/publicapi"
)

// These tests drive the generated HTTP operation through the production API
// composition and the real evaluation use case. Only the route publication
// and the forecast evaluator are controlled fakes, so each stage can succeed,
// fail or be interrupted on demand.

var consultationInstant = time.Date(2026, 10, 2, 8, 15, 30, 500_000_000, time.UTC)

// operationStack serves the API with controlled route and forecast stages.
// Each stage receives its 1-based call number.
type operationStack struct {
	input    func(ctx context.Context, call int) (publicroute.EvaluationInput, error)
	check    func(ctx context.Context, call int) (publicroute.PublicationState, error)
	forecast func(ctx context.Context, request hiking.Request, clock func() time.Time) (hiking.Result, error)

	mu                                    sync.Mutex
	inputCalls, checkCalls, forecastCalls int
	logs                                  bytes.Buffer
}

func newOperationStack(points int, result *hiking.Result) *operationStack {
	return &operationStack{
		input: func(context.Context, int) (publicroute.EvaluationInput, error) {
			return operationInput(points, 241), nil
		},
		check: func(context.Context, int) (publicroute.PublicationState, error) {
			return publicroute.PublicationUnchanged, nil
		},
		forecast: func(context.Context, hiking.Request, func() time.Time) (hiking.Result, error) {
			return *result, nil
		},
	}
}

func operationInput(points, minutes int) publicroute.EvaluationInput {
	route := testRoute(points)
	route.IntendedDurationMinutes = minutes
	targets := make([]forecast.TargetRevisionID, points)
	for i := range targets {
		targets[i] = privateTargetRevision
	}
	return publicroute.EvaluationInput{Route: route, RevisionID: privateRevision, Targets: targets}
}

func (s *operationStack) GetEvaluationInput(ctx context.Context, _ uuid.UUID) (publicroute.EvaluationInput, error) {
	s.mu.Lock()
	s.inputCalls++
	call := s.inputCalls
	s.mu.Unlock()
	return s.input(ctx, call)
}

func (s *operationStack) CheckPublication(ctx context.Context, _ uuid.UUID, _ publicroute.RevisionID) (publicroute.PublicationState, error) {
	s.mu.Lock()
	s.checkCalls++
	call := s.checkCalls
	s.mu.Unlock()
	return s.check(ctx, call)
}

func (s *operationStack) evaluateForecast(ctx context.Context, request hiking.Request, clock func() time.Time) (hiking.Result, error) {
	s.mu.Lock()
	s.forecastCalls++
	s.mu.Unlock()
	return s.forecast(ctx, request, clock)
}

func (s *operationStack) handler(t *testing.T) http.Handler {
	t.Helper()
	logger := slog.New(slog.NewJSONHandler(&s.logs, nil))
	clock := func() time.Time { return consultationInstant }
	evaluations := publicapi.NewHandler(evaluate.NewUseCase(s, s.evaluateForecast, clock), testSigner(), logger)
	composed := app.NewHandlerWithEvaluation(readyChecker{}, publicroute.NewUseCase(absentRoutes{}, clock),
		publicroute.NewListUseCase(noRoutes{}, clock), evaluations)
	server, err := httpserver.New("127.0.0.1:0", composed, logger)
	if err != nil {
		t.Fatalf("assemble server: %v", err)
	}
	return server.Handler
}

type readyChecker struct{}

func (readyChecker) Ready(context.Context) error { return nil }

type absentRoutes struct{}

func (absentRoutes) ReadPublicRoute(context.Context, uuid.UUID, time.Time) (publicroute.Record, error) {
	return publicroute.Record{}, publicroute.ErrNotFound
}

type noRoutes struct{}

func (noRoutes) ListPublicRoutes(context.Context, publicroute.ListQuery, time.Time) ([]publicroute.SummaryRecord, error) {
	return nil, nil
}

func evaluationTarget() string { return "/api/v1/routes/" + routeID.String() + "/evaluation" }

// serve answers one request and checks the delivered response against the
// source contract's schema for its status.
func (s *operationStack) serve(t *testing.T, target string) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequest(http.MethodGet, target, nil)
	recorder := httptest.NewRecorder()
	s.handler(t).ServeHTTP(recorder, request)
	validateDelivered(t, request, recorder)
	return recorder
}

var contractRouter = func() routers.Router {
	loader := openapi3.NewLoader()
	loader.IsExternalRefsAllowed = false
	document, err := loader.LoadFromFile("../../../api/openapi.yaml")
	if err != nil {
		panic(err)
	}
	router, err := legacy.NewRouter(document)
	if err != nil {
		panic(err)
	}
	return router
}()

func validateDelivered(t *testing.T, request *http.Request, recorder *httptest.ResponseRecorder) {
	t.Helper()
	if got := recorder.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("Cache-Control = %q, want no-store", got)
	}
	route, params, err := contractRouter.FindRoute(request)
	if err != nil {
		t.Fatalf("find contract route: %v", err)
	}
	input := &openapi3filter.ResponseValidationInput{
		RequestValidationInput: &openapi3filter.RequestValidationInput{Request: request, PathParams: params, Route: route},
		Status:                 recorder.Code,
		Header:                 recorder.Header(),
		Options:                &openapi3filter.Options{IncludeResponseStatus: true},
	}
	input.SetBodyBytes(recorder.Body.Bytes())
	if err := openapi3filter.ValidateResponse(context.Background(), input); err != nil {
		t.Fatalf("delivered %d response violates the contract: %v\n%s", recorder.Code, err, recorder.Body)
	}
}

func decodeBody(t *testing.T, recorder *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var body map[string]any
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	return body
}

func (s *operationStack) logLines() int {
	return strings.Count(s.logs.String(), "\n")
}

// windowOf returns a window of category with evidence that agrees with it.
func windowOf(category hiking.Category, start int) hiking.Window {
	window := favorableWindow(start)
	switch category {
	case hiking.CategoryMixed, hiking.CategoryUnfavorable:
		window.Category = category
		window.Indicators[1].Category = category
		window.Indicators[1].WorstKnown = &category
		limit := *window.Indicators[1].WorstObservation
		limit.Category = category
		window.Indicators[1].WorstObservation = &limit
		window.LimitingCondition = &limit
	case hiking.CategoryIncomplete:
		window.Category = category
		window.Indicators[2] = hiking.IndicatorResult{Indicator: hiking.IndicatorTemperature, Category: category,
			Absences: []hiking.ConditionAbsence{{Indicator: hiking.IndicatorTemperature, PointOrder: 1, Instant: instant(start), Cause: hiking.CauseMissing}}}
	}
	return window
}

func candidateCategories(t *testing.T, body map[string]any) []string {
	t.Helper()
	var categories []string
	for _, candidate := range body["evaluation"].(map[string]any)["candidates"].([]any) {
		categories = append(categories, candidate.(map[string]any)["category"].(string))
	}
	return categories
}

func TestOperationAnswersReadyWithEveryCategory(t *testing.T) {
	stack := newOperationStack(3, testResult(3, windowOf(hiking.CategoryFavorable, 9), windowOf(hiking.CategoryMixed, 10),
		windowOf(hiking.CategoryUnfavorable, 11), windowOf(hiking.CategoryIncomplete, 12)))
	recorder := stack.serve(t, evaluationTarget())

	body := decodeBody(t, recorder)
	if recorder.Code != http.StatusOK || body["evaluation"].(map[string]any)["status"] != "ready" {
		t.Fatalf("got %d %s, want ready", recorder.Code, recorder.Body)
	}
	if got := strings.Join(candidateCategories(t, body), ","); got != "favorable,mixed,unfavorable,incomplete" {
		t.Fatalf("candidate categories = %s", got)
	}
	if body["publicationToken"] == "" || body["consultedAt"] != "2026-10-02T08:15:30.5Z" || body["evaluationDurationHours"] != float64(5) {
		t.Fatalf("top-level fields = %v", body)
	}
	if stack.logLines() != 0 {
		t.Fatalf("expected no log for a ready answer, got %s", stack.logs.String())
	}
}

func TestOperationAnswersReadyWithoutAFavorableCandidate(t *testing.T) {
	stack := newOperationStack(3, testResult(3, windowOf(hiking.CategoryUnfavorable, 9), windowOf(hiking.CategoryMixed, 10)))
	body := decodeBody(t, stack.serve(t, evaluationTarget()))
	if body["evaluation"].(map[string]any)["status"] != "ready" || strings.Join(candidateCategories(t, body), ",") != "unfavorable,mixed" {
		t.Fatalf("got %v, want ready without a favourable candidate", body["evaluation"])
	}
}

func TestOperationAnswersEveryMeteorologicalOutcome(t *testing.T) {
	tests := map[string]struct {
		result   *hiking.Result
		err      error
		want     string
		wantLogs int
	}{
		"no promoted run": {err: &targeteval.Error{Code: targeteval.CodeNoPromotedRun}, want: `{"status":"no_forecast","reason":"no_promoted_run"}`},
		"no horizon":      {result: emptyResult(3, hiking.EmptyNoHorizon), want: `{"status":"no_forecast","reason":"no_horizon"}`},
		"insufficient horizon": {result: emptyResult(3, hiking.EmptyHorizonShorterThanDuration),
			want: `{"status":"insufficient_horizon","reason":"horizon_shorter_than_duration"}`},
		"temporary failure": {err: errors.New(privateCause), want: `{"status":"temporary_failure"}`, wantLogs: 1},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			stack := newOperationStack(3, test.result)
			stack.forecast = func(context.Context, hiking.Request, func() time.Time) (hiking.Result, error) {
				if test.result == nil {
					return hiking.Result{}, test.err
				}
				return *test.result, nil
			}
			recorder := stack.serve(t, evaluationTarget())
			body := decodeBody(t, recorder)
			evaluation := body["evaluation"].(map[string]any)
			for key, value := range decodeJSON(t, test.want).(map[string]any) {
				if evaluation[key] != value {
					t.Fatalf("evaluation.%s = %v, want %v", key, evaluation[key], value)
				}
			}
			if body["route"].(map[string]any)["id"] != routeID.String() {
				t.Fatalf("route = %v, want the verified route", body["route"])
			}
			if stack.checkCalls != 1 || stack.logLines() != test.wantLogs {
				t.Fatalf("checks=%d logs=%q, want one final check and %d log lines", stack.checkCalls, stack.logs.String(), test.wantLogs)
			}
		})
	}
}

func TestOperationKeepsEmptyResultMetadata(t *testing.T) {
	stack := newOperationStack(3, emptyResult(3, hiking.EmptyNoHorizon))
	evaluation := decodeBody(t, stack.serve(t, evaluationTarget()))["evaluation"].(map[string]any)
	if evaluation["policyVersion"] != "hiking-v1" || evaluation["forecast"].(map[string]any)["model"] != "WRF" ||
		len(evaluation["points"].([]any)) != 3 || len(evaluation["candidates"].([]any)) != 0 {
		t.Fatalf("no horizon evaluation = %v, want its run, points and no candidates", evaluation)
	}
}

func TestOperationAnswersUnsupportedDurationWithoutReadingTheForecast(t *testing.T) {
	stack := newOperationStack(3, nil)
	stack.input = func(context.Context, int) (publicroute.EvaluationInput, error) { return operationInput(3, 781), nil }
	stack.forecast = func(context.Context, hiking.Request, func() time.Time) (hiking.Result, error) {
		t.Fatal("read the forecast for an unsupported duration")
		return hiking.Result{}, nil
	}
	body := decodeBody(t, stack.serve(t, evaluationTarget()))

	if body["evaluationDurationHours"] != float64(14) || body["route"].(map[string]any)["intendedDurationMinutes"] != float64(781) {
		t.Fatalf("body = %v, want 14 hours from 781 minutes", body)
	}
	assertJSON(t, "evaluation", body["evaluation"], `{"status":"unsupported_duration","maximumDurationHours":12}`)
	if stack.checkCalls != 1 {
		t.Fatalf("final publication checks = %d, want 1", stack.checkCalls)
	}
}

func TestOperationAnswersWholeOperationFailures(t *testing.T) {
	tests := map[string]struct {
		input    func(context.Context, int) (publicroute.EvaluationInput, error)
		check    func(context.Context, int) (publicroute.PublicationState, error)
		status   int
		body     string
		wantLogs int
	}{
		"absent route": {
			input: func(context.Context, int) (publicroute.EvaluationInput, error) {
				return publicroute.EvaluationInput{}, publicroute.ErrNotFound
			},
			status: http.StatusNotFound, body: `{"code":"not_found"}`,
		},
		"withdrawn before the final check": {
			check: func(context.Context, int) (publicroute.PublicationState, error) {
				return publicroute.PublicationUnavailable, nil
			},
			status: http.StatusNotFound, body: `{"code":"not_found"}`,
		},
		"replaced twice": {
			check: func(context.Context, int) (publicroute.PublicationState, error) {
				return publicroute.PublicationReplaced, nil
			},
			status: http.StatusServiceUnavailable, body: `{"status":"unavailable"}`, wantLogs: 1,
		},
		"route read failure": {
			input: func(context.Context, int) (publicroute.EvaluationInput, error) {
				return publicroute.EvaluationInput{}, errors.New(privateCause)
			},
			status: http.StatusInternalServerError, body: `{"status":"error"}`, wantLogs: 1,
		},
		"final check failure": {
			check:  func(context.Context, int) (publicroute.PublicationState, error) { return 0, errors.New(privateCause) },
			status: http.StatusInternalServerError, body: `{"status":"error"}`, wantLogs: 1,
		},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			stack := newOperationStack(3, testResult(3, favorableWindow(9)))
			if test.input != nil {
				stack.input = test.input
			}
			if test.check != nil {
				stack.check = test.check
			}
			recorder := stack.serve(t, evaluationTarget())
			if recorder.Code != test.status || strings.TrimSpace(recorder.Body.String()) != test.body {
				t.Fatalf("got %d %s, want %d %s", recorder.Code, recorder.Body, test.status, test.body)
			}
			if stack.logLines() != test.wantLogs {
				t.Fatalf("expected %d log lines, got %q", test.wantLogs, stack.logs.String())
			}
		})
	}
}

func TestOperationRetriesAReplacementOnce(t *testing.T) {
	stack := newOperationStack(3, testResult(3, favorableWindow(9)))
	stack.check = func(_ context.Context, call int) (publicroute.PublicationState, error) {
		if call == 1 {
			return publicroute.PublicationReplaced, nil
		}
		return publicroute.PublicationUnchanged, nil
	}
	recorder := stack.serve(t, evaluationTarget())
	if recorder.Code != http.StatusOK || stack.inputCalls != 2 || stack.forecastCalls != 2 || stack.checkCalls != 2 {
		t.Fatalf("got %d after %d inputs, %d forecasts and %d checks; want 200 after one retry",
			recorder.Code, stack.inputCalls, stack.forecastCalls, stack.checkCalls)
	}
}

func TestOperationPreservesExistingOperations(t *testing.T) {
	stack := newOperationStack(3, testResult(3, favorableWindow(9)))
	tests := map[string]int{
		"/api/v1/health/live":                http.StatusOK,
		"/api/v1/health/ready":               http.StatusOK,
		"/api/v1/routes":                     http.StatusOK,
		"/api/v1/routes/" + routeID.String(): http.StatusNotFound,
		"/api/v1/routes?limit=0":             http.StatusBadRequest,
	}
	for target, status := range tests {
		t.Run(target, func(t *testing.T) {
			if recorder := stack.serve(t, target); recorder.Code != status {
				t.Fatalf("got %d %s, want %d", recorder.Code, recorder.Body, status)
			}
		})
	}
	if stack.inputCalls+stack.checkCalls+stack.forecastCalls != 0 {
		t.Fatal("another operation reached route evaluation")
	}
}
