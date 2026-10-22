package publicapi

import (
	"context"
	"errors"
	"log/slog"
	"testing"
	"time"

	api "github.com/DeJordev/saefora/internal/generated"
	"github.com/DeJordev/saefora/internal/locationexperience"
)

type budgetEvaluator func(context.Context, locationexperience.Request) (locationexperience.LocationEvaluation, error)

func (f budgetEvaluator) Evaluate(ctx context.Context, request locationexperience.Request) (locationexperience.LocationEvaluation, error) {
	return f(ctx, request)
}

// projectionDeadline expires at the controlled projection boundary.
type projectionDeadline struct {
	context.Context
	expired bool
	done    chan struct{}
}

func (c *projectionDeadline) Err() error {
	if c.expired {
		return context.DeadlineExceeded
	}
	return nil
}

func (c *projectionDeadline) Done() <-chan struct{} { return c.done }

func TestConsultationOwnsOneBudgetThroughProjection(t *testing.T) {
	caller := context.Background()
	bounded, cancel := context.WithCancel(caller)
	defer cancel()
	projected := false
	evaluator := budgetEvaluator(func(ctx context.Context, _ locationexperience.Request) (locationexperience.LocationEvaluation, error) {
		if ctx != bounded {
			t.Fatal("consultation did not receive the owned budget")
		}
		return locationexperience.LocationEvaluation{Duration: locationexperience.TwoHours,
			Evaluation: locationexperience.Evaluation{Status: locationexperience.StatusNoForecast, Reason: locationexperience.ReasonNoUsableRun}}, nil
	})
	handler := NewHandler(evaluator, slog.New(slog.DiscardHandler))
	handler.withBudget = func(ctx context.Context, duration time.Duration) (context.Context, context.CancelFunc) {
		if ctx != caller || duration != 8*time.Second {
			t.Fatalf("budget parent/duration = %v, %v", ctx, duration)
		}
		return bounded, func() {
			if !projected {
				t.Error("budget released before projection")
			}
			cancel()
		}
	}
	handler.project = func(evaluation locationexperience.LocationEvaluation) (api.LocationEvaluationResponse, error) {
		if bounded.Err() != nil {
			t.Fatal("budget already released during projection")
		}
		projected = true
		return Response(evaluation)
	}
	if _, err := handler.EvaluateLocation(caller, api.EvaluateLocationRequestObject{Body: &api.LocationEvaluationRequest{DurationHours: 2}}); err != nil {
		t.Fatal(err)
	}
	if !errors.Is(bounded.Err(), context.Canceled) {
		t.Fatal("budget not released after projection")
	}
}

func TestBudgetExpiryDuringProjectionDiscardsTheLateOutcome(t *testing.T) {
	ctx := &projectionDeadline{Context: context.Background(), done: make(chan struct{})}
	evaluator := budgetEvaluator(func(context.Context, locationexperience.Request) (locationexperience.LocationEvaluation, error) {
		return locationexperience.LocationEvaluation{Duration: locationexperience.TwoHours,
			Evaluation: locationexperience.Evaluation{Status: locationexperience.StatusNoForecast, Reason: locationexperience.ReasonNoUsableRun}}, nil
	})
	handler := NewHandler(evaluator, slog.New(slog.DiscardHandler))
	handler.withBudget = func(context.Context, time.Duration) (context.Context, context.CancelFunc) { return ctx, func() {} }
	handler.project = func(evaluation locationexperience.LocationEvaluation) (api.LocationEvaluationResponse, error) {
		response, err := Response(evaluation)
		ctx.expired = true
		close(ctx.done)
		return response, err
	}
	response, err := handler.EvaluateLocation(context.Background(), api.EvaluateLocationRequestObject{Body: &api.LocationEvaluationRequest{DurationHours: 2}})
	if err != nil {
		t.Fatal(err)
	}
	ok, valid := response.(api.EvaluateLocation200JSONResponse)
	if !valid {
		t.Fatalf("response = %#v, want 200 temporary_failure", response)
	}
	if status, _ := ok.Body.Evaluation.Discriminator(); status != "temporary_failure" {
		t.Fatalf("late projection answered %q, want temporary_failure", status)
	}
}

func TestCallerDeadlineDuringProjectionDiscardsTheLateOutcome(t *testing.T) {
	ctx := &projectionDeadline{Context: context.Background(), done: make(chan struct{})}
	evaluator := budgetEvaluator(func(context.Context, locationexperience.Request) (locationexperience.LocationEvaluation, error) {
		return locationexperience.LocationEvaluation{Duration: locationexperience.TwoHours,
			Evaluation: locationexperience.Evaluation{Status: locationexperience.StatusNoForecast, Reason: locationexperience.ReasonNoUsableRun}}, nil
	})
	handler := NewHandler(evaluator, slog.New(slog.DiscardHandler))
	handler.project = func(evaluation locationexperience.LocationEvaluation) (api.LocationEvaluationResponse, error) {
		response, err := Response(evaluation)
		ctx.expired = true
		close(ctx.done)
		return response, err
	}
	response, err := handler.EvaluateLocation(ctx, api.EvaluateLocationRequestObject{Body: &api.LocationEvaluationRequest{DurationHours: 2}})
	if response != nil || !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("late projection = %#v, %v; want caller deadline only", response, err)
	}
}
