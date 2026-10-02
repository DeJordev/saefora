// Package evaluate evaluates one published route: it reads the route's
// coherent evaluation input, evaluates all its points with the monitored
// hiking evaluator and returns the pair only if a fresh publication check
// confirms the same revision is still current.
package evaluate

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/DeJordev/saefora/internal/hiking"
	"github.com/DeJordev/saefora/internal/hiking/targeteval"
	"github.com/DeJordev/saefora/internal/routecatalog/publicroute"
	"github.com/DeJordev/saefora/internal/routeexperience"
)

// UseCase evaluates published routes.
type UseCase struct {
	routes    routeexperience.RoutePublication
	evaluator routeexperience.HikingEvaluator
	now       func() time.Time
}

// NewUseCase returns a UseCase that samples the consultation instant from now
// once per evaluation.
func NewUseCase(routes routeexperience.RoutePublication, evaluator routeexperience.HikingEvaluator, now func() time.Time) *UseCase {
	return &UseCase{routes: routes, evaluator: evaluator, now: now}
}

// Evaluate returns routeID's current published revision with the evaluation
// of its points. Meteorological outcomes are statuses of a successful result;
// an unavailable route, a publication that keeps changing, a route read
// failure, cancellation and deadlines are errors without any route data.
func (u *UseCase) Evaluate(ctx context.Context, routeID uuid.UUID) (routeexperience.RouteEvaluation, error) {
	consultedAt := u.now().UTC()
	result, state, err := u.attempt(ctx, routeID, consultedAt)
	if err != nil {
		return routeexperience.RouteEvaluation{}, err
	}
	switch state {
	case publicroute.PublicationUnchanged:
		return result, nil
	case publicroute.PublicationReplaced:
		return routeexperience.RouteEvaluation{}, routeexperience.ErrPublicationChanged
	case publicroute.PublicationUnavailable:
		return routeexperience.RouteEvaluation{}, routeexperience.ErrRouteUnavailable
	default:
		return routeexperience.RouteEvaluation{}, fmt.Errorf("%w: unknown publication state %d", routeexperience.ErrRouteRead, state)
	}
}

// attempt reads one coherent input, evaluates it and checks its publication
// afterwards. The result is meaningful only when the state is unchanged.
func (u *UseCase) attempt(ctx context.Context, routeID uuid.UUID, consultedAt time.Time) (routeexperience.RouteEvaluation, publicroute.PublicationState, error) {
	input, err := u.routes.GetEvaluationInput(ctx, routeID)
	if errors.Is(err, publicroute.ErrNotFound) {
		return routeexperience.RouteEvaluation{}, 0, routeexperience.ErrRouteUnavailable
	}
	if err != nil {
		return routeexperience.RouteEvaluation{}, 0, fmt.Errorf("%w: %w", routeexperience.ErrRouteRead, err)
	}
	result, err := u.evaluateInput(ctx, input, consultedAt)
	if err != nil {
		return routeexperience.RouteEvaluation{}, 0, err
	}
	state, err := u.routes.CheckPublication(ctx, routeID, input.RevisionID)
	if err != nil {
		return routeexperience.RouteEvaluation{}, 0, fmt.Errorf("%w: %w", routeexperience.ErrRouteRead, err)
	}
	return result, state, nil
}

func (u *UseCase) evaluateInput(ctx context.Context, input publicroute.EvaluationInput, consultedAt time.Time) (routeexperience.RouteEvaluation, error) {
	minutes := input.Route.IntendedDurationMinutes
	if minutes <= 0 || len(input.Targets) != len(input.Route.Points) {
		return routeexperience.RouteEvaluation{}, fmt.Errorf("%w: evaluation input breaks its invariants", routeexperience.ErrRouteRead)
	}
	result := routeexperience.RouteEvaluation{Route: input.Route, RevisionID: input.RevisionID,
		ConsultedAt: consultedAt, EvaluationDurationHours: evaluationDurationHours(minutes)}
	if result.EvaluationDurationHours > routeexperience.MaxEvaluationDurationHours {
		result.Evaluation = routeexperience.Evaluation{Status: routeexperience.StatusUnsupportedDuration}
		return result, nil
	}
	request := evaluatorRequest(input, result.EvaluationDurationHours)
	evaluation, err := u.evaluator(ctx, request, func() time.Time { return consultedAt })
	result.Evaluation = classify(evaluation, err)
	return result, nil
}

// evaluationDurationHours rounds minutes up to whole hours without the
// overflow minutes+59 could cause.
func evaluationDurationHours(minutes int) int {
	hours := minutes / 60
	if minutes%60 != 0 {
		hours++
	}
	return hours
}

// evaluatorRequest keeps every editorial point, in order, with its own
// altitude and target; points may share a target.
func evaluatorRequest(input publicroute.EvaluationInput, hours int) hiking.Request {
	request := hiking.Request{Duration: hiking.Hours(hours), Points: make([]hiking.PointRequest, len(input.Targets))}
	for i, target := range input.Targets {
		request.Points[i] = hiking.PointRequest{Source: hiking.SourceTargetRevision,
			TargetRevision: hiking.TargetRevisionID(target), Altitude: input.Route.Points[i].AltitudeMeters}
	}
	return request
}

// classify maps the evaluator outcome to a status. Every failure other than a
// missing promoted run is an integration or archive defect, not weather.
func classify(result hiking.Result, err error) routeexperience.Evaluation {
	var readError *targeteval.Error
	switch {
	case errors.As(err, &readError) && readError.Code == targeteval.CodeNoPromotedRun:
		return routeexperience.Evaluation{Status: routeexperience.StatusNoForecast, Reason: routeexperience.ReasonNoPromotedRun}
	case err != nil:
		return routeexperience.Evaluation{Status: routeexperience.StatusTemporaryFailure, Cause: err}
	case result.EmptyReason == hiking.EmptyNoHorizon:
		return routeexperience.Evaluation{Status: routeexperience.StatusNoForecast, Reason: routeexperience.ReasonNoHorizon, Result: &result}
	case result.EmptyReason == hiking.EmptyHorizonShorterThanDuration:
		return routeexperience.Evaluation{Status: routeexperience.StatusInsufficientHorizon,
			Reason: routeexperience.ReasonHorizonShorterThanDuration, Result: &result}
	default:
		return routeexperience.Evaluation{Status: routeexperience.StatusReady, Result: &result}
	}
}
