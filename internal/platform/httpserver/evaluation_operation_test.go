package httpserver

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"

	api "github.com/DeJordev/saefora/internal/generated"
	"github.com/DeJordev/saefora/internal/routecatalog/publicroute"
	"github.com/DeJordev/saefora/internal/routeexperience"
	"github.com/DeJordev/saefora/internal/routeexperience/publicapi"
	"github.com/DeJordev/saefora/internal/routeexperience/publicationtoken"
)

// The existing transport test handlers answer the route evaluation operation
// like their other operations.

func (healthyHandler) GetRouteEvaluation(context.Context, api.GetRouteEvaluationRequestObject) (api.GetRouteEvaluationResponseObject, error) {
	return api.GetRouteEvaluation404JSONResponse{NotFoundJSONResponse: api.NotFoundJSONResponse{
		Body:    api.ApiError{Code: api.ApiErrorCodeNotFound},
		Headers: api.NotFoundResponseHeaders{CacheControl: cacheControlNoStore},
	}}, nil
}

func (strictFailureHandler) GetRouteEvaluation(context.Context, api.GetRouteEvaluationRequestObject) (api.GetRouteEvaluationResponseObject, error) {
	return nil, errors.New("database unavailable")
}

func (invalidResponseHandler) GetRouteEvaluation(context.Context, api.GetRouteEvaluationRequestObject) (api.GetRouteEvaluationResponseObject, error) {
	return nil, nil
}

// evaluationOperationHandler serves health and routes like healthyHandler and
// route evaluation through the route experience adapter.
type evaluationOperationHandler struct {
	healthyHandler
	evaluations publicapi.Handler
}

func (h evaluationOperationHandler) GetRouteEvaluation(ctx context.Context, request api.GetRouteEvaluationRequestObject) (api.GetRouteEvaluationResponseObject, error) {
	return h.evaluations.GetRouteEvaluation(ctx, request)
}

type evaluatorFunc func(context.Context, uuid.UUID) (routeexperience.RouteEvaluation, error)

func (f evaluatorFunc) Evaluate(ctx context.Context, id uuid.UUID) (routeexperience.RouteEvaluation, error) {
	return f(ctx, id)
}

const evaluatedRoute = "6f1d2c1e-8a8c-4c47-9f61-5d1c8c2a6b10"

func serveEvaluation(t *testing.T, ctx context.Context, target string, evaluator evaluatorFunc, w http.ResponseWriter) {
	t.Helper()
	var key [publicationtoken.KeySize]byte
	handler := evaluationOperationHandler{evaluations: publicapi.NewHandler(evaluator, publicationtoken.NewSigner(key), silentLogger())}
	mustNewServer(t, "127.0.0.1:0", handler, silentLogger()).Handler.ServeHTTP(w,
		httptest.NewRequest(http.MethodGet, target, nil).WithContext(ctx))
}

func temporaryFailure(_ context.Context, id uuid.UUID) (routeexperience.RouteEvaluation, error) {
	return routeexperience.RouteEvaluation{
		Route:                   routeexperienceRoute(id),
		RevisionID:              1,
		EvaluationDurationHours: 1,
		Evaluation:              routeexperience.Evaluation{Status: routeexperience.StatusTemporaryFailure},
	}, nil
}

func routeexperienceRoute(id uuid.UUID) publicroute.Route {
	return publicroute.Route{ID: id, IntendedDurationMinutes: 60}
}

func TestRouteEvaluationIsServedThroughTheGeneratedRouter(t *testing.T) {
	var evaluated uuid.UUID
	recorder := httptest.NewRecorder()
	serveEvaluation(t, context.Background(), "/api/v1/routes/"+evaluatedRoute+"/evaluation",
		func(ctx context.Context, id uuid.UUID) (routeexperience.RouteEvaluation, error) {
			evaluated = id
			return temporaryFailure(ctx, id)
		}, recorder)

	if recorder.Code != http.StatusOK || recorder.Header().Get("Cache-Control") != "no-store" ||
		recorder.Header().Get("Content-Type") != "application/json" || !strings.Contains(recorder.Body.String(), `"status":"temporary_failure"`) {
		t.Fatalf("got %d %v %s, want the evaluated response", recorder.Code, recorder.Header(), recorder.Body)
	}
	if evaluated.String() != evaluatedRoute {
		t.Fatalf("evaluated route %s, want %s", evaluated, evaluatedRoute)
	}
}

func TestRouteEvaluationMapsWholeOperationOutcomes(t *testing.T) {
	tests := map[string]struct {
		err      error
		status   int
		wantBody string
	}{
		"unavailable route":   {routeexperience.ErrRouteUnavailable, http.StatusNotFound, `{"code":"not_found"}`},
		"publication changed": {routeexperience.ErrPublicationChanged, http.StatusServiceUnavailable, `{"status":"unavailable"}`},
		"route read failure":  {routeexperience.ErrRouteRead, http.StatusInternalServerError, `{"status":"error"}`},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			serveEvaluation(t, context.Background(), "/api/v1/routes/"+evaluatedRoute+"/evaluation",
				func(context.Context, uuid.UUID) (routeexperience.RouteEvaluation, error) {
					return routeexperience.RouteEvaluation{}, test.err
				}, recorder)
			if recorder.Code != test.status || recorder.Header().Get("Cache-Control") != "no-store" ||
				strings.TrimSpace(recorder.Body.String()) != test.wantBody {
				t.Fatalf("got %d %v %q, want %d %s", recorder.Code, recorder.Header(), recorder.Body, test.status, test.wantBody)
			}
		})
	}
}

func TestRouteEvaluationRefusesQueriesAndMalformedIDsBeforeEvaluating(t *testing.T) {
	for _, target := range []string{
		"/api/v1/routes/" + evaluatedRoute + "/evaluation?date=2026-10-02",
		"/api/v1/routes/" + evaluatedRoute + "/evaluation?a=1&a=2",
		"/api/v1/routes/not-a-uuid/evaluation",
		"/api/v1/routes/not-a-uuid/evaluation?date=x",
	} {
		t.Run(target, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			serveEvaluation(t, context.Background(), target, func(context.Context, uuid.UUID) (routeexperience.RouteEvaluation, error) {
				t.Fatal("evaluated a refused request")
				return routeexperience.RouteEvaluation{}, nil
			}, recorder)
			assertInvalidRequest(t, recorder)
		})
	}
}

func TestRouteEvaluationWritesNothingForADisconnectedCaller(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	serveEvaluation(t, ctx, "/api/v1/routes/"+evaluatedRoute+"/evaluation",
		func(ctx context.Context, id uuid.UUID) (routeexperience.RouteEvaluation, error) {
			cancel()
			return temporaryFailure(ctx, id)
		}, untouchedWriter{t})
}

func TestRouteEvaluationAnswersAnExpiredDeadlineWithTheGenericError(t *testing.T) {
	recorder := httptest.NewRecorder()
	serveEvaluation(t, context.Background(), "/api/v1/routes/"+evaluatedRoute+"/evaluation",
		func(context.Context, uuid.UUID) (routeexperience.RouteEvaluation, error) {
			return routeexperience.RouteEvaluation{}, context.DeadlineExceeded
		}, recorder)
	assertGenericError(t, recorder)
}

func TestNewStillLeavesOtherMethodsOnTheEvaluationPathToTheGeneratedRouter(t *testing.T) {
	recorder := httptest.NewRecorder()
	mustNewServer(t, "127.0.0.1:0", healthyHandler{}, slog.New(slog.DiscardHandler)).Handler.ServeHTTP(recorder,
		httptest.NewRequest(http.MethodPost, "/api/v1/routes/"+evaluatedRoute+"/evaluation", nil))
	if recorder.Code != http.StatusMethodNotAllowed {
		t.Fatalf("POST answered %d, want the generated router's 405", recorder.Code)
	}
}
