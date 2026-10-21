package evaluate

import (
	"context"
	"errors"
	"fmt"
	"math"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/DeJordev/saefora/internal/hiking"
	"github.com/DeJordev/saefora/internal/hiking/pointeval"
	"github.com/DeJordev/saefora/internal/locationexperience"
	"github.com/DeJordev/saefora/internal/locationexperience/eligibility"
)

var (
	// selected uses digits that appear nowhere else, so their absence from
	// error text proves the coordinate is not disclosed.
	selected = hiking.Coordinate{Latitude: 42.880612, Longitude: -8.545713}
	// consulted is local on purpose: the use case must report it in UTC.
	consulted = time.Date(2026, 10, 22, 11, 0, 0, 0, time.FixedZone("CEST", 2*60*60))
	// exterior is a normalized cell centre and effective point at sea.
	exterior = hiking.Coordinate{Latitude: 43.7925, Longitude: -7.6910}
)

// The real validator must satisfy the port composition will bind (LE-07).
var _ locationexperience.EligibilityValidator = (*eligibility.Validator)(nil)

// fakeBoundary answers one scripted eligibility reply and records each call.
type fakeBoundary struct {
	result     eligibility.Result
	err        error
	onValidate func()
	calls      []hiking.Coordinate
}

func (f *fakeBoundary) Validate(_ context.Context, longitude, latitude float64) (eligibility.Result, error) {
	f.calls = append(f.calls, hiking.Coordinate{Latitude: latitude, Longitude: longitude})
	if f.onValidate != nil {
		f.onValidate()
	}
	return f.result, f.err
}

func boundaryWith(outcome eligibility.Outcome) *fakeBoundary {
	return &fakeBoundary{result: eligibility.Result{Outcome: outcome, BoundaryEdition: "test"}}
}

// fakeEvaluator answers one scripted hiking reply and records each request
// and the instant its clock reported.
type fakeEvaluator struct {
	result     hiking.Result
	err        error
	onEvaluate func()
	requests   []hiking.Request
	instants   []time.Time
}

func (f *fakeEvaluator) evaluate(_ context.Context, request hiking.Request, clock func() time.Time) (hiking.Result, error) {
	f.requests = append(f.requests, request)
	f.instants = append(f.instants, clock())
	if f.onEvaluate != nil {
		f.onEvaluate()
	}
	return f.result, f.err
}

func newTestUseCase(boundary *fakeBoundary, evaluator *fakeEvaluator) *UseCase {
	return NewUseCase(boundary, evaluator.evaluate, func() time.Time { return consulted })
}

func request(duration locationexperience.DurationHours) locationexperience.Request {
	return locationexperience.Request{Selected: selected, Duration: duration}
}

// partialResult is a ready result with an absence and a normalized reference
// and effective point outside Galicia.
func partialResult() hiking.Result {
	start := time.Date(2026, 10, 22, 10, 0, 0, 0, time.UTC)
	return hiking.Result{PolicyVersion: "hiking-v1", Model: "WRF", Grid: "1km", ModelRun: start.Add(-10 * time.Hour),
		Points: []hiking.PointResult{{Reference: hiking.PointReference{Source: hiking.SourceCoordinate, Coordinate: exterior},
			EffectivePoints: []hiking.EffectivePoint{{Variable: hiking.VariableTemperature, Coordinate: exterior}}}},
		Windows: []hiking.Window{{Start: start, End: start.Add(2 * time.Hour), Category: hiking.CategoryIncomplete,
			Indicators: []hiking.IndicatorResult{{Indicator: hiking.IndicatorWind, Category: hiking.CategoryIncomplete,
				Absences: []hiking.ConditionAbsence{{Indicator: hiking.IndicatorWind, Instant: start, Cause: hiking.CauseMissing}}}}}},
	}
}

func assertUndisclosed(t *testing.T, err error) {
	t.Helper()
	for _, digits := range []string{"880612", "545713"} {
		if err != nil && strings.Contains(err.Error(), digits) {
			t.Errorf("error discloses the coordinate: %v", err)
		}
	}
}

func TestEvaluateRejectsInvalidRequestBeforeAnyEffect(t *testing.T) {
	for _, test := range []struct {
		name     string
		selected hiking.Coordinate
		duration locationexperience.DurationHours
	}{
		{"zero duration", selected, 0},
		{"one hour", selected, 1},
		{"three hours", selected, 3},
		{"five hours", selected, 5},
		{"twelve hours", selected, 12},
		{"latitude above range", hiking.Coordinate{Latitude: math.Nextafter(90, 91), Longitude: selected.Longitude}, 2},
		{"latitude below range", hiking.Coordinate{Latitude: math.Nextafter(-90, -91), Longitude: selected.Longitude}, 2},
		{"longitude above range", hiking.Coordinate{Latitude: selected.Latitude, Longitude: math.Nextafter(180, 181)}, 2},
		{"longitude below range", hiking.Coordinate{Latitude: selected.Latitude, Longitude: math.Nextafter(-180, -181)}, 2},
		{"latitude NaN", hiking.Coordinate{Latitude: math.NaN(), Longitude: selected.Longitude}, 2},
		{"longitude infinite", hiking.Coordinate{Latitude: selected.Latitude, Longitude: math.Inf(-1)}, 2},
	} {
		t.Run(test.name, func(t *testing.T) {
			boundary, evaluator := boundaryWith(eligibility.Inside), &fakeEvaluator{result: partialResult()}
			useCase := newTestUseCase(boundary, evaluator)
			budgets := 0
			useCase.withBudget = func(parent context.Context, d time.Duration) (context.Context, context.CancelFunc) {
				budgets++
				return context.WithTimeout(parent, d)
			}

			got, err := useCase.Evaluate(context.Background(), locationexperience.Request{Selected: test.selected, Duration: test.duration})
			if !errors.Is(err, locationexperience.ErrInvalidRequest) || !reflect.DeepEqual(got, locationexperience.LocationEvaluation{}) {
				t.Fatalf("Evaluate = %+v, %v; want invalid request", got, err)
			}
			if len(boundary.calls) != 0 || len(evaluator.requests) != 0 || budgets != 0 {
				t.Errorf("effects before validation: eligibility %d, forecasts %d, budgets %d", len(boundary.calls), len(evaluator.requests), budgets)
			}
			assertUndisclosed(t, err)
		})
	}
}

func TestEvaluateAcceptsInclusiveCoordinateLimits(t *testing.T) {
	for _, limit := range []hiking.Coordinate{{Latitude: 90, Longitude: 180}, {Latitude: -90, Longitude: -180}} {
		boundary := boundaryWith(eligibility.Outside)
		_, err := newTestUseCase(boundary, &fakeEvaluator{}).Evaluate(context.Background(),
			locationexperience.Request{Selected: limit, Duration: locationexperience.TwoHours})
		if !errors.Is(err, locationexperience.ErrOutsideGalicia) || !reflect.DeepEqual(boundary.calls, []hiking.Coordinate{limit}) {
			t.Errorf("limit %+v: err %v, eligibility calls %+v", limit, err, boundary.calls)
		}
	}
}

func TestEvaluateRequestsNoForecastUnlessInside(t *testing.T) {
	failure := fmt.Errorf("%w: query boundary coverage: connection refused", eligibility.ErrUnavailable)
	for _, test := range []struct {
		name     string
		boundary *fakeBoundary
		want     []error
	}{
		{"outside", boundaryWith(eligibility.Outside), []error{locationexperience.ErrOutsideGalicia}},
		{"unavailable", &fakeBoundary{err: failure}, []error{locationexperience.ErrEligibilityUnavailable, eligibility.ErrUnavailable}},
		{"unknown outcome", boundaryWith(""), []error{locationexperience.ErrEligibilityUnavailable}},
	} {
		t.Run(test.name, func(t *testing.T) {
			evaluator := &fakeEvaluator{result: partialResult()}
			got, err := newTestUseCase(test.boundary, evaluator).Evaluate(context.Background(), request(locationexperience.TwoHours))
			for _, want := range test.want {
				if !errors.Is(err, want) {
					t.Errorf("err = %v, want %v", err, want)
				}
			}
			if !reflect.DeepEqual(got, locationexperience.LocationEvaluation{}) || len(evaluator.requests) != 0 {
				t.Errorf("result %+v after %d forecasts", got, len(evaluator.requests))
			}
			if !reflect.DeepEqual(test.boundary.calls, []hiking.Coordinate{selected}) {
				t.Errorf("eligibility calls = %+v, want the selected point once", test.boundary.calls)
			}
			assertUndisclosed(t, err)
		})
	}
}

func TestEvaluateRequestsOneSelectedPointWithoutAltitude(t *testing.T) {
	for _, duration := range []locationexperience.DurationHours{locationexperience.TwoHours, locationexperience.FourHours, locationexperience.SixHours} {
		t.Run(fmt.Sprintf("%dh", duration), func(t *testing.T) {
			evaluator := &fakeEvaluator{result: partialResult()}
			got, err := newTestUseCase(boundaryWith(eligibility.Inside), evaluator).Evaluate(context.Background(), request(duration))
			if err != nil {
				t.Fatalf("Evaluate: %v", err)
			}
			want := hiking.Request{Duration: hiking.Hours(duration),
				Points: []hiking.PointRequest{{Source: hiking.SourceCoordinate, Coordinate: selected}}}
			if !reflect.DeepEqual(evaluator.requests, []hiking.Request{want}) {
				t.Errorf("forecast requests = %+v, want %+v", evaluator.requests, want)
			}
			if len(evaluator.instants) != 1 || !isConsultedUTC(evaluator.instants[0]) {
				t.Errorf("clock instants = %v, want %v in UTC", evaluator.instants, consulted)
			}
			if got.Selected != selected || got.Duration != duration || !isConsultedUTC(got.ConsultedAt) {
				t.Errorf("identity = %+v, %d, %v", got.Selected, got.Duration, got.ConsultedAt)
			}
		})
	}
}

func isConsultedUTC(instant time.Time) bool {
	return instant.Equal(consulted) && instant.Location() == time.UTC
}

func TestEvaluateClassifiesHikingOutcome(t *testing.T) {
	queryFailed := &pointeval.Error{Code: pointeval.CodeQueryFailed, Cause: errors.New("provider status 502")}
	noHorizon := hiking.Result{PolicyVersion: "hiking-v1", Points: partialResult().Points, Windows: []hiking.Window{}, EmptyReason: hiking.EmptyNoHorizon}
	shorter := noHorizon
	shorter.EmptyReason = hiking.EmptyHorizonShorterThanDuration
	for _, test := range []struct {
		name       string
		result     hiking.Result
		err        error
		wantStatus locationexperience.EvaluationStatus
		wantReason locationexperience.EvaluationReason
		wantResult *hiking.Result
	}{
		{"partial ready with exterior provenance", partialResult(), nil, locationexperience.StatusReady, "", new(partialResult())},
		{"no horizon", noHorizon, nil, locationexperience.StatusNoForecast, locationexperience.ReasonNoHorizon, &noHorizon},
		{"horizon shorter", shorter, nil, locationexperience.StatusInsufficientHorizon, locationexperience.ReasonHorizonShorterThanDuration, &shorter},
		{"no usable run", hiking.Result{}, &pointeval.Error{Code: pointeval.CodeNoUsableRun}, locationexperience.StatusNoForecast, locationexperience.ReasonNoUsableRun, nil},
		{"query failed", hiking.Result{}, queryFailed, locationexperience.StatusTemporaryFailure, "", nil},
		{"unexpected error", hiking.Result{}, errors.New("defect"), locationexperience.StatusTemporaryFailure, "", nil},
	} {
		t.Run(test.name, func(t *testing.T) {
			boundary := boundaryWith(eligibility.Inside)
			got, err := newTestUseCase(boundary, &fakeEvaluator{result: test.result, err: test.err}).
				Evaluate(context.Background(), request(locationexperience.FourHours))
			if err != nil {
				t.Fatalf("Evaluate: %v", err)
			}
			evaluation := got.Evaluation
			if evaluation.Status != test.wantStatus || evaluation.Reason != test.wantReason || !reflect.DeepEqual(evaluation.Result, test.wantResult) {
				t.Errorf("evaluation = %+v, want %s/%s with %+v", evaluation, test.wantStatus, test.wantReason, test.wantResult)
			}
			wantCause := test.wantStatus == locationexperience.StatusTemporaryFailure
			if (evaluation.Cause != nil) != wantCause || (wantCause && !errors.Is(evaluation.Cause, test.err)) {
				t.Errorf("cause = %v, want %v", evaluation.Cause, test.err)
			}
			if !reflect.DeepEqual(boundary.calls, []hiking.Coordinate{selected}) {
				t.Errorf("eligibility calls = %+v, want only the selected point", boundary.calls)
			}
		})
	}
}

func TestEvaluateMapsBudgetExpiryByPhase(t *testing.T) {
	expiredQuery := &pointeval.Error{Code: pointeval.CodeQueryFailed, Cause: context.DeadlineExceeded}
	for _, test := range []struct {
		name          string
		boundaryErr   error
		expireIn      string // "eligibility" or "forecast"
		forecastErr   error
		wantErr       error
		wantForecasts int
	}{
		{"during eligibility", fmt.Errorf("%w: %w", eligibility.ErrUnavailable, context.DeadlineExceeded), "eligibility", nil,
			locationexperience.ErrEligibilityUnavailable, 0},
		{"between phases", nil, "eligibility", nil, nil, 0},
		{"during forecast", nil, "forecast", expiredQuery, nil, 1},
		{"late successful forecast", nil, "forecast", nil, nil, 1},
		{"late no usable run", nil, "forecast", &pointeval.Error{Code: pointeval.CodeNoUsableRun}, nil, 1},
	} {
		t.Run(test.name, func(t *testing.T) {
			var expire context.CancelCauseFunc
			boundary := boundaryWith(eligibility.Inside)
			boundary.err = test.boundaryErr
			evaluator := &fakeEvaluator{result: partialResult(), err: test.forecastErr}
			if test.expireIn == "eligibility" {
				boundary.onValidate = func() { expire(context.DeadlineExceeded) }
			} else {
				evaluator.onEvaluate = func() { expire(context.DeadlineExceeded) }
			}
			useCase := newTestUseCase(boundary, evaluator)
			var budgets []time.Duration
			useCase.withBudget = func(parent context.Context, d time.Duration) (context.Context, context.CancelFunc) {
				budgets = append(budgets, d)
				child, cancel := context.WithCancelCause(parent)
				expire = cancel
				return child, func() { cancel(nil) }
			}

			got, err := useCase.Evaluate(context.Background(), request(locationexperience.TwoHours))
			if !reflect.DeepEqual(budgets, []time.Duration{8 * time.Second}) || len(evaluator.requests) != test.wantForecasts {
				t.Errorf("budgets %v, forecasts %d", budgets, len(evaluator.requests))
			}
			assertExpiredBudget(t, got, err, test.wantErr)
		})
	}
}

// assertExpiredBudget expects wantErr from an expired budget, or, when
// wantErr is nil, a temporary failure caused by that expiry.
func assertExpiredBudget(t *testing.T, got locationexperience.LocationEvaluation, err, wantErr error) {
	t.Helper()
	if wantErr != nil {
		if !errors.Is(err, wantErr) || !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("err = %v, want %v from an expired budget", err, wantErr)
		}
		return
	}
	if err != nil || got.Evaluation.Status != locationexperience.StatusTemporaryFailure ||
		!errors.Is(got.Evaluation.Cause, context.DeadlineExceeded) || got.Evaluation.Result != nil {
		t.Errorf("Evaluate = %+v, %v; want temporary failure from an expired budget", got.Evaluation, err)
	}
}

func TestEvaluateCallerCancellationPrecedesEveryOutcome(t *testing.T) {
	for _, test := range []struct {
		name          string
		cancelIn      string // "before", "eligibility" or "forecast"
		boundaryErr   error
		wantChecks    int
		wantForecasts int
	}{
		{"before start", "before", nil, 0, 0},
		{"during inside eligibility", "eligibility", nil, 1, 0},
		{"during failed eligibility", "eligibility", fmt.Errorf("%w: %w", eligibility.ErrUnavailable, context.Canceled), 1, 0},
		{"after a ready forecast", "forecast", nil, 1, 1},
	} {
		t.Run(test.name, func(t *testing.T) {
			caller, cancel := context.WithCancel(context.Background())
			defer cancel()
			boundary := boundaryWith(eligibility.Inside)
			boundary.err = test.boundaryErr
			evaluator := &fakeEvaluator{result: partialResult()}
			switch test.cancelIn {
			case "before":
				cancel()
			case "eligibility":
				boundary.onValidate = cancel
			case "forecast":
				evaluator.onEvaluate = cancel
			}

			got, err := newTestUseCase(boundary, evaluator).Evaluate(caller, request(locationexperience.SixHours))
			if !errors.Is(err, context.Canceled) || errors.Is(err, locationexperience.ErrEligibilityUnavailable) {
				t.Errorf("err = %v, want only the caller's cancellation", err)
			}
			if !reflect.DeepEqual(got, locationexperience.LocationEvaluation{}) {
				t.Errorf("result after cancellation: %+v", got)
			}
			if len(boundary.calls) != test.wantChecks || len(evaluator.requests) != test.wantForecasts {
				t.Errorf("eligibility %d, forecasts %d", len(boundary.calls), len(evaluator.requests))
			}
		})
	}
}
