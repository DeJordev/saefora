package publicapi_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"reflect"
	"strings"
	"sync"
	"testing"

	api "github.com/DeJordev/saefora/internal/generated"
	"github.com/DeJordev/saefora/internal/hiking"
	"github.com/DeJordev/saefora/internal/locationexperience"
	"github.com/DeJordev/saefora/internal/locationexperience/publicapi"
)

// Sentinel coordinate digits that must never reach a log or an error.
const (
	sentinelLatitude  = 42.8806123
	sentinelLongitude = -8.5457321
)

// fakeEvaluator answers every consultation through answer and records each
// request it receives.
type fakeEvaluator struct {
	answer func(context.Context, locationexperience.Request) (locationexperience.LocationEvaluation, error)

	mu       sync.Mutex
	requests []locationexperience.Request
}

func (f *fakeEvaluator) Evaluate(ctx context.Context, request locationexperience.Request) (locationexperience.LocationEvaluation, error) {
	f.mu.Lock()
	f.requests = append(f.requests, request)
	f.mu.Unlock()
	return f.answer(ctx, request)
}

func (f *fakeEvaluator) calls() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.requests)
}

func answering(evaluation locationexperience.LocationEvaluation, err error) *fakeEvaluator {
	return &fakeEvaluator{answer: func(context.Context, locationexperience.Request) (locationexperience.LocationEvaluation, error) {
		return evaluation, err
	}}
}

// newLogger returns a JSON logger writing to the returned buffer.
func newLogger() (*slog.Logger, *bytes.Buffer) {
	var logs bytes.Buffer
	return slog.New(slog.NewJSONHandler(&logs, nil)), &logs
}

func validRequest() api.EvaluateLocationRequestObject {
	return api.EvaluateLocationRequestObject{Body: &api.LocationEvaluationRequest{
		Latitude: sentinelLatitude, Longitude: sentinelLongitude, DurationHours: api.LocationDurationHours4,
	}}
}

// refusal returns the code of a documented location refusal and its status,
// failing for any other response.
func refusal(t *testing.T, response api.EvaluateLocationResponseObject) (int, api.LocationApiErrorCode) {
	t.Helper()
	switch r := response.(type) {
	case api.EvaluateLocation400JSONResponse:
		assertNoStore(t, r.Headers.CacheControl)
		return 400, r.Body.Code
	case api.EvaluateLocation422JSONResponse:
		assertNoStore(t, r.Headers.CacheControl)
		return 422, r.Body.Code
	case api.EvaluateLocation503JSONResponse:
		assertNoStore(t, r.Headers.CacheControl)
		return 503, r.Body.Code
	default:
		t.Fatalf("response = %#v, want a location refusal", response)
		return 0, ""
	}
}

func assertNoStore(t *testing.T, cacheControl string) {
	t.Helper()
	if cacheControl != "no-store" {
		t.Fatalf("Cache-Control = %q, want no-store", cacheControl)
	}
}

// assertSafe fails when text discloses the sentinel coordinate or a cause.
func assertSafe(t *testing.T, text string) {
	t.Helper()
	assertNoCoordinate(t, text)
	if strings.Contains(text, privateCause) {
		t.Fatalf("%q discloses the cause", text)
	}
}

func assertNoCoordinate(t *testing.T, text string) {
	t.Helper()
	for _, axis := range []string{"42.8806123", "8.5457321"} {
		if strings.Contains(text, axis) {
			t.Fatalf("%q discloses the coordinate axis %s", text, axis)
		}
	}
}

func TestEvaluateLocationConsultsTheExactSelectedPointOnce(t *testing.T) {
	for _, duration := range []api.LocationDurationHours{api.LocationDurationHours2, api.LocationDurationHours4, api.LocationDurationHours6} {
		t.Run(fmt.Sprint(duration), func(t *testing.T) {
			evaluator := answering(ready(favorableWindow(10)), nil)
			logger, logs := newLogger()
			request := validRequest()
			request.Body.DurationHours = duration

			_, err := publicapi.NewHandler(evaluator, logger).EvaluateLocation(context.Background(), request)
			if err != nil {
				t.Fatalf("EvaluateLocation: %v", err)
			}

			want := []locationexperience.Request{{
				Selected: hiking.Coordinate{Latitude: sentinelLatitude, Longitude: sentinelLongitude},
				Duration: locationexperience.DurationHours(duration),
			}}
			if !reflect.DeepEqual(evaluator.requests, want) {
				t.Fatalf("requests = %#v, want %#v", evaluator.requests, want)
			}
			if logs.Len() != 0 {
				t.Fatalf("logs = %s, want none", logs)
			}
		})
	}
}

func TestEvaluateLocationAnswersEveryMeteorologicalOutcome(t *testing.T) {
	noRun := testEvaluation(locationexperience.Evaluation{Status: locationexperience.StatusNoForecast, Reason: locationexperience.ReasonNoUsableRun})
	tests := map[string]locationexperience.LocationEvaluation{
		"ready":                ready(favorableWindow(10)),
		"no usable run":        noRun,
		"no horizon":           testEvaluation(noHorizon()),
		"insufficient horizon": testEvaluation(insufficientHorizon()),
		"temporary failure": testEvaluation(locationexperience.Evaluation{
			Status: locationexperience.StatusTemporaryFailure, Cause: errors.New(privateCause)}),
	}
	for name, evaluation := range tests {
		t.Run(name, func(t *testing.T) {
			logger, _ := newLogger()
			response, err := publicapi.NewHandler(answering(evaluation, nil), logger).EvaluateLocation(context.Background(), validRequest())
			if err != nil {
				t.Fatalf("EvaluateLocation: %v", err)
			}

			want, err := publicapi.Response(evaluation)
			if err != nil {
				t.Fatalf("project: %v", err)
			}
			ok, isOK := response.(api.EvaluateLocation200JSONResponse)
			if !isOK {
				t.Fatalf("response = %#v, want 200", response)
			}
			assertNoStore(t, ok.Headers.CacheControl)
			if !reflect.DeepEqual(ok.Body, want) {
				t.Fatalf("body = %#v, want the projection %#v", ok.Body, want)
			}
		})
	}
}

func TestEvaluateLocationRefusesInvalidInputBeforeConsulting(t *testing.T) {
	tests := map[string]func(*api.EvaluateLocationRequestObject){
		"missing body":         func(r *api.EvaluateLocationRequestObject) { r.Body = nil },
		"zero duration":        func(r *api.EvaluateLocationRequestObject) { r.Body.DurationHours = 0 },
		"unsupported duration": func(r *api.EvaluateLocationRequestObject) { r.Body.DurationHours = 3 },
		"latitude too high":    func(r *api.EvaluateLocationRequestObject) { r.Body.Latitude = 90.0001 },
		"latitude too low":     func(r *api.EvaluateLocationRequestObject) { r.Body.Latitude = -90.0001 },
		"latitude NaN":         func(r *api.EvaluateLocationRequestObject) { r.Body.Latitude = math.NaN() },
		"longitude too high":   func(r *api.EvaluateLocationRequestObject) { r.Body.Longitude = 180.0001 },
		"longitude too low":    func(r *api.EvaluateLocationRequestObject) { r.Body.Longitude = -180.0001 },
		"longitude infinite":   func(r *api.EvaluateLocationRequestObject) { r.Body.Longitude = math.Inf(-1) },
	}
	for name, mutate := range tests {
		t.Run(name, func(t *testing.T) {
			evaluator := answering(ready(favorableWindow(10)), nil)
			logger, logs := newLogger()
			request := validRequest()
			mutate(&request)

			response, err := publicapi.NewHandler(evaluator, logger).EvaluateLocation(context.Background(), request)
			if err != nil {
				t.Fatalf("EvaluateLocation: %v", err)
			}

			if status, code := refusal(t, response); status != 400 || code != api.LocationApiErrorCodeInvalidRequest {
				t.Fatalf("refusal = %d %s, want 400 invalid_request", status, code)
			}
			if evaluator.calls() != 0 {
				t.Fatalf("evaluator called %d times, want 0", evaluator.calls())
			}
			if logs.Len() != 0 {
				t.Fatalf("logs = %s, want none", logs)
			}
		})
	}
}

func TestEvaluateLocationAcceptsTheInclusiveAxisLimits(t *testing.T) {
	for _, axes := range [][2]float64{{90, 180}, {-90, -180}} {
		evaluator := answering(locationexperience.LocationEvaluation{}, locationexperience.ErrOutsideGalicia)
		logger, _ := newLogger()
		request := validRequest()
		request.Body.Latitude, request.Body.Longitude = axes[0], axes[1]

		response, err := publicapi.NewHandler(evaluator, logger).EvaluateLocation(context.Background(), request)
		if err != nil {
			t.Fatalf("EvaluateLocation(%v): %v", axes, err)
		}
		if status, _ := refusal(t, response); status != 422 || evaluator.calls() != 1 {
			t.Fatalf("axes %v: status %d after %d consultations, want 422 after 1", axes, status, evaluator.calls())
		}
	}
}

func TestEvaluateLocationMapsConsultationRefusals(t *testing.T) {
	tests := map[string]struct {
		err    error
		status int
		code   api.LocationApiErrorCode
		logged bool
	}{
		"invalid request": {fmt.Errorf("%w: duration", locationexperience.ErrInvalidRequest), 400, api.LocationApiErrorCodeInvalidRequest, false},
		"outside Galicia": {locationexperience.ErrOutsideGalicia, 422, api.LocationApiErrorCodeOutsideGalicia, false},
		"eligibility unavailable": {fmt.Errorf("%w: %w", locationexperience.ErrEligibilityUnavailable, errors.New(privateCause)),
			503, api.LocationApiErrorCodeEligibilityUnavailable, true},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			logger, logs := newLogger()
			response, err := publicapi.NewHandler(answering(locationexperience.LocationEvaluation{}, test.err), logger).
				EvaluateLocation(context.Background(), validRequest())
			if err != nil {
				t.Fatalf("EvaluateLocation: %v", err)
			}

			if status, code := refusal(t, response); status != test.status || code != test.code {
				t.Fatalf("refusal = %d %s, want %d %s", status, code, test.status, test.code)
			}
			assertLogged(t, logs, test.logged)
		})
	}
}

func TestEvaluateLocationReturnsDefectsForTheGenericError(t *testing.T) {
	incoherent := ready()
	incoherent.Evaluation.Result.Windows = []hiking.Window{}
	tests := map[string]struct {
		evaluator *fakeEvaluator
		want      error
	}{
		"consultation defect": {answering(locationexperience.LocationEvaluation{}, errors.New(privateCause)), nil},
		"projection defect":   {answering(incoherent, nil), publicapi.ErrProjection},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			logger, logs := newLogger()
			response, err := publicapi.NewHandler(test.evaluator, logger).EvaluateLocation(context.Background(), validRequest())

			if err == nil || response != nil {
				t.Fatalf("EvaluateLocation = %#v, %v; want only an error", response, err)
			}
			if test.want != nil && !errors.Is(err, test.want) {
				t.Fatalf("error = %v, want %v", err, test.want)
			}
			// The error preserves its cause for the transport, which neither
			// logs nor writes it, but never names the selected coordinate.
			assertNoCoordinate(t, err.Error())
			if logs.Len() != 0 {
				t.Fatalf("logs = %s, want none: the transport logs returned errors", logs)
			}
		})
	}
}

func TestEvaluateLocationLogsATemporaryFailureOnceWithoutItsCause(t *testing.T) {
	evaluation := testEvaluation(locationexperience.Evaluation{
		Status: locationexperience.StatusTemporaryFailure, Cause: errors.New(privateCause)})
	evaluation.Selected = hiking.Coordinate{Latitude: sentinelLatitude, Longitude: sentinelLongitude}
	logger, logs := newLogger()

	if _, err := publicapi.NewHandler(answering(evaluation, nil), logger).EvaluateLocation(context.Background(), validRequest()); err != nil {
		t.Fatalf("EvaluateLocation: %v", err)
	}

	assertLogged(t, logs, true)
}

// assertLogged checks that exactly one safe record was written when logged,
// and none otherwise.
func assertLogged(t *testing.T, logs *bytes.Buffer, logged bool) {
	t.Helper()
	records := strings.Count(logs.String(), "\n")
	if want := map[bool]int{true: 1, false: 0}[logged]; records != want {
		t.Fatalf("%d log records, want %d: %s", records, want, logs)
	}
	assertSafe(t, logs.String())
}
