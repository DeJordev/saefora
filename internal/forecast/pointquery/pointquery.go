// Package pointquery composes the ephemeral point forecast path without
// retaining the caller's exact coordinate or exposing provider responses.
package pointquery

import (
	"context"
	"errors"
	"time"

	"github.com/DeJordev/saefora/internal/forecast"
)

const (
	modelWRF = "WRF"
	grid1km  = "1km"
)

// GridNormalizer maps a transient WGS 84 input to its deterministic cache
// cell and provider request centre.
type GridNormalizer interface {
	Normalize(context.Context, forecast.Point) (forecast.PointGridCell, error)
}

// NumericProvider fetches the reduced numeric variable set for a point query.
type NumericProvider interface {
	FetchPointNumeric(context.Context, forecast.Point) (forecast.NumericForecast, error)
}

// RunObserver atomically registers a candidate point-query run and reports
// both that candidate and the resulting global observed run.
type RunObserver interface {
	ObservePointRunAndRecordGap(context.Context, string, string, time.Time) (forecast.PointRunObservation, error)
}

// Cache reads the current observed identity and immutable point generations.
type Cache interface {
	CurrentObservedRun(context.Context, string, string) (forecast.ObservedRunIdentity, bool, error)
	Get(context.Context, forecast.RunID, forecast.PointGridCell) (forecast.PointGeneration, bool, error)
	Fill(context.Context, forecast.PointGeneration) (forecast.PointGeneration, error)
}

// Outcome identifies how a point query was served.
type Outcome string

const (
	OutcomeCacheHit          Outcome = "cache_hit"
	OutcomeCacheFilled       Outcome = "cache_filled"
	OutcomeUncachedNoRun     Outcome = "uncached_no_run"
	OutcomeUncachedStaleRun  Outcome = "uncached_stale_run"
	OutcomeUncachedSolarFail Outcome = "uncached_solar_failed"
)

// Summary contains only operationally safe point-query information.
type Summary struct {
	Outcome             Outcome
	Model               string
	Grid                string
	ModelRun            time.Time
	ObservedRunAdvanced bool
	GapRecorded         bool
	NumericValues       int
	NumericAbsences     int
	SolarDays           int
	SolarAbsences       int
}

// Result contains normalized values and their provenance for one point query.
// It deliberately excludes the original input and retained raw responses.
type Result struct {
	Model         string
	Grid          string
	ModelRun      time.Time
	Center        forecast.Point
	Values        []forecast.NumericValue
	Absences      []forecast.NumericAbsence
	SolarDays     []forecast.SolarDay
	SolarAbsences []forecast.SolarAbsence
	Summary       Summary
}

// Service coordinates point normalization, cache reads, provider requests,
// observed-run advancement and cache fills.
type Service struct {
	grid     GridNormalizer
	numeric  NumericProvider
	solar    forecast.SolarProvider
	observer RunObserver
	cache    Cache
	clock    forecast.Clock
}

// NewService builds a point-query service with explicit I/O boundaries.
func NewService(grid GridNormalizer, numeric NumericProvider, solar forecast.SolarProvider, observer RunObserver, cache Cache, clock forecast.Clock) *Service {
	return &Service{grid: grid, numeric: numeric, solar: solar, observer: observer, cache: cache, clock: clock}
}

// Query returns the current cached generation when available. On a miss it
// requests the reduced numeric set and solar coverage for the normalized cell.
func (s *Service) Query(ctx context.Context, input forecast.Point) (Result, error) {
	if ctx == nil {
		return Result{}, errors.New("forecast point query: context is required")
	}
	if err := forecast.ValidatePointInput(input); err != nil {
		return Result{}, err
	}
	if s == nil || s.grid == nil || s.numeric == nil || s.solar == nil || s.observer == nil || s.cache == nil || s.clock == nil {
		return Result{}, errors.New("forecast point query: dependencies are not configured")
	}
	cell, err := s.grid.Normalize(ctx, input)
	if err != nil {
		return Result{}, safeError("normalize point", err)
	}
	if err := ctx.Err(); err != nil {
		return Result{}, safeError("normalize point", err)
	}

	observed, found, err := s.cache.CurrentObservedRun(ctx, modelWRF, grid1km)
	if err != nil {
		return Result{}, safeError("read observed run", err)
	}
	if found {
		generation, hit, err := s.cache.Get(ctx, observed.ID, cell)
		if err != nil {
			return Result{}, safeError("read point cache", err)
		}
		if hit {
			return resultFromGeneration(generation, modelWRF, grid1km, observed.ModelRun, cell.Center, OutcomeCacheHit, false, false), nil
		}
	}
	if err := ctx.Err(); err != nil {
		return Result{}, safeError("read point cache", err)
	}

	numeric, err := s.numeric.FetchPointNumeric(ctx, cell.Center)
	if err != nil {
		return Result{}, safeError("fetch numeric forecast", err)
	}
	if err := ctx.Err(); err != nil {
		return Result{}, safeError("fetch numeric forecast", err)
	}
	if numeric.Model != modelWRF || numeric.Grid != grid1km {
		return Result{}, errors.New("forecast point query: provider returned an unsupported run identity")
	}
	if numeric.ModelRun.IsZero() {
		return resultFromNumeric(numeric, cell.Center, OutcomeUncachedNoRun, false, false), nil
	}

	observation, err := s.observer.ObservePointRunAndRecordGap(ctx, numeric.Model, numeric.Grid, numeric.ModelRun)
	if err != nil {
		return Result{}, safeError("observe forecast run", err)
	}
	if err := ctx.Err(); err != nil {
		return Result{}, safeError("observe forecast run", err)
	}
	if observation.CandidateRunID <= 0 || observation.ObservedRunID <= 0 {
		return Result{}, errors.New("forecast point query: observed run identity is invalid")
	}
	if observation.CandidateRunID != observation.ObservedRunID {
		return resultFromNumeric(numeric, cell.Center, OutcomeUncachedStaleRun, observation.Advanced, observation.GapRecorded), nil
	}

	start, end, hasSolarCoverage := forecast.SolarCoverageRange(numeric)
	var solarDays []forecast.SolarDay
	var solarAbsences []forecast.SolarAbsence
	if hasSolarCoverage {
		solarDays, solarAbsences, err = s.solar.FetchSolar(ctx, cell.Center, start, end)
		if err != nil {
			if ctx.Err() != nil || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
				return Result{}, safeError("fetch solar forecast", err)
			}
			return resultWithSolarFailure(numeric, cell.Center, start, end, observation), nil
		}
		if err := ctx.Err(); err != nil {
			return Result{}, safeError("fetch solar forecast", err)
		}
	}
	if err := ctx.Err(); err != nil {
		return Result{}, safeError("store point forecast", err)
	}

	generation, err := s.cache.Fill(ctx, forecast.PointGeneration{
		RunID: observation.CandidateRunID, Cell: cell,
		Values: numeric.Values, Absences: numeric.Absences,
		SolarDays: solarDays, SolarAbsences: solarAbsences,
		RawResponses: []forecast.PointRawResponse{{RetrievedAt: s.clock(), Response: numeric.RawResponse}},
	})
	if errors.Is(err, forecast.ErrStalePointGeneration) {
		return resultFromNumericWithSolar(numeric, cell.Center, OutcomeUncachedStaleRun, observation, solarDays, solarAbsences), nil
	}
	if err != nil {
		return Result{}, safeError("store point forecast", err)
	}
	return resultFromGeneration(generation, modelWRF, grid1km, numeric.ModelRun, cell.Center, OutcomeCacheFilled, observation.Advanced, observation.GapRecorded), nil
}

func resultFromGeneration(g forecast.PointGeneration, model, grid string, modelRun time.Time, center forecast.Point, outcome Outcome, advanced, gap bool) Result {
	result := Result{
		Model: model, Grid: grid, ModelRun: modelRun, Center: center,
		Values: g.Values, Absences: g.Absences, SolarDays: g.SolarDays, SolarAbsences: g.SolarAbsences,
	}
	result.Summary = summary(result, outcome, advanced, gap)
	return result
}

func resultFromNumeric(numeric forecast.NumericForecast, center forecast.Point, outcome Outcome, advanced, gap bool) Result {
	return resultFromNumericWithSolar(numeric, center, outcome, forecast.PointRunObservation{Advanced: advanced, GapRecorded: gap}, nil, nil)
}

func resultFromNumericWithSolar(numeric forecast.NumericForecast, center forecast.Point, outcome Outcome, observation forecast.PointRunObservation, days []forecast.SolarDay, solarAbsences []forecast.SolarAbsence) Result {
	result := Result{
		Model: numeric.Model, Grid: numeric.Grid, ModelRun: numeric.ModelRun, Center: center,
		Values: numeric.Values, Absences: numeric.Absences, SolarDays: days, SolarAbsences: solarAbsences,
	}
	result.Summary = summary(result, outcome, observation.Advanced, observation.GapRecorded)
	return result
}

func resultWithSolarFailure(numeric forecast.NumericForecast, center forecast.Point, start, end forecast.CivilDate, observation forecast.PointRunObservation) Result {
	var absences []forecast.SolarAbsence
	for date := start; !civilDateAfter(date, end); date = nextCivilDate(date) {
		absences = append(absences, forecast.SolarAbsence{Cause: forecast.CauseUnprocessed, Point: center, Date: date})
	}
	return resultFromNumericWithSolar(numeric, center, OutcomeUncachedSolarFail, observation, nil, absences)
}

func summary(result Result, outcome Outcome, advanced, gap bool) Summary {
	return Summary{
		Outcome: outcome, Model: result.Model, Grid: result.Grid, ModelRun: result.ModelRun,
		ObservedRunAdvanced: advanced, GapRecorded: gap,
		NumericValues: len(result.Values), NumericAbsences: len(result.Absences),
		SolarDays: len(result.SolarDays), SolarAbsences: len(result.SolarAbsences),
	}
}

func safeError(operation string, err error) error {
	return pointQueryError{operation: operation, cause: err}
}

type pointQueryError struct {
	operation string
	cause     error
}

func (e pointQueryError) Error() string { return "forecast point query: " + e.operation + " failed" }
func (e pointQueryError) Unwrap() error { return e.cause }

func civilDateAfter(a, b forecast.CivilDate) bool {
	return civilDateToTime(a).After(civilDateToTime(b))
}

func nextCivilDate(date forecast.CivilDate) forecast.CivilDate {
	next := civilDateToTime(date).AddDate(0, 0, 1)
	return forecast.CivilDate{Year: next.Year(), Month: next.Month(), Day: next.Day()}
}

func civilDateToTime(date forecast.CivilDate) time.Time {
	return time.Date(date.Year, date.Month, date.Day, 0, 0, 0, 0, time.UTC)
}
