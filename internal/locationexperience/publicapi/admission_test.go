package publicapi_test

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	api "github.com/DeJordev/saefora/internal/generated"
	"github.com/DeJordev/saefora/internal/locationexperience"
	"github.com/DeJordev/saefora/internal/locationexperience/publicapi"
)

// evaluationSlots is the documented number of concurrent consultations.
const evaluationSlots = 16

// blocking returns an evaluator that reports each of the first sixteen
// consultations on entered and holds it until release is closed. Every
// consultation answers ready, so a seventeenth admission fails the test
// instead of hanging it.
func blocking() (evaluator *fakeEvaluator, entered <-chan struct{}, release chan struct{}) {
	enteredCh := make(chan struct{}, evaluationSlots)
	release = make(chan struct{})
	var held atomic.Int32
	evaluator = &fakeEvaluator{answer: func(context.Context, locationexperience.Request) (locationexperience.LocationEvaluation, error) {
		if held.Add(1) <= evaluationSlots {
			enteredCh <- struct{}{}
			<-release
		}
		return ready(favorableWindow(10)), nil
	}}
	return evaluator, enteredCh, release
}

// occupy starts one consultation per slot through copies of handler and
// returns once all of them are inside the evaluator. finish waits for them
// and returns the first that did not answer 200.
func occupy(handler publicapi.Handler, entered <-chan struct{}) (finish func() error) {
	var wg sync.WaitGroup
	results := make(chan error, evaluationSlots)
	for range evaluationSlots {
		wg.Add(1)
		go func(copied publicapi.Handler) {
			defer wg.Done()
			response, err := copied.EvaluateLocation(context.Background(), validRequest())
			if _, ok := response.(api.EvaluateLocation200JSONResponse); err == nil && !ok {
				err = fmt.Errorf("response = %#v, want 200", response)
			}
			results <- err
		}(handler)
	}
	for range evaluationSlots {
		<-entered
	}
	return func() error {
		wg.Wait()
		close(results)
		for err := range results {
			if err != nil {
				return err
			}
		}
		return nil
	}
}

func TestEvaluateLocationAdmitsSixteenConcurrentConsultations(t *testing.T) {
	evaluator, entered, release := blocking()
	logger, _ := newLogger()
	handler := publicapi.NewHandler(evaluator, logger)
	finish := occupy(handler, entered)

	copied := handler
	response, err := copied.EvaluateLocation(context.Background(), validRequest())
	if err != nil {
		t.Fatalf("17th EvaluateLocation: %v", err)
	}
	if status, code := refusal(t, response); status != 503 || code != api.LocationApiErrorCodeBusy {
		t.Fatalf("17th refusal = %d %s, want 503 busy", status, code)
	}
	if evaluator.calls() != evaluationSlots {
		t.Fatalf("evaluator called %d times, want %d: a refused request must not consult", evaluator.calls(), evaluationSlots)
	}

	close(release)
	if err := finish(); err != nil {
		t.Fatalf("admitted consultation: %v", err)
	}
	if _, err := handler.EvaluateLocation(context.Background(), validRequest()); err != nil || evaluator.calls() != evaluationSlots+1 {
		t.Fatalf("after release: err %v, %d consultations; want a consulted request", err, evaluator.calls())
	}
}

func TestEvaluateLocationReleasesItsSlotOnEveryExit(t *testing.T) {
	incoherent := ready()
	incoherent.Evaluation.Result.Windows = nil
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	tests := map[string]struct {
		ctx       context.Context
		evaluator *fakeEvaluator
	}{
		"success":             {context.Background(), answering(ready(favorableWindow(10)), nil)},
		"refusal":             {context.Background(), answering(locationexperience.LocationEvaluation{}, locationexperience.ErrOutsideGalicia)},
		"consultation defect": {context.Background(), answering(locationexperience.LocationEvaluation{}, errors.New(privateCause))},
		"projection defect":   {context.Background(), answering(incoherent, nil)},
		"caller cancellation": {cancelled, answering(locationexperience.LocationEvaluation{}, context.Canceled)},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			logger, _ := newLogger()
			handler := publicapi.NewHandler(test.evaluator, logger)

			// One more sequential request than slots: a leaked slot per
			// request would refuse the last one as busy without consulting.
			for i := range evaluationSlots + 1 {
				response, _ := handler.EvaluateLocation(test.ctx, validRequest())
				if r, ok := response.(api.EvaluateLocation503JSONResponse); ok {
					t.Fatalf("request %d refused as %s", i+1, r.Body.Code)
				}
			}
			if test.evaluator.calls() != evaluationSlots+1 {
				t.Fatalf("evaluator called %d times, want %d", test.evaluator.calls(), evaluationSlots+1)
			}
		})
	}
}

func TestEvaluateLocationLetsCallerCancellationWinOverLateOutcomes(t *testing.T) {
	incoherent := ready()
	incoherent.Evaluation.Result.Windows = nil
	temporaryFailure := testEvaluation(locationexperience.Evaluation{
		Status: locationexperience.StatusTemporaryFailure, Cause: errors.New(privateCause)})
	tests := map[string]struct {
		evaluation locationexperience.LocationEvaluation
		err        error
	}{
		"late success":           {ready(favorableWindow(10)), nil},
		"late temporary failure": {temporaryFailure, nil},
		"late projection defect": {incoherent, nil},
		"late outside":           {locationexperience.LocationEvaluation{}, locationexperience.ErrOutsideGalicia},
		"late unavailable": {locationexperience.LocationEvaluation{},
			fmt.Errorf("%w: %w", locationexperience.ErrEligibilityUnavailable, errors.New(privateCause))},
		"late defect": {locationexperience.LocationEvaluation{}, errors.New(privateCause)},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			evaluator := &fakeEvaluator{answer: func(context.Context, locationexperience.Request) (locationexperience.LocationEvaluation, error) {
				cancel()
				return test.evaluation, test.err
			}}
			logger, logs := newLogger()

			response, err := publicapi.NewHandler(evaluator, logger).EvaluateLocation(ctx, validRequest())

			if response != nil || !errors.Is(err, context.Canceled) {
				t.Fatalf("EvaluateLocation = %#v, %v; want only the caller's cancellation", response, err)
			}
			assertSafe(t, err.Error())
			if logs.Len() != 0 {
				t.Fatalf("logs = %s, want none for a caller that has gone", logs)
			}
		})
	}
}

func TestEvaluateLocationReturnsTheCallerDeadline(t *testing.T) {
	tests := map[string]func(context.Context) (locationexperience.LocationEvaluation, error){
		"reported by the consultation": func(ctx context.Context) (locationexperience.LocationEvaluation, error) {
			return locationexperience.LocationEvaluation{}, fmt.Errorf("evaluate location: %w", ctx.Err())
		},
		"after a late success": func(context.Context) (locationexperience.LocationEvaluation, error) {
			return ready(favorableWindow(10)), nil
		},
	}
	for name, answer := range tests {
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithDeadline(context.Background(), time.Unix(0, 0))
			defer cancel()
			evaluator := &fakeEvaluator{answer: func(ctx context.Context, _ locationexperience.Request) (locationexperience.LocationEvaluation, error) {
				return answer(ctx)
			}}
			logger, logs := newLogger()

			response, err := publicapi.NewHandler(evaluator, logger).EvaluateLocation(ctx, validRequest())

			if response != nil || !errors.Is(err, context.DeadlineExceeded) {
				t.Fatalf("EvaluateLocation = %#v, %v; want only the caller's deadline", response, err)
			}
			if logs.Len() != 0 {
				t.Fatalf("logs = %s, want none: the transport logs returned errors", logs)
			}
		})
	}
}

func TestEvaluateLocationKeepsInternalBudgetExpiryPhaseSpecific(t *testing.T) {
	t.Run("before eligibility", func(t *testing.T) {
		expired := fmt.Errorf("%w: %w", locationexperience.ErrEligibilityUnavailable, context.DeadlineExceeded)
		logger, logs := newLogger()

		response, err := publicapi.NewHandler(answering(locationexperience.LocationEvaluation{}, expired), logger).
			EvaluateLocation(context.Background(), validRequest())
		if err != nil {
			t.Fatalf("EvaluateLocation: %v", err)
		}

		if status, code := refusal(t, response); status != 503 || code != api.LocationApiErrorCodeEligibilityUnavailable {
			t.Fatalf("refusal = %d %s, want 503 eligibility_unavailable", status, code)
		}
		assertLogged(t, logs, true)
	})
	t.Run("forecast phase", func(t *testing.T) {
		expired := testEvaluation(locationexperience.Evaluation{
			Status: locationexperience.StatusTemporaryFailure, Cause: context.DeadlineExceeded})
		logger, logs := newLogger()

		response, err := publicapi.NewHandler(answering(expired, nil), logger).EvaluateLocation(context.Background(), validRequest())
		if err != nil {
			t.Fatalf("EvaluateLocation: %v", err)
		}

		ok, isOK := response.(api.EvaluateLocation200JSONResponse)
		if !isOK {
			t.Fatalf("response = %#v, want 200", response)
		}
		if status, _ := ok.Body.Evaluation.Discriminator(); status != string(locationexperience.StatusTemporaryFailure) {
			t.Fatalf("status = %q, want temporary_failure", status)
		}
		assertLogged(t, logs, true)
	})
}

func TestEvaluateLocationAddsNoBudgetOfItsOwn(t *testing.T) {
	deadline := time.Date(2100, 1, 1, 0, 0, 0, 0, time.UTC)
	withDeadline, cancel := context.WithDeadline(context.Background(), deadline)
	defer cancel()
	tests := map[string]struct {
		ctx  context.Context
		want time.Time
		has  bool
	}{
		"caller without deadline": {context.Background(), time.Time{}, false},
		"caller with deadline":    {withDeadline, deadline, true},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			var got time.Time
			var has bool
			evaluator := &fakeEvaluator{answer: func(ctx context.Context, _ locationexperience.Request) (locationexperience.LocationEvaluation, error) {
				got, has = ctx.Deadline()
				return locationexperience.LocationEvaluation{}, locationexperience.ErrOutsideGalicia
			}}
			logger, _ := newLogger()

			if _, err := publicapi.NewHandler(evaluator, logger).EvaluateLocation(test.ctx, validRequest()); err != nil {
				t.Fatalf("EvaluateLocation: %v", err)
			}

			if has != test.has || !got.Equal(test.want) {
				t.Fatalf("consultation deadline = %v, %t; want %v, %t: the use case owns the eight-second budget", got, has, test.want, test.has)
			}
		})
	}
}
