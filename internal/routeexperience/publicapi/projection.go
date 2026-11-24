// Package publicapi presents a coherent route evaluation through the
// generated public API contract.
//
// The projection copies evaluator evidence without reclassifying, reordering
// or merging it. Evidence refers to points by their 0-based evaluation
// position; the public response refers to them by the route's 1-based
// editorial order. Revision and target identities, point sources and
// diagnostic causes are never projected. An evaluation that breaks a domain
// invariant yields ErrProjection and no response, never a partial one.
package publicapi

import (
	"errors"
	"fmt"

	api "github.com/DeJordev/saefora/internal/generated"
	"github.com/DeJordev/saefora/internal/hiking"
	"github.com/DeJordev/saefora/internal/hiking/hikingapi"
	routeapi "github.com/DeJordev/saefora/internal/routecatalog/publicapi"
	"github.com/DeJordev/saefora/internal/routecatalog/publicroute"
	"github.com/DeJordev/saefora/internal/routeexperience"
)

// ErrProjection means a route evaluation breaks an invariant the public
// contract relies on. The wrapped detail names no private identity.
var ErrProjection = errors.New("route evaluation cannot be projected")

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

// Response returns the public response of evaluation, identified by the
// publication token of its revision.
func Response(evaluation routeexperience.RouteEvaluation, token string) (api.RouteEvaluationResponse, error) {
	minutes, hours := evaluation.Route.IntendedDurationMinutes, evaluation.EvaluationDurationHours
	if minutes <= 0 || hours != (minutes+59)/60 {
		return api.RouteEvaluationResponse{}, defect("%d duration hours disagree with %d minutes", hours, minutes)
	}
	outcome, err := projectOutcome(evaluation)
	if err != nil {
		return api.RouteEvaluationResponse{}, err
	}
	route, err := routeapi.RouteDetail(evaluation.Route)
	if err != nil {
		return api.RouteEvaluationResponse{}, encoded(err)
	}
	return api.RouteEvaluationResponse{
		Route:                   route,
		PublicationToken:        token,
		ConsultedAt:             evaluation.ConsultedAt.UTC(),
		EvaluationDurationHours: hours,
		Evaluation:              outcome,
	}, nil
}

func projectOutcome(e routeexperience.RouteEvaluation) (api.RouteEvaluationOutcome, error) {
	switch e.Evaluation.Status {
	case routeexperience.StatusReady:
		return readyOutcome(e)
	case routeexperience.StatusNoForecast:
		return noForecastOutcome(e)
	case routeexperience.StatusInsufficientHorizon:
		return insufficientOutcome(e)
	case routeexperience.StatusUnsupportedDuration:
		return unsupportedOutcome(e)
	case routeexperience.StatusTemporaryFailure:
		return temporaryFailureOutcome(e)
	default:
		return api.RouteEvaluationOutcome{}, defect("unknown evaluation status %q", e.Evaluation.Status)
	}
}

func temporaryFailureOutcome(e routeexperience.RouteEvaluation) (api.RouteEvaluationOutcome, error) {
	var outcome api.RouteEvaluationOutcome
	if e.Evaluation.Result != nil || e.Evaluation.Reason != "" {
		return outcome, defect("temporary failure outcome carries a result")
	}
	return outcome, encoded(outcome.FromTemporaryFailureEvaluation(api.TemporaryFailureEvaluation{Status: api.TemporaryFailure}))
}

// unsupportedOutcome requires a duration above the evaluated maximum and no
// forecast result, since none was read.
func unsupportedOutcome(e routeexperience.RouteEvaluation) (api.RouteEvaluationOutcome, error) {
	var outcome api.RouteEvaluationOutcome
	if e.Evaluation.Result != nil || e.Evaluation.Reason != "" || e.EvaluationDurationHours <= routeexperience.MaxEvaluationDurationHours {
		return outcome, defect("unsupported duration outcome is incoherent")
	}
	return outcome, encoded(outcome.FromUnsupportedDurationEvaluation(api.UnsupportedDurationEvaluation{
		Status: api.UnsupportedDuration, MaximumDurationHours: api.N12,
	}))
}

// resultParts is the projected evidence shared by every outcome with a result.
type resultParts struct {
	policy     string
	forecast   api.ForecastRun
	points     []api.RouteForecastPoint
	candidates []api.CandidateWindow
}

// outcomeResult projects the result an outcome must carry, after checking
// that its empty reason, and so its candidate count, agrees with the outcome.
func outcomeResult(e routeexperience.RouteEvaluation, empty hiking.EmptyReason) (resultParts, error) {
	result := e.Evaluation.Result
	if result == nil || result.EmptyReason != empty || (len(result.Windows) == 0) != (empty != "") {
		return resultParts{}, defect("%s outcome disagrees with its result", e.Evaluation.Status)
	}
	if result.PolicyVersion == "" {
		return resultParts{}, defect("result has no policy version")
	}
	points := pointMap(e.Route.Points)
	forecast, err := forecastRun(*result)
	if err != nil {
		return resultParts{}, err
	}
	routePoints, err := points.forecastPoints(result.Points)
	if err != nil {
		return resultParts{}, err
	}
	candidates, err := hikingapi.Windows(result.Windows, points.orders())
	if err != nil {
		return resultParts{}, fmt.Errorf("%w: %w", ErrProjection, err)
	}
	return resultParts{policy: result.PolicyVersion, forecast: forecast, points: routePoints, candidates: candidates}, nil
}

func readyOutcome(e routeexperience.RouteEvaluation) (api.RouteEvaluationOutcome, error) {
	var outcome api.RouteEvaluationOutcome
	if e.Evaluation.Reason != "" {
		return outcome, defect("ready outcome carries a reason")
	}
	parts, err := outcomeResult(e, "")
	if err != nil {
		return outcome, err
	}
	return outcome, encoded(outcome.FromReadyEvaluation(api.ReadyEvaluation{
		Status: api.ReadyEvaluationStatusReady, PolicyVersion: parts.policy,
		Forecast: parts.forecast, Points: parts.points, Candidates: parts.candidates,
	}))
}

func noForecastOutcome(e routeexperience.RouteEvaluation) (api.RouteEvaluationOutcome, error) {
	var outcome api.RouteEvaluationOutcome
	var noForecast api.NoForecastEvaluation
	var err error
	switch e.Evaluation.Reason {
	case routeexperience.ReasonNoPromotedRun:
		if e.Evaluation.Result != nil {
			return outcome, defect("no promoted run outcome carries a result")
		}
		err = noForecast.FromNoPromotedRunEvaluation(api.NoPromotedRunEvaluation{
			Status: api.NoPromotedRunEvaluationStatusNoForecast, Reason: api.NoPromotedRun,
		})
	case routeexperience.ReasonNoHorizon:
		parts, partsErr := outcomeResult(e, hiking.EmptyNoHorizon)
		if partsErr != nil {
			return outcome, partsErr
		}
		err = noForecast.FromNoHorizonEvaluation(api.NoHorizonEvaluation{
			Status: api.NoHorizonEvaluationStatusNoForecast, Reason: api.NoHorizon, PolicyVersion: parts.policy,
			Forecast: parts.forecast, Points: parts.points, Candidates: parts.candidates,
		})
	default:
		return outcome, defect("no forecast outcome has reason %q", e.Evaluation.Reason)
	}
	if err != nil {
		return outcome, encoded(err)
	}
	return outcome, encoded(outcome.FromNoForecastEvaluation(noForecast))
}

func insufficientOutcome(e routeexperience.RouteEvaluation) (api.RouteEvaluationOutcome, error) {
	var outcome api.RouteEvaluationOutcome
	if e.Evaluation.Reason != routeexperience.ReasonHorizonShorterThanDuration {
		return outcome, defect("insufficient horizon outcome has reason %q", e.Evaluation.Reason)
	}
	parts, err := outcomeResult(e, hiking.EmptyHorizonShorterThanDuration)
	if err != nil {
		return outcome, err
	}
	return outcome, encoded(outcome.FromInsufficientHorizonEvaluation(api.InsufficientHorizonEvaluation{
		Status: api.InsufficientHorizon, Reason: api.HorizonShorterThanDuration, PolicyVersion: parts.policy,
		Forecast: parts.forecast, Points: parts.points, Candidates: parts.candidates,
	}))
}

func forecastRun(result hiking.Result) (api.ForecastRun, error) {
	warnings, err := mapAll(result.Warnings, func(w hiking.ResultWarning) (api.RunWarning, error) {
		if w.Code != hiking.WarningStaleRun {
			return api.RunWarning{}, defect("run warning %q", w.Code)
		}
		return api.RunWarning{Code: api.StaleRun, AgeSeconds: w.Age.Seconds()}, nil
	})
	return api.ForecastRun{
		Model: result.Model, Grid: result.Grid, ReferenceTime: result.ModelRun.UTC(),
		RunAgeSeconds: result.RunAge.Seconds(), Warnings: warnings,
	}, err
}

// pointMap holds the route's points in evaluation position order.
type pointMap []publicroute.Point

// orders returns the editorial order of each point in evaluation position
// order.
func (m pointMap) orders() []int {
	orders := make([]int, len(m))
	for position, point := range m {
		orders[position] = point.Order
	}
	return orders
}

// forecastPoints requires exactly one result per route point, in position
// order, so no point is dropped, duplicated or attributed to another.
func (m pointMap) forecastPoints(results []hiking.PointResult) ([]api.RouteForecastPoint, error) {
	if len(results) != len(m) {
		return nil, defect("%d evaluated points for %d route points", len(results), len(m))
	}
	points := make([]api.RouteForecastPoint, len(results))
	for position, result := range results {
		if result.Order != position {
			return nil, defect("evaluated point %d reports position %d", position, result.Order)
		}
		registered, err := coordinate(result.Reference.Coordinate)
		if err != nil {
			return nil, err
		}
		effective, err := mapAll(result.EffectivePoints, effectivePoint)
		if err != nil {
			return nil, err
		}
		route := m[position]
		points[position] = api.RouteForecastPoint{
			Order: route.Order, Latitude: route.Coordinate.Latitude, Longitude: route.Coordinate.Longitude,
			AltitudeMeters: result.Altitude, ForecastCoordinate: registered, EffectivePoints: effective,
		}
	}
	return points, nil
}

func effectivePoint(point hiking.EffectivePoint) (api.EffectiveForecastPoint, error) {
	variable := api.EffectiveForecastPointVariable(point.Variable)
	if !variable.Valid() {
		return api.EffectiveForecastPoint{}, defect("effective point variable %q", point.Variable)
	}
	c, err := coordinate(point.Coordinate)
	return api.EffectiveForecastPoint{Variable: variable, Coordinate: c}, err
}

// coordinate rejects values outside WGS 84 ranges, including NaN.
func coordinate(c hiking.Coordinate) (api.Coordinate, error) {
	if !(c.Latitude >= -90 && c.Latitude <= 90 && c.Longitude >= -180 && c.Longitude <= 180) {
		return api.Coordinate{}, defect("coordinate outside WGS 84 ranges")
	}
	return api.Coordinate{Latitude: c.Latitude, Longitude: c.Longitude}, nil
}

// mapAll projects every item in order and never returns a nil slice, so an
// empty list encodes as [] rather than null.
func mapAll[S, T any](items []S, project func(S) (T, error)) ([]T, error) {
	projected := make([]T, 0, len(items))
	for _, item := range items {
		value, err := project(item)
		if err != nil {
			return nil, err
		}
		projected = append(projected, value)
	}
	return projected, nil
}
