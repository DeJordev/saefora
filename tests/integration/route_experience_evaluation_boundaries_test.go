//go:build integration

package integration_test

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	forecastpostgres "github.com/DeJordev/saefora/internal/forecast/postgres"
	"github.com/DeJordev/saefora/internal/hiking"
	"github.com/DeJordev/saefora/internal/hiking/targeteval"
	"github.com/DeJordev/saefora/internal/platform/app"
	"github.com/DeJordev/saefora/internal/platform/httpserver"
	routepostgres "github.com/DeJordev/saefora/internal/routecatalog/postgres"
	"github.com/DeJordev/saefora/internal/routecatalog/publicroute"
	"github.com/DeJordev/saefora/internal/routeexperience"
	"github.com/DeJordev/saefora/internal/routeexperience/evaluate"
	evaluationapi "github.com/DeJordev/saefora/internal/routeexperience/publicapi"
	"github.com/DeJordev/saefora/internal/routeexperience/publicationtoken"
)

// evaluationStages places test actions between the real stages of a route
// evaluation. Every hook runs synchronously in the request's goroutine before
// the real call it precedes, which still runs; faults replace a real result
// only after it was produced.
type evaluationStages struct {
	// beforeEvaluate runs before each real forecast evaluation; call counts
	// attempts from 1.
	beforeEvaluate func(ctx context.Context, call int)
	// evaluatorFault replaces the error of every real evaluation.
	evaluatorFault error
	// beforeCheck runs before each real final publication check.
	beforeCheck func(ctx context.Context, call int)
	// checkFault may replace the outcome of a successful real check.
	checkFault func(call int) error
	// beforeAnswer runs after a successful use case, before projection.
	beforeAnswer func(ctx context.Context)

	evaluations []evaluatorCall
	checks      int
}

// evaluatorCall is what one real forecast evaluation received.
type evaluatorCall struct {
	deadline    time.Time
	consultedAt time.Time
	targets     []hiking.TargetRevisionID
}

func (s *evaluationStages) evaluator(series *forecastpostgres.SeriesReader) routeexperience.HikingEvaluator {
	return func(ctx context.Context, request hiking.Request, clock func() time.Time) (hiking.Result, error) {
		deadline, _ := ctx.Deadline()
		call := evaluatorCall{deadline: deadline, consultedAt: clock()}
		for _, point := range request.Points {
			call.targets = append(call.targets, point.TargetRevision)
		}
		s.evaluations = append(s.evaluations, call)
		if s.beforeEvaluate != nil {
			s.beforeEvaluate(ctx, len(s.evaluations))
		}
		result, err := targeteval.Evaluate(ctx, request, series, clock)
		if s.evaluatorFault != nil {
			return result, s.evaluatorFault
		}
		return result, err
	}
}

// stagedPublication is the real route publication with stage hooks.
type stagedPublication struct {
	routes routeexperience.RoutePublication
	stages *evaluationStages
}

func (p stagedPublication) GetEvaluationInput(ctx context.Context, routeID uuid.UUID) (publicroute.EvaluationInput, error) {
	return p.routes.GetEvaluationInput(ctx, routeID)
}

func (p stagedPublication) CheckPublication(ctx context.Context, routeID uuid.UUID, expected publicroute.RevisionID) (publicroute.PublicationState, error) {
	p.stages.checks++
	if p.stages.beforeCheck != nil {
		p.stages.beforeCheck(ctx, p.stages.checks)
	}
	state, err := p.routes.CheckPublication(ctx, routeID, expected)
	if err == nil && p.stages.checkFault != nil {
		if fault := p.stages.checkFault(p.stages.checks); fault != nil {
			return 0, fault
		}
	}
	return state, err
}

// answeringEvaluator runs beforeAnswer once the real use case succeeded.
type answeringEvaluator struct {
	evaluations *evaluate.UseCase
	stages      *evaluationStages
}

func (e answeringEvaluator) Evaluate(ctx context.Context, routeID uuid.UUID) (routeexperience.RouteEvaluation, error) {
	result, err := e.evaluations.Evaluate(ctx, routeID)
	if err == nil && e.stages.beforeAnswer != nil {
		e.stages.beforeAnswer(ctx)
	}
	return result, err
}

// stagedEvaluationAPI serves the generated API composed as in production
// over pool, with stages between the real calls. Eligibility is judged at
// *eligibleAt, or at the wall clock when it is nil; the consultation instant
// is consultedAt.
func stagedEvaluationAPI(t *testing.T, pool *pgxpool.Pool, consultedAt time.Time, eligibleAt *time.Time, stages *evaluationStages, logs *bytes.Buffer) http.Handler {
	t.Helper()
	store := routepostgres.NewStore(pool)
	eligibility := func() time.Time {
		if eligibleAt == nil {
			return time.Now()
		}
		return *eligibleAt
	}
	routes := stagedPublication{routes: publicroute.NewEvaluationUseCase(store, eligibility), stages: stages}
	evaluations := evaluate.NewUseCase(routes, stages.evaluator(forecastpostgres.NewSeriesReader(pool)), func() time.Time { return consultedAt })
	logger := slog.New(slog.NewTextHandler(logs, nil))
	handler := app.NewHandlerWithEvaluation(alwaysReady{}, publicroute.NewUseCase(store, time.Now), publicroute.NewListUseCase(store, time.Now),
		evaluationapi.NewHandler(answeringEvaluator{evaluations: evaluations, stages: stages}, publicationtoken.NewSigner(signingKey(t)), logger))
	server, err := httpserver.New("", handler, logger)
	if err != nil {
		t.Fatalf("create API server: %v", err)
	}
	return server.Handler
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

// serveEvaluationWithin requests routeID's evaluation under ctx into w.
func serveEvaluationWithin(ctx context.Context, api http.Handler, routeID uuid.UUID, w http.ResponseWriter) *http.Request {
	request := httptest.NewRequest(http.MethodGet, "/api/v1/routes/"+routeID.String()+"/evaluation", nil).WithContext(ctx)
	api.ServeHTTP(w, request)
	return request
}

// assertGenericDeadlineError requires the contract's generic 500 and one
// log line naming neither the route nor the request.
func assertGenericDeadlineError(t *testing.T, name string, request *http.Request, recorder *httptest.ResponseRecorder, logs *bytes.Buffer) {
	t.Helper()
	validateEvaluationResponse(t, request, recorder.Code, recorder.Header(), recorder.Body.Bytes())
	if recorder.Code != http.StatusInternalServerError {
		t.Errorf("%s: %d %s, want the generic 500", name, recorder.Code, recorder.Body)
	}
	if lines := strings.Count(logs.String(), "\n"); lines != 1 || strings.Contains(logs.String(), "/api/") {
		t.Errorf("%s: logs %q, want one line without the request", name, logs.String())
	}
}

func TestRouteExperienceEvaluationBoundaries_BoundsPoolAcquisition(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool := occupiedPublicDetailPool(t, ctx)
	routeID := uuid.New()

	t.Run("request deadline", func(t *testing.T) {
		var logs bytes.Buffer
		api := stagedEvaluationAPI(t, pool, time.Now(), nil, &evaluationStages{}, &logs)
		requestCtx, stop := context.WithTimeout(ctx, 200*time.Millisecond)
		defer stop()
		recorder := httptest.NewRecorder()
		assertGenericDeadlineError(t, "request deadline", serveEvaluationWithin(requestCtx, api, routeID, recorder), recorder, &logs)
	})
	t.Run("caller cancellation", func(t *testing.T) {
		var logs bytes.Buffer
		api := stagedEvaluationAPI(t, pool, time.Now(), nil, &evaluationStages{}, &logs)
		requestCtx, stop := context.WithCancel(ctx)
		defer stop()
		timer := time.AfterFunc(200*time.Millisecond, stop)
		defer timer.Stop()
		serveEvaluationWithin(requestCtx, api, routeID, untouchedWriter{t})
		if logs.Len() != 0 {
			t.Errorf("a cancelled caller logged %q", logs.String())
		}
	})
	t.Run("owned five-second budget", func(t *testing.T) {
		var logs bytes.Buffer
		api := stagedEvaluationAPI(t, pool, time.Now(), nil, &evaluationStages{}, &logs)
		started := time.Now()
		recorder := httptest.NewRecorder()
		request := serveEvaluationWithin(ctx, api, routeID, recorder)
		if elapsed := time.Since(started); elapsed < 5*time.Second || elapsed > 7*time.Second {
			t.Errorf("answered after %v, want the five-second budget", elapsed)
		}
		assertGenericDeadlineError(t, "owned budget", request, recorder, &logs)
	})
}

// interruptionStage is a stage at which a request is interrupted.
type interruptionStage struct {
	name string
	// retry interrupts the second evaluation of a route replaced during its
	// first one.
	retry bool
	// checks is how many final checks may run before the interruption wins.
	checks int
	place  func(s *evaluationStages, interrupt func(context.Context))
}

var interruptionStages = []interruptionStage{
	{"forecast", false, 0, func(s *evaluationStages, interrupt func(context.Context)) {
		s.beforeEvaluate = func(ctx context.Context, _ int) { interrupt(ctx) }
	}},
	{"final check", false, 1, func(s *evaluationStages, interrupt func(context.Context)) {
		s.beforeCheck = func(ctx context.Context, _ int) { interrupt(ctx) }
	}},
	{"retry", true, 1, func(s *evaluationStages, interrupt func(context.Context)) {
		s.beforeEvaluate = func(ctx context.Context, call int) {
			if call == 2 {
				interrupt(ctx)
			}
		}
	}},
	{"before the answer", false, 1, func(s *evaluationStages, interrupt func(context.Context)) { s.beforeAnswer = interrupt }},
}

// stagesFor places interrupt at stage of routeID's evaluation, replacing a
// retried route with its revision 2 during the first evaluation.
func stagesFor(t *testing.T, f stagingFixture, stage interruptionStage, routeID uuid.UUID, interrupt func(context.Context)) *evaluationStages {
	stages := &evaluationStages{}
	stage.place(stages, interrupt)
	if stage.retry {
		interrupted := stages.beforeEvaluate
		stages.beforeEvaluate = func(ctx context.Context, call int) {
			if call == 1 {
				f.replaceWith(t, routeID, 2)
			}
			interrupted(ctx, call)
		}
	}
	return stages
}

func TestRouteExperienceEvaluationBoundaries_StopsAtEveryStage(t *testing.T) {
	f := newStagingFixture(t)
	routeID, targets := f.publishEvaluatedRoute(t, 14, 180)
	retries := []replaceablePublication{f.publishReplaceableRoute(t, 15), f.publishReplaceableRoute(t, 16)}
	start := promoteEvaluationRun(t, f.pool, 5, uniqueTargets(targets, retries[0].first, retries[0].second, retries[1].first, retries[1].second)...)

	for _, stage := range interruptionStages {
		cancelled, expired := routeID, routeID
		if stage.retry {
			cancelled, expired = retries[0].routeID, retries[1].routeID
		}
		assertCancelledAt(t, f, start, stage, cancelled)
		assertDeadlineAt(t, f, start, stage, expired)
	}
}

func assertCancelledAt(t *testing.T, f stagingFixture, start time.Time, stage interruptionStage, routeID uuid.UUID) {
	t.Helper()
	requestCtx, cancel := context.WithCancel(context.Background())
	defer cancel()
	stages := stagesFor(t, f, stage, routeID, func(context.Context) { cancel() })
	var logs bytes.Buffer
	serveEvaluationWithin(requestCtx, stagedEvaluationAPI(t, f.pool, start, nil, stages, &logs), routeID, untouchedWriter{t})
	if logs.Len() != 0 || stages.checks != stage.checks {
		t.Errorf("cancelled at %s: %d final checks, logged %q; want %d and no logs", stage.name, stages.checks, logs.String(), stage.checks)
	}
}

func assertDeadlineAt(t *testing.T, f stagingFixture, start time.Time, stage interruptionStage, routeID uuid.UUID) {
	t.Helper()
	requestCtx, cancel := context.WithTimeout(context.Background(), 1500*time.Millisecond)
	defer cancel()
	stages := stagesFor(t, f, stage, routeID, func(ctx context.Context) { <-ctx.Done() })
	var logs bytes.Buffer
	recorder := httptest.NewRecorder()
	request := serveEvaluationWithin(requestCtx, stagedEvaluationAPI(t, f.pool, start, nil, stages, &logs), routeID, recorder)
	assertGenericDeadlineError(t, "deadline at "+stage.name, request, recorder, &logs)
	if stages.checks != stage.checks {
		t.Errorf("deadline at %s: %d final checks, want %d", stage.name, stages.checks, stage.checks)
	}
}
