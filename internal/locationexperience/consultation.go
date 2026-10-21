package locationexperience

import (
	"context"
	"errors"
	"time"

	"github.com/DeJordev/saefora/internal/hiking"
	"github.com/DeJordev/saefora/internal/locationexperience/eligibility"
)

// DurationHours is the intended duration of a consultation in whole hours.
type DurationHours int

// Supported consultation durations.
const (
	TwoHours  DurationHours = 2
	FourHours DurationHours = 4
	SixHours  DurationHours = 6
)

// Valid reports whether d is one of the supported durations.
func (d DurationHours) Valid() bool {
	return d == TwoHours || d == FourHours || d == SixHours
}

// Request is a confirmed point and duration to consult.
type Request struct {
	Selected hiking.Coordinate
	Duration DurationHours
}

// Whole-operation failures. None carries the selected coordinate, and
// cancellation and caller deadlines are reported as the context's own errors.
var (
	// ErrInvalidRequest means the duration is unsupported or a coordinate
	// axis is not finite and in range. The message names only the field.
	ErrInvalidRequest = errors.New("invalid location consultation")
	// ErrOutsideGalicia means the official boundary does not cover the
	// selected coordinate; no forecast was requested.
	ErrOutsideGalicia = errors.New("selected point is outside Galicia")
	// ErrEligibilityUnavailable means eligibility could not be decided,
	// including when the operation budget expired first; retry is safe and
	// no forecast was requested. The cause is wrapped.
	ErrEligibilityUnavailable = errors.New("location eligibility is unavailable")
)

// EligibilityValidator decides whether the official Galicia boundary covers a
// coordinate; *eligibility.Validator satisfies it.
type EligibilityValidator interface {
	Validate(ctx context.Context, longitude, latitude float64) (eligibility.Result, error)
}

// PointEvaluator evaluates one transient coordinate at the instant clock
// returns, matching pointeval.Evaluate once its point query is bound.
type PointEvaluator func(ctx context.Context, request hiking.Request, clock func() time.Time) (hiking.Result, error)

// EvaluationStatus is the meteorological outcome of a consultation.
type EvaluationStatus string

const (
	// StatusReady means candidate windows exist, favourable or not.
	StatusReady EvaluationStatus = "ready"
	// StatusNoForecast means there is no usable run or no usable horizon.
	StatusNoForecast EvaluationStatus = "no_forecast"
	// StatusInsufficientHorizon means the horizon is shorter than the duration.
	StatusInsufficientHorizon EvaluationStatus = "insufficient_horizon"
	// StatusTemporaryFailure means the forecast could not be obtained in
	// time or failed operationally; a later manual retry may succeed.
	StatusTemporaryFailure EvaluationStatus = "temporary_failure"
)

// EvaluationReason refines StatusNoForecast and StatusInsufficientHorizon.
type EvaluationReason string

const (
	// ReasonNoUsableRun means the point query returned no numeric values.
	ReasonNoUsableRun EvaluationReason = "no_usable_run"
	// ReasonNoHorizon means the run has no value from the first candidate start.
	ReasonNoHorizon EvaluationReason = "no_horizon"
	// ReasonHorizonShorterThanDuration means no candidate window fits.
	ReasonHorizonShorterThanDuration EvaluationReason = "horizon_shorter_than_duration"
)

// Evaluation is the hiking outcome for the selected point.
type Evaluation struct {
	Status EvaluationStatus
	// Reason is set only for StatusNoForecast and StatusInsufficientHorizon.
	Reason EvaluationReason
	// Result is the unchanged hiking result, including the normalized point
	// reference and effective points even when they lie outside Galicia. It
	// is nil for ReasonNoUsableRun and StatusTemporaryFailure.
	Result *hiking.Result
	// Cause is the internal diagnostic of StatusTemporaryFailure. It must
	// never be exposed or logged.
	Cause error
}

// LocationEvaluation is a consultation of one eligible selected point.
type LocationEvaluation struct {
	Selected hiking.Coordinate
	Duration DurationHours
	// ConsultedAt is the UTC instant used for the evaluation and run age.
	ConsultedAt time.Time
	Evaluation  Evaluation
}
