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

// evaluationBudget bounds one whole evaluation, including its single retry.
const evaluationBudget = 5 * time.Second

// errReplaced marks an attempt whose revision was replaced before its check.
var errReplaced = errors.New("route publication replaced")

// UseCase evaluates published routes.
type UseCase struct {
	routes    routeexperience.RoutePublication
	evaluator routeexperience.HikingEvaluator
	now       func() time.Time
	// withBudget derives the operation context; tests replace it to observe
	// or expire the budget without waiting.
	withBudget func(context.Context, time.Duration) (context.Context, context.CancelFunc)
}

// NewUseCase returns a UseCase that samples the consultation instant from now
// once per evaluation and bounds each evaluation by five seconds or by the
// caller's earlier deadline.
func NewUseCase(routes routeexperience.RoutePublication, evaluator routeexperience.HikingEvaluator, now func() time.Time) *UseCase {
	return &UseCase{routes: routes, evaluator: evaluator, now: now, withBudget: context.WithTimeout}
}

// Evaluate returns routeID's current published revision with the evaluation
// of its points. Meteorological outcomes are statuses of a successful result;
// an unavailable route, a publication that keeps changing, a route read
// failure, cancellation and deadlines are errors without any route data.
//
// A publication replaced during the first attempt discards everything and is
// retried once under the same budget and consultation instant. Cancellation
// and deadlines wrap the context's errors and, for an expired budget, also
// context.DeadlineExceeded; they take precedence over every other outcome.
func (u *UseCase) Evaluate(ctx context.Context, routeID uuid.UUID) (routeexperience.RouteEvaluation, error) {
	ctx, cancel := u.withBudget(ctx, evaluationBudget)
	defer cancel()
	if err := interrupted(ctx); err != nil {
		return routeexperience.RouteEvaluation{}, err
	}
	consultedAt := u.now().UTC()
	for range 2 {
		result, err := u.attempt(ctx, routeID, consultedAt)
		if !errors.Is(err, errReplaced) {
			return result, err
		}
	}
	return routeexperience.RouteEvaluation{}, routeexperience.ErrPublicationChanged
}

// attempt reads one coherent input, evaluates it and returns it only if a
// later check finds the same revision still published and the context live.
func (u *UseCase) attempt(ctx context.Context, routeID uuid.UUID, consultedAt time.Time) (routeexperience.RouteEvaluation, error) {
	input, err := u.routes.GetEvaluationInput(ctx, routeID)
	if err := firstFailure(ctx, err); err != nil {
		return routeexperience.RouteEvaluation{}, err
	}
	result, err := u.evaluateInput(ctx, input, consultedAt)
	if err := firstFailure(ctx, err); err != nil {
		return routeexperience.RouteEvaluation{}, err
	}
	state, err := u.routes.CheckPublication(ctx, routeID, input.RevisionID)
	if err := firstFailure(ctx, err); err != nil {
		return routeexperience.RouteEvaluation{}, err
	}
	switch state {
	case publicroute.PublicationUnchanged:
		return result, nil
	case publicroute.PublicationReplaced:
		return routeexperience.RouteEvaluation{}, errReplaced
	case publicroute.PublicationUnavailable:
		return routeexperience.RouteEvaluation{}, routeexperience.ErrRouteUnavailable
	default:
		return routeexperience.RouteEvaluation{}, fmt.Errorf("%w: unknown publication state %d", routeexperience.ErrRouteRead, state)
	}
}

// firstFailure reports interruption before any route outcome, so a call
// that failed or succeeded after cancellation never counts.
func firstFailure(ctx context.Context, err error) error {
	if stop := interrupted(ctx); stop != nil {
		return stop
	}
	switch {
	case err == nil:
		return nil
	case errors.Is(err, publicroute.ErrNotFound):
		return routeexperience.ErrRouteUnavailable
	case errors.Is(err, routeexperience.ErrRouteRead):
		return err
	default:
		return fmt.Errorf("%w: %w", routeexperience.ErrRouteRead, err)
	}
}

// interrupted returns the context's error together with its cause when the
// cause differs, such as an expired budget cancelled with a cause.
func interrupted(ctx context.Context) error {
	err := ctx.Err()
	if err == nil {
		return nil
	}
	if cause := context.Cause(ctx); cause != nil && !errors.Is(err, cause) {
		return fmt.Errorf("evaluate route: %w: %w", err, cause)
	}
	return fmt.Errorf("evaluate route: %w", err)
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
