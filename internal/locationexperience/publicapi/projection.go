// Package publicapi presents a coherent location consultation and an
// admitted geographic-name search through the generated public API contract.
//
// The evaluation projection copies evaluator evidence without reclassifying,
// reordering or merging it, delegating candidate windows to
// internal/hiking/hikingapi. A location has exactly one evaluation point, at
// position 0, which the public response identifies as pointOrder 1. The
// selected coordinate and the forecast coordinates are the response's
// documented provenance; point sources, target identities, altitude and
// diagnostic causes are never projected. An evaluation that breaks a domain
// invariant yields ErrProjection and no response, never a partial one.
//
// The search projection keeps at most ten admitted candidates in the search's
// order with its incompleteness flag. It omits absent labels, population
// points and every search diagnostic. It rechecks each candidate's source
// grammar, NGBE class and usable point but neither re-runs the source join
// nor filters, truncates or repairs the result: an incoherent search yields
// ErrSearchProjection and no response.
package publicapi

import (
	"errors"
	"fmt"

	api "github.com/DeJordev/saefora/internal/generated"
	"github.com/DeJordev/saefora/internal/hiking"
	"github.com/DeJordev/saefora/internal/hiking/hikingapi"
	"github.com/DeJordev/saefora/internal/locationexperience"
)

// ErrProjection means a location evaluation breaks an invariant the public
// contract relies on. The wrapped detail names neither coordinates nor
// private identities.
var ErrProjection = errors.New("location evaluation cannot be projected")

// pointOrder is the public order of a location's single evaluation point.
const pointOrder = 1

func defect(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrProjection, fmt.Sprintf(format, args...))
}

// encoded reports a union variant that could not be encoded, such as one
// holding a non-finite number.
func encoded(err error) error {
	if err != nil {
		return defect("encode evaluation: %v", err)
	}
	return nil
}

// Response returns the public response of a location consultation.
func Response(evaluation locationexperience.LocationEvaluation) (api.LocationEvaluationResponse, error) {
	duration := api.LocationDurationHours(evaluation.Duration)
	if !duration.Valid() {
		return api.LocationEvaluationResponse{}, defect("unsupported duration of %d hours", evaluation.Duration)
	}
	selected, err := coordinate(evaluation.Selected)
	if err != nil {
		return api.LocationEvaluationResponse{}, err
	}
	outcome, err := projectOutcome(evaluation.Evaluation)
	if err != nil {
		return api.LocationEvaluationResponse{}, err
	}
	return api.LocationEvaluationResponse{
		Selected: selected, DurationHours: duration, ConsultedAt: evaluation.ConsultedAt.UTC(), Evaluation: outcome,
	}, nil
}

func projectOutcome(e locationexperience.Evaluation) (api.LocationEvaluationOutcome, error) {
	switch e.Status {
	case locationexperience.StatusReady:
		return readyOutcome(e)
	case locationexperience.StatusNoForecast:
		return noForecastOutcome(e)
	case locationexperience.StatusInsufficientHorizon:
		return insufficientOutcome(e)
	case locationexperience.StatusTemporaryFailure:
		return temporaryFailureOutcome(e)
	default:
		return api.LocationEvaluationOutcome{}, defect("unknown evaluation status %q", e.Status)
	}
}

// temporaryFailureOutcome never projects the internal cause.
func temporaryFailureOutcome(e locationexperience.Evaluation) (api.LocationEvaluationOutcome, error) {
	var outcome api.LocationEvaluationOutcome
	if e.Result != nil || e.Reason != "" {
		return outcome, defect("temporary failure outcome carries a result")
	}
	return outcome, encoded(outcome.FromTemporaryFailureEvaluation(api.TemporaryFailureEvaluation{Status: api.TemporaryFailure}))
}

// resultParts is the projected evidence shared by every outcome with a result.
type resultParts struct {
	policy     string
	forecast   api.ForecastRun
	point      api.LocationForecastPoint
	candidates []api.CandidateWindow
}

// outcomeResult projects the result an outcome must carry, after checking
// that its empty reason, and so its candidate count, agrees with the outcome.
func outcomeResult(e locationexperience.Evaluation, empty hiking.EmptyReason) (resultParts, error) {
	result := e.Result
	if result == nil || result.EmptyReason != empty || (len(result.Windows) == 0) != (empty != "") {
		return resultParts{}, defect("%s outcome disagrees with its result", e.Status)
	}
	if result.PolicyVersion == "" {
		return resultParts{}, defect("result has no policy version")
	}
	forecast, err := forecastRun(*result)
	if err != nil {
		return resultParts{}, err
	}
	point, err := forecastPoint(result.Points)
	if err != nil {
		return resultParts{}, err
	}
	candidates, err := hikingapi.Windows(result.Windows, []int{pointOrder})
	if err != nil {
		return resultParts{}, fmt.Errorf("%w: %w", ErrProjection, err)
	}
	return resultParts{policy: result.PolicyVersion, forecast: forecast, point: point, candidates: candidates}, nil
}

func readyOutcome(e locationexperience.Evaluation) (api.LocationEvaluationOutcome, error) {
	var outcome api.LocationEvaluationOutcome
	if e.Reason != "" {
		return outcome, defect("ready outcome carries a reason")
	}
	parts, err := outcomeResult(e, "")
	if err != nil {
		return outcome, err
	}
	return outcome, encoded(outcome.FromLocationReadyEvaluation(api.LocationReadyEvaluation{
		Status: api.LocationReadyEvaluationStatusReady, PolicyVersion: parts.policy,
		Forecast: parts.forecast, Point: parts.point, Candidates: parts.candidates,
	}))
}

func noForecastOutcome(e locationexperience.Evaluation) (api.LocationEvaluationOutcome, error) {
	var outcome api.LocationEvaluationOutcome
	var noForecast api.LocationNoForecastEvaluation
	var err error
	switch e.Reason {
	case locationexperience.ReasonNoUsableRun:
		if e.Result != nil {
			return outcome, defect("no usable run outcome carries a result")
		}
		err = noForecast.FromLocationNoUsableRunEvaluation(api.LocationNoUsableRunEvaluation{
			Status: api.LocationNoUsableRunEvaluationStatusNoForecast, Reason: api.NoUsableRun,
		})
	case locationexperience.ReasonNoHorizon:
		parts, partsErr := outcomeResult(e, hiking.EmptyNoHorizon)
		if partsErr != nil {
			return outcome, partsErr
		}
		err = noForecast.FromLocationNoHorizonEvaluation(api.LocationNoHorizonEvaluation{
			Status: api.LocationNoHorizonEvaluationStatusNoForecast, Reason: api.LocationNoHorizonEvaluationReasonNoHorizon,
			PolicyVersion: parts.policy, Forecast: parts.forecast, Point: parts.point, Candidates: parts.candidates,
		})
	default:
		return outcome, defect("no forecast outcome has reason %q", e.Reason)
	}
	if err != nil {
		return outcome, encoded(err)
	}
	return outcome, encoded(outcome.FromLocationNoForecastEvaluation(noForecast))
}

func insufficientOutcome(e locationexperience.Evaluation) (api.LocationEvaluationOutcome, error) {
	var outcome api.LocationEvaluationOutcome
	if e.Reason != locationexperience.ReasonHorizonShorterThanDuration {
		return outcome, defect("insufficient horizon outcome has reason %q", e.Reason)
	}
	parts, err := outcomeResult(e, hiking.EmptyHorizonShorterThanDuration)
	if err != nil {
		return outcome, err
	}
	return outcome, encoded(outcome.FromLocationInsufficientHorizonEvaluation(api.LocationInsufficientHorizonEvaluation{
		Status:        api.LocationInsufficientHorizonEvaluationStatusInsufficientHorizon,
		Reason:        api.LocationInsufficientHorizonEvaluationReasonHorizonShorterThanDuration,
		PolicyVersion: parts.policy, Forecast: parts.forecast, Point: parts.point, Candidates: parts.candidates,
	}))
}
