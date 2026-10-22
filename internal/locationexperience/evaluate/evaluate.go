// Package evaluate consults one confirmed coordinate: it validates the
// request, checks that the official Galicia boundary covers the selected
// point and only then evaluates that single point with the transient hiking
// point evaluator.
package evaluate

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/DeJordev/saefora/internal/hiking"
	"github.com/DeJordev/saefora/internal/hiking/pointeval"
	"github.com/DeJordev/saefora/internal/locationexperience"
	"github.com/DeJordev/saefora/internal/locationexperience/consultationbudget"
	"github.com/DeJordev/saefora/internal/locationexperience/eligibility"
)

// evaluationBudget bounds one whole consultation, eligibility included.
const evaluationBudget = 8 * time.Second

// UseCase consults confirmed coordinates.
type UseCase struct {
	boundary  locationexperience.EligibilityValidator
	evaluator locationexperience.PointEvaluator
	now       func() time.Time
	// withBudget derives the operation context; tests replace it to observe
	// or expire the budget without waiting.
	withBudget func(context.Context, time.Duration) (context.Context, context.CancelFunc)
}

// NewUseCase returns a UseCase that samples the consultation instant from now
// once per consultation and bounds each one by eight seconds or by the
// caller's earlier deadline.
func NewUseCase(boundary locationexperience.EligibilityValidator, evaluator locationexperience.PointEvaluator, now func() time.Time) *UseCase {
	return &UseCase{boundary: boundary, evaluator: evaluator, now: now, withBudget: consultationbudget.WithTimeout}
}

// Evaluate validates request before any effect, checks the eligibility of
// the selected coordinate alone and evaluates exactly that point, without
// altitude, for the requested duration. Meteorological outcomes, including a
// budget that expires after eligibility, are statuses of a successful
// result; an invalid request, an ineligible or unverifiable point and the
// caller's cancellation or deadline are errors without any evaluation. The
// caller's interruption takes precedence over every other outcome.
func (u *UseCase) Evaluate(ctx context.Context, request locationexperience.Request) (locationexperience.LocationEvaluation, error) {
	if err := validate(request); err != nil {
		return locationexperience.LocationEvaluation{}, err
	}
	caller := ctx
	ctx, cancel := u.withBudget(ctx, evaluationBudget)
	defer cancel()
	if err := interrupted(caller); err != nil {
		return locationexperience.LocationEvaluation{}, err
	}
	consultedAt := u.now().UTC()
	if err := u.checkEligibility(ctx, caller, request.Selected); err != nil {
		return locationexperience.LocationEvaluation{}, err
	}
	result, err := u.evaluatePoint(ctx, request, consultedAt)
	if err := interrupted(caller); err != nil {
		return locationexperience.LocationEvaluation{}, err
	}
	if ctx.Err() != nil {
		err = context.Cause(ctx)
	}
	return locationexperience.LocationEvaluation{Selected: request.Selected, Duration: request.Duration,
		ConsultedAt: consultedAt, Evaluation: classify(result, err)}, nil
}

// validate rejects an unsupported duration and any axis that is not finite
// and within its inclusive WGS 84 range. Errors name only the field.
func validate(request locationexperience.Request) error {
	switch {
	case !request.Duration.Valid():
		return fmt.Errorf("%w: duration", locationexperience.ErrInvalidRequest)
	case !inRange(request.Selected.Latitude, 90):
		return fmt.Errorf("%w: latitude", locationexperience.ErrInvalidRequest)
	case !inRange(request.Selected.Longitude, 180):
		return fmt.Errorf("%w: longitude", locationexperience.ErrInvalidRequest)
	}
	return nil
}

// inRange is false for NaN, because every comparison with NaN is false.
func inRange(value, limit float64) bool {
	return value >= -limit && value <= limit
}

// checkEligibility succeeds only when the boundary covers the selected point.
func (u *UseCase) checkEligibility(ctx, caller context.Context, selected hiking.Coordinate) error {
	result, err := u.boundary.Validate(ctx, selected.Longitude, selected.Latitude)
	if stop := interrupted(caller); stop != nil {
		return stop
	}
	switch {
	case err != nil:
		return fmt.Errorf("%w: %w", locationexperience.ErrEligibilityUnavailable, err)
	case result.Outcome == eligibility.Inside:
		return nil
	case result.Outcome == eligibility.Outside:
		return locationexperience.ErrOutsideGalicia
	default:
		return fmt.Errorf("%w: unknown eligibility outcome %q", locationexperience.ErrEligibilityUnavailable, result.Outcome)
	}
}

// evaluatePoint starts no forecast work once the budget has expired.
func (u *UseCase) evaluatePoint(ctx context.Context, request locationexperience.Request, consultedAt time.Time) (hiking.Result, error) {
	if ctx.Err() != nil {
		return hiking.Result{}, fmt.Errorf("evaluate location: %w", context.Cause(ctx))
	}
	point := hiking.Request{Duration: hiking.Hours(request.Duration),
		Points: []hiking.PointRequest{{Source: hiking.SourceCoordinate, Coordinate: request.Selected}}}
	return u.evaluator(ctx, point, func() time.Time { return consultedAt })
}

// interrupted reports the caller's cancellation or deadline. The internal
// budget is not the caller's, so its expiry is never reported here.
func interrupted(caller context.Context) error {
	if err := consultationbudget.CallerErr(caller); err != nil {
		return fmt.Errorf("evaluate location: %w", err)
	}
	return nil
}

// classify maps the evaluator outcome to a status. Every failure other than a
// run without numeric values is operational, not weather.
func classify(result hiking.Result, err error) locationexperience.Evaluation {
	var pointError *pointeval.Error
	switch {
	case errors.As(err, &pointError) && pointError.Code == pointeval.CodeNoUsableRun:
		return locationexperience.Evaluation{Status: locationexperience.StatusNoForecast, Reason: locationexperience.ReasonNoUsableRun}
	case err != nil:
		return locationexperience.Evaluation{Status: locationexperience.StatusTemporaryFailure, Cause: err}
	case result.EmptyReason == hiking.EmptyNoHorizon:
		return locationexperience.Evaluation{Status: locationexperience.StatusNoForecast, Reason: locationexperience.ReasonNoHorizon, Result: &result}
	case result.EmptyReason == hiking.EmptyHorizonShorterThanDuration:
		return locationexperience.Evaluation{Status: locationexperience.StatusInsufficientHorizon,
			Reason: locationexperience.ReasonHorizonShorterThanDuration, Result: &result}
	default:
		return locationexperience.Evaluation{Status: locationexperience.StatusReady, Result: &result}
	}
}
