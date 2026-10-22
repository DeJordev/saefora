package publicapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sync/atomic"
	"testing"
	"time"

	"github.com/DeJordev/saefora/internal/forecast"
	"github.com/DeJordev/saefora/internal/forecast/pointquery"
	api "github.com/DeJordev/saefora/internal/generated"
	"github.com/DeJordev/saefora/internal/hiking"
	"github.com/DeJordev/saefora/internal/hiking/pointeval"
	"github.com/DeJordev/saefora/internal/locationexperience"
	"github.com/DeJordev/saefora/internal/locationexperience/eligibility"
	"github.com/DeJordev/saefora/internal/locationexperience/evaluate"
	"github.com/DeJordev/saefora/internal/locationexperience/providerlimit"
)

var busyModelRun = time.Date(2026, 10, 22, 0, 0, 0, 0, time.UTC)

// Latitudes the grid fake maps to distinct cells; only cachedLatitude's
// cell holds a cached generation.
const (
	missLatitude   = 42.8806123
	cachedLatitude = 43.1234567
	busyLongitude  = -8.5457321
)

type insideGalicia struct{}

func (insideGalicia) Validate(context.Context, float64, float64) (eligibility.Result, error) {
	return eligibility.Result{Outcome: eligibility.Inside, BoundaryEdition: "test"}, nil
}

type cellPerLatitude struct{}

func (cellPerLatitude) Normalize(_ context.Context, point forecast.Point) (forecast.PointGridCell, error) {
	index := int64(1)
	if point.Latitude == cachedLatitude {
		index = 2
	}
	return forecast.PointGridCell{EastingIndex: index, NorthingIndex: index, Center: point}, nil
}

// upstreamNumeric answers through answer; while gate is set, each call
// signals entered and waits for gate to close.
type upstreamNumeric struct {
	calls   atomic.Int32
	gate    chan struct{}
	entered chan struct{}
	answer  func(forecast.Point) (forecast.NumericForecast, error)
}

func (u *upstreamNumeric) FetchPointNumeric(_ context.Context, point forecast.Point) (forecast.NumericForecast, error) {
	u.calls.Add(1)
	if u.gate != nil {
		u.entered <- struct{}{}
		<-u.gate
	}
	return u.answer(point)
}

type upstreamSolar struct {
	calls atomic.Int32
	err   error
}

func (u *upstreamSolar) FetchSolar(_ context.Context, point forecast.Point, start, _ forecast.CivilDate) ([]forecast.SolarDay, []forecast.SolarAbsence, error) {
	u.calls.Add(1)
	return []forecast.SolarDay{{Point: point, Date: start}}, nil, u.err
}

type observedRun struct{}

func (observedRun) ObservePointRunAndRecordGap(context.Context, string, string, time.Time) (forecast.PointRunObservation, error) {
	return forecast.PointRunObservation{CandidateRunID: 7, ObservedRunID: 7}, nil
}

// pointCache holds a generation for the cached cell only and accepts fills.
type pointCache struct {
	fills  atomic.Int32
	cached forecast.PointGeneration
}

func (c *pointCache) CurrentObservedRun(context.Context, string, string) (forecast.ObservedRunIdentity, bool, error) {
	return forecast.ObservedRunIdentity{ID: 7, ModelRun: busyModelRun}, true, nil
}

func (c *pointCache) Get(_ context.Context, _ forecast.RunID, cell forecast.PointGridCell) (forecast.PointGeneration, bool, error) {
	return c.cached, cell.EastingIndex == 2, nil
}

func (c *pointCache) Fill(_ context.Context, generation forecast.PointGeneration) (forecast.PointGeneration, error) {
	c.fills.Add(1)
	return generation, nil
}

// numericRun returns twelve hourly temperatures for point in busyModelRun.
func numericRun(point forecast.Point) forecast.NumericForecast {
	run := forecast.NumericForecast{Model: "WRF", Grid: "1km", ModelRun: busyModelRun}
	for hour := 2; hour < 14; hour++ {
		run.Values = append(run.Values, forecast.NumericValue{Model: "WRF", Grid: "1km", ModelRun: busyModelRun,
			ValidInstant: busyModelRun.Add(time.Duration(hour) * time.Hour), Variable: forecast.VariableAirTemperature,
			Unit: forecast.UnitDegreesCelsius, Value: 15, RequestedPoint: point, EffectivePoint: point})
	}
	return run
}

// chain is the actual limiter → point query → point evaluation → location
// evaluation → HTTP adapter path with controlled I/O at its ports.
type chain struct {
	handler Handler
	numeric *upstreamNumeric
	solar   *upstreamSolar
	cache   *pointCache
	logs    *bytes.Buffer
}

func newChain(limited bool) *chain {
	c := &chain{numeric: &upstreamNumeric{answer: func(p forecast.Point) (forecast.NumericForecast, error) { return numericRun(p), nil }},
		solar: &upstreamSolar{}, logs: &bytes.Buffer{}}
	cachedPoint := forecast.Point{Latitude: cachedLatitude, Longitude: busyLongitude}
	c.cache = &pointCache{cached: forecast.PointGeneration{RunID: 7, Values: numericRun(cachedPoint).Values}}
	var numeric pointquery.NumericProvider = c.numeric
	if limited {
		numeric = providerlimit.New(c.numeric)
	}
	clock := func() time.Time { return busyModelRun.Add(time.Hour) }
	query := pointquery.NewService(cellPerLatitude{}, numeric, c.solar, observedRun{}, c.cache, clock)
	point := func(ctx context.Context, request hiking.Request, clock func() time.Time) (hiking.Result, error) {
		return pointeval.Evaluate(ctx, request, query, clock)
	}
	c.handler = NewHandler(evaluate.NewUseCase(insideGalicia{}, point, clock), slog.New(slog.NewJSONHandler(c.logs, nil)))
	return c
}

// saturate occupies every numeric slot with a held miss and returns a
// function that releases them and collects their responses.
func (c *chain) saturate(t *testing.T) (release func() []api.EvaluateLocationResponseObject) {
	t.Helper()
	c.numeric.gate, c.numeric.entered = make(chan struct{}), make(chan struct{})
	responses := make(chan api.EvaluateLocationResponseObject, providerlimit.Capacity)
	for range providerlimit.Capacity {
		go func() {
			response, err := c.handler.EvaluateLocation(context.Background(), consultation(missLatitude))
			if err != nil {
				t.Errorf("held consultation: %v", err)
			}
			responses <- response
		}()
		<-c.numeric.entered
	}
	return func() []api.EvaluateLocationResponseObject {
		close(c.numeric.gate)
		collected := make([]api.EvaluateLocationResponseObject, 0, providerlimit.Capacity)
		for range providerlimit.Capacity {
			collected = append(collected, <-responses)
		}
		c.numeric.gate = nil
		return collected
	}
}

func consultation(latitude float64) api.EvaluateLocationRequestObject {
	return api.EvaluateLocationRequestObject{Body: &api.LocationEvaluationRequest{
		Latitude: latitude, Longitude: busyLongitude, DurationHours: api.LocationDurationHours2}}
}

// outcomeStatus returns the evaluation status of a 200 response, or the
// HTTP status and refusal code of a 503.
func outcomeStatus(t *testing.T, response api.EvaluateLocationResponseObject) string {
	t.Helper()
	switch r := response.(type) {
	case api.EvaluateLocation200JSONResponse:
		encoded, err := json.Marshal(r.Body)
		if err != nil {
			t.Fatalf("encode response: %v", err)
		}
		var body struct {
			Evaluation struct{ Status string } `json:"evaluation"`
		}
		if err := json.Unmarshal(encoded, &body); err != nil {
			t.Fatalf("decode response: %v", err)
		}
		return body.Evaluation.Status
	case api.EvaluateLocation503JSONResponse:
		if r.Headers.CacheControl != cacheControlNoStore {
			t.Fatalf("Cache-Control = %q, want no-store", r.Headers.CacheControl)
		}
		return fmt.Sprintf("503 %s", r.Body.Code)
	default:
		t.Fatalf("response = %#v, want 200 or 503", response)
		return ""
	}
}

// consult answers one consultation of latitude and returns its outcome.
func (c *chain) consult(t *testing.T, latitude float64) string {
	t.Helper()
	response, err := c.handler.EvaluateLocation(context.Background(), consultation(latitude))
	if err != nil {
		t.Fatalf("consultation: %v", err)
	}
	return outcomeStatus(t, response)
}

func TestNumericSaturationAnswersBusyWithoutUpstreamWork(t *testing.T) {
	c := newChain(true)
	release := c.saturate(t)
	defer release()
	c.logs.Reset()

	if got := c.consult(t, missLatitude); got != "503 busy" {
		t.Fatalf("saturated miss = %s, want 503 busy", got)
	}
	if calls, solar := c.numeric.calls.Load(), c.solar.calls.Load(); calls != providerlimit.Capacity || solar != 0 {
		t.Fatalf("upstream numeric/solar calls = %d/%d, want %d/0", calls, solar, providerlimit.Capacity)
	}
	if c.logs.Len() != 0 {
		t.Fatalf("busy refusal logged %q", c.logs.String())
	}
}

func TestNumericSaturationReleasesAdmittedFetchesToSolarAndLaterWork(t *testing.T) {
	c := newChain(true)
	release := c.saturate(t)
	if got := c.consult(t, missLatitude); got != "503 busy" {
		t.Fatalf("saturated miss = %s, want 503 busy", got)
	}

	for _, held := range release() {
		if got := outcomeStatus(t, held); got != string(locationexperience.StatusReady) {
			t.Fatalf("admitted consultation = %s, want ready", got)
		}
	}
	if solar, fills := c.solar.calls.Load(), c.cache.fills.Load(); solar != providerlimit.Capacity || fills != providerlimit.Capacity {
		t.Fatalf("admitted fetches reached solar/cache %d/%d times, want %d each", solar, fills, providerlimit.Capacity)
	}
	if got := c.consult(t, missLatitude); got != string(locationexperience.StatusReady) {
		t.Fatalf("consultation after release = %s, want ready", got)
	}
	if calls := c.numeric.calls.Load(); calls != providerlimit.Capacity+1 {
		t.Fatalf("numeric calls after release = %d, want %d", calls, providerlimit.Capacity+1)
	}
}

func TestNumericSaturationLetsCachedConsultationsThrough(t *testing.T) {
	c := newChain(true)
	release := c.saturate(t)
	defer release()

	if got := c.consult(t, cachedLatitude); got != string(locationexperience.StatusReady) {
		t.Fatalf("cached consultation during saturation = %s, want ready", got)
	}
	if calls := c.numeric.calls.Load(); calls != providerlimit.Capacity {
		t.Fatalf("cached consultation reached upstream: %d numeric calls", calls)
	}
}

func TestNumericLimitPreservesOrdinaryOutcomes(t *testing.T) {
	tests := map[string]struct {
		arrange func(*chain)
		want    locationexperience.EvaluationStatus
	}{
		"upstream failure": {func(c *chain) {
			c.numeric.answer = func(forecast.Point) (forecast.NumericForecast, error) {
				return forecast.NumericForecast{}, errors.New("upstream failed")
			}
		}, locationexperience.StatusTemporaryFailure},
		"solar failure": {func(c *chain) { c.solar.err = errors.New("solar failed") }, locationexperience.StatusReady},
		"no run": {func(c *chain) {
			c.numeric.answer = func(forecast.Point) (forecast.NumericForecast, error) {
				return forecast.NumericForecast{Model: "WRF", Grid: "1km"}, nil
			}
		}, locationexperience.StatusNoForecast},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			for _, limited := range []bool{false, true} {
				c := newChain(limited)
				test.arrange(c)
				response, err := c.handler.EvaluateLocation(context.Background(), consultation(missLatitude))
				if err != nil {
					t.Fatalf("consultation (limited %t): %v", limited, err)
				}
				if got := outcomeStatus(t, response); got != string(test.want) {
					t.Fatalf("outcome (limited %t) = %s, want %s", limited, got, test.want)
				}
			}
		})
	}
}

func TestInterruptionPrevailsOverNumericSaturation(t *testing.T) {
	busy := locationexperience.LocationEvaluation{Duration: locationexperience.TwoHours, Evaluation: locationexperience.Evaluation{
		Status: locationexperience.StatusTemporaryFailure, Cause: fmt.Errorf("query: %w", providerlimit.ErrBusy)}}

	caller, cancel := context.WithCancel(context.Background())
	cancelling := NewHandler(budgetEvaluator(func(context.Context, locationexperience.Request) (locationexperience.LocationEvaluation, error) {
		cancel()
		return busy, nil
	}), slog.New(slog.DiscardHandler))
	if response, err := cancelling.EvaluateLocation(caller, consultation(missLatitude)); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled caller = %#v, %v; want context.Canceled", response, err)
	}

	expiring := NewHandler(budgetEvaluator(func(context.Context, locationexperience.Request) (locationexperience.LocationEvaluation, error) {
		return busy, nil
	}), slog.New(slog.DiscardHandler))
	expiring.withBudget = func(ctx context.Context, _ time.Duration) (context.Context, context.CancelFunc) {
		return &projectionDeadline{Context: ctx, expired: true, done: make(chan struct{})}, func() {}
	}
	response, err := expiring.EvaluateLocation(context.Background(), consultation(missLatitude))
	if err != nil {
		t.Fatalf("expired budget: %v", err)
	}
	if got := outcomeStatus(t, response); got != string(locationexperience.StatusTemporaryFailure) {
		t.Fatalf("expired budget = %s, want temporary_failure", got)
	}
}
