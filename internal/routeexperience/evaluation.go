// Package routeexperience owns the public route-selection experience: it
// joins an eligible published route to the monitored hiking evaluation of its
// points. The root package holds the shared result and error types and the
// ports its use cases consume; each use case lives in a direct subpackage.
//
// A route evaluation pairs facts, duration and point associations of one
// published revision with an evaluation of exactly those points. The pair is
// returned only after a fresh publication check confirms that revision is
// still current; it holds at that check's instant, not after it. Revision
// identities, forecast target identities and diagnostic causes are server
// data: a public representation must project them out.
package routeexperience

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/DeJordev/saefora/internal/hiking"
	"github.com/DeJordev/saefora/internal/routecatalog/publicroute"
)

// MaxEvaluationDurationHours is the longest rounded route duration that is
// evaluated; longer routes get StatusUnsupportedDuration.
const MaxEvaluationDurationHours = 12

// Whole-operation failures. None carries a route or an evaluation, and
// cancellation and deadlines are reported as the context's own errors.
var (
	// ErrRouteUnavailable means the route has no eligible published revision,
	// whatever the reason, at the first read or at a later check.
	ErrRouteUnavailable = errors.New("route unavailable")
	// ErrPublicationChanged means the publication was replaced again while
	// the single retry was being evaluated.
	ErrPublicationChanged = errors.New("route publication changed during evaluation")
	// ErrRouteRead means the route input or its publication check could not
	// be read or broke a publication invariant. The cause is wrapped.
	ErrRouteRead = errors.New("route read failed")
)

// RoutePublication is the route-catalog boundary this capability consumes.
type RoutePublication interface {
	// GetEvaluationInput returns the coherent eligible input of routeID, or
	// publicroute.ErrNotFound.
	GetEvaluationInput(ctx context.Context, routeID uuid.UUID) (publicroute.EvaluationInput, error)
	// CheckPublication reports, at a fresh instant, whether expected is
	// still routeID's eligible revision.
	CheckPublication(ctx context.Context, routeID uuid.UUID, expected publicroute.RevisionID) (publicroute.PublicationState, error)
}

// HikingEvaluator evaluates monitored target points from one promoted run at
// the instant clock returns, matching targeteval.Evaluate once its forecast
// reader is bound.
type HikingEvaluator func(ctx context.Context, request hiking.Request, clock func() time.Time) (hiking.Result, error)

// EvaluationStatus is the meteorological outcome of a route evaluation.
type EvaluationStatus string

const (
	// StatusReady means candidate windows exist, favourable or not.
	StatusReady EvaluationStatus = "ready"
	// StatusNoForecast means there is no promoted run or no usable horizon.
	StatusNoForecast EvaluationStatus = "no_forecast"
	// StatusInsufficientHorizon means the horizon is shorter than the route.
	StatusInsufficientHorizon EvaluationStatus = "insufficient_horizon"
	// StatusUnsupportedDuration means the rounded duration exceeds
	// MaxEvaluationDurationHours; no forecast was read.
	StatusUnsupportedDuration EvaluationStatus = "unsupported_duration"
	// StatusTemporaryFailure means evaluation failed while the route stayed
	// published; a later manual retry may succeed.
	StatusTemporaryFailure EvaluationStatus = "temporary_failure"
)

// EvaluationReason refines StatusNoForecast and StatusInsufficientHorizon.
type EvaluationReason string

const (
	// ReasonNoPromotedRun means WRF 1 km has no promoted run.
	ReasonNoPromotedRun EvaluationReason = "no_promoted_run"
	// ReasonNoHorizon means the run has no value from the first candidate start.
	ReasonNoHorizon EvaluationReason = "no_horizon"
	// ReasonHorizonShorterThanDuration means no candidate window fits.
	ReasonHorizonShorterThanDuration EvaluationReason = "horizon_shorter_than_duration"
)

// Evaluation is the hiking outcome for one route revision.
type Evaluation struct {
	Status EvaluationStatus
	// Reason is set for StatusNoForecast and StatusInsufficientHorizon.
	Reason EvaluationReason
	// Result is the unchanged evaluator output, including run metadata of an
	// empty result. It is nil for unsupported durations, missing runs and
	// temporary failures.
	Result *hiking.Result
	// Cause is the internal diagnostic of StatusTemporaryFailure. It must
	// never be exposed or logged with route or target identities.
	Cause error
}

// RouteEvaluation is a published route revision with the evaluation of its
// own points.
type RouteEvaluation struct {
	Route publicroute.Route
	// RevisionID is server-only and never leaves the server.
	RevisionID publicroute.RevisionID
	// ConsultedAt is the UTC instant used for the evaluation and run age.
	ConsultedAt time.Time
	// EvaluationDurationHours is the route's editorial minutes divided by
	// 60, rounded up.
	EvaluationDurationHours int
	Evaluation              Evaluation
}
