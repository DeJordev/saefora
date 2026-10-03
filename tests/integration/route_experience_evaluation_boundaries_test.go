//go:build integration

package integration_test

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"time"

	"testing"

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
