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
	// OutcomeCacheHit means a current immutable generation served the query.
	OutcomeCacheHit Outcome = "cache_hit"
	// OutcomeCacheFilled means a provider miss created or reused a generation.
	OutcomeCacheFilled Outcome = "cache_filled"
	// OutcomeUncachedNoRun means the provider confirmed no model run.
	OutcomeUncachedNoRun Outcome = "uncached_no_run"
	// OutcomeUncachedStaleRun means the provider response was older than the observed run.
	OutcomeUncachedStaleRun Outcome = "uncached_stale_run"
	// OutcomeUncachedSolarFail means numeric data was returned without caching after solar failed.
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
	model    string
	gridName string
}

// NewService builds a point-query service with explicit I/O boundaries.
func NewService(grid GridNormalizer, numeric NumericProvider, solar forecast.SolarProvider, observer RunObserver, cache Cache, clock forecast.Clock) *Service {
	return &Service{grid: grid, numeric: numeric, solar: solar, observer: observer, cache: cache, clock: clock, model: modelWRF, gridName: grid1km}
}

// Query returns the current cached generation when available. On a miss it
// requests the reduced numeric set and solar coverage for the normalized cell.
func (s *Service) Query(ctx context.Context, input forecast.Point) (Result, error) {
	cell, err := s.normalizeInput(ctx, input)
	if err != nil {
		return Result{}, err
	}
	cached, hit, err := s.readCache(ctx, cell)
	if err != nil {
		return Result{}, err
	}
	if hit {
		return cached, nil
	}
	return s.fetchMiss(ctx, cell)
}

func (s *Service) normalizeInput(ctx context.Context, input forecast.Point) (forecast.PointGridCell, error) {
	if ctx == nil {
		return forecast.PointGridCell{}, errors.New("forecast point query: context is required")
	}
	if err := forecast.ValidatePointInput(input); err != nil {
		return forecast.PointGridCell{}, err
	}
	if !s.configured() {
		return forecast.PointGridCell{}, errors.New("forecast point query: dependencies are not configured")
	}
	cell, err := s.grid.Normalize(ctx, input)
	if err != nil {
		return forecast.PointGridCell{}, safeError("normalize point", err)
	}
	if err := ctx.Err(); err != nil {
		return forecast.PointGridCell{}, safeError("normalize point", err)
	}
	return cell, nil
}

// configured reports whether s exists and has every dependency and its
// fixed series identity.
func (s *Service) configured() bool {
	return s != nil && s.grid != nil && s.numeric != nil && s.solar != nil && s.observer != nil &&
		s.cache != nil && s.clock != nil && s.model != "" && s.gridName != ""
}

func (s *Service) readCache(ctx context.Context, cell forecast.PointGridCell) (Result, bool, error) {
	observed, found, err := s.cache.CurrentObservedRun(ctx, s.model, s.gridName)
	if err != nil {
		return Result{}, false, safeError("read observed run", err)
	}
	if !found {
		return Result{}, false, nil
	}
	generation, hit, err := s.cache.Get(ctx, observed.ID, cell)
	if err != nil {
		return Result{}, false, safeError("read point cache", err)
	}
	if !hit {
		return Result{}, false, nil
	}
	return resultFromGeneration(generation, s.model, s.gridName, observed.ModelRun, cell.Center, OutcomeCacheHit, false, false), true, nil
}

func (s *Service) fetchMiss(ctx context.Context, cell forecast.PointGridCell) (Result, error) {
	numeric, err := s.numeric.FetchPointNumeric(ctx, cell.Center)
	if err != nil {
		return Result{}, safeError("fetch numeric forecast", err)
	}
	if err := ctx.Err(); err != nil {
		return Result{}, safeError("fetch numeric forecast", err)
	}
	if numeric.Model != s.model || numeric.Grid != s.gridName {
		return Result{}, errors.New("forecast point query: provider returned an unsupported run identity")
	}
	if numeric.ModelRun.IsZero() {
		return resultFromNumeric(numeric, cell.Center, OutcomeUncachedNoRun, false, false), nil
	}

	observation, err := s.observeRun(ctx, numeric)
	if err != nil {
		return Result{}, err
	}
	if observation.CandidateRunID != observation.ObservedRunID {
		return resultFromNumeric(numeric, cell.Center, OutcomeUncachedStaleRun, observation.Advanced, observation.GapRecorded), nil
	}
	return s.fetchSolarAndFill(ctx, cell, numeric, observation)
}

// observeRun registers numeric's run as a candidate and returns the
// resulting observation, which must name valid candidate and observed runs.
func (s *Service) observeRun(ctx context.Context, numeric forecast.NumericForecast) (forecast.PointRunObservation, error) {
	observation, err := s.observer.ObservePointRunAndRecordGap(ctx, numeric.Model, numeric.Grid, numeric.ModelRun)
	if err != nil {
		return forecast.PointRunObservation{}, safeError("observe forecast run", err)
	}
	if err := ctx.Err(); err != nil {
		return forecast.PointRunObservation{}, safeError("observe forecast run", err)
	}
	if observation.CandidateRunID <= 0 || observation.ObservedRunID <= 0 {
		return forecast.PointRunObservation{}, errors.New("forecast point query: observed run identity is invalid")
	}
	return observation, nil
}

func (s *Service) fetchSolarAndFill(ctx context.Context, cell forecast.PointGridCell, numeric forecast.NumericForecast, observation forecast.PointRunObservation) (Result, error) {
	start, end, hasSolarCoverage := forecast.SolarCoverageRange(numeric)
	var solarDays []forecast.SolarDay
	var solarAbsences []forecast.SolarAbsence
	var err error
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
	return resultFromGeneration(generation, s.model, s.gridName, numeric.ModelRun, cell.Center, OutcomeCacheFilled, observation.Advanced, observation.GapRecorded), nil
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
	for date := start; ; date = nextCivilDate(date) {
		absences = append(absences, forecast.SolarAbsence{Cause: forecast.CauseUnprocessed, Point: center, Date: date})
		if date == end {
			break
		}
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

// Operation identifies the safe point-query operation that failed. It never
// includes the underlying provider, database, coordinate or request detail.
func (e pointQueryError) Operation() string { return e.operation }

func nextCivilDate(date forecast.CivilDate) forecast.CivilDate {
	next := time.Date(date.Year, date.Month, date.Day, 0, 0, 0, 0, time.UTC).AddDate(0, 0, 1)
	return forecast.CivilDate{Year: next.Year(), Month: next.Month(), Day: next.Day()}
}
