package evaluate

import (
	"context"
	"testing"
	"time"

	"github.com/DeJordev/saefora/internal/hiking"
	"github.com/DeJordev/saefora/internal/locationexperience"
	"github.com/DeJordev/saefora/internal/locationexperience/consultationbudget"
	"github.com/DeJordev/saefora/internal/locationexperience/eligibility"
)

func TestEvaluateReusesThePublicBudgetWithoutCancellingIt(t *testing.T) {
	ctx, cancel := consultationbudget.WithTimeout(context.Background(), time.Hour)
	defer cancel()
	u := NewUseCase(boundaryWith(eligibility.Inside), func(got context.Context, _ hiking.Request, _ func() time.Time) (hiking.Result, error) {
		if got != ctx {
			t.Fatal("use case replaced the enclosing budget")
		}
		return hiking.Result{EmptyReason: hiking.EmptyNoHorizon}, nil
	}, func() time.Time { return consulted })
	if _, err := u.Evaluate(ctx, request(locationexperience.TwoHours)); err != nil || ctx.Err() != nil {
		t.Fatalf("evaluation error %v, budget error %v; want still-owned budget", err, ctx.Err())
	}
}

func TestEvaluateKeepsInternalExpiryDistinctWithAPublicBudget(t *testing.T) {
	ctx, cancel := consultationbudget.WithTimeout(context.Background(), 0)
	defer cancel()
	u := newTestUseCase(boundaryWith(eligibility.Inside), &fakeEvaluator{})
	result, err := u.Evaluate(ctx, request(locationexperience.TwoHours))
	if err != nil || result.Evaluation.Status != locationexperience.StatusTemporaryFailure {
		t.Fatalf("evaluation = %#v, %v; want forecast-phase temporary failure", result, err)
	}
}
