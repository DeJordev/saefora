package evaluate

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/DeJordev/saefora/internal/routecatalog/publicroute"
	"github.com/DeJordev/saefora/internal/routeexperience"
)

func TestEvaluateBudgetExpiryDiscardsPairWithLiveCaller(t *testing.T) {
	for _, test := range []struct {
		name                                  string
		inputCall, checkCall                  int
		wantInputs, wantChecks, wantForecasts int
	}{
		{"initial input", 1, 0, 1, 0, 0},
		{"retry input", 2, 0, 2, 1, 1},
		{"final check", 0, 2, 2, 2, 2},
	} {
		t.Run(test.name, func(t *testing.T) {
			caller := context.Background()
			var expire context.CancelCauseFunc
			routes := &fakeRoutes{
				inputs: []inputReply{{input: routeInput(8, 60, 1, 1, 1)}, {input: replacedRevision(60)}},
				checks: append([]checkReply{{state: publicroute.PublicationReplaced}}, unchanged()...),
				onInput: func(_ context.Context, call int) {
					if call == test.inputCall {
						expire(context.DeadlineExceeded)
					}
				},
				onCheck: func(_ context.Context, call int) {
					if call == test.checkCall {
						expire(context.DeadlineExceeded)
					}
				},
			}
			forecast := readyForecast()
			useCase := newTestUseCase(routes, forecast.evaluator())
			budgetCalls := 0
			useCase.withBudget = func(parent context.Context, duration time.Duration) (context.Context, context.CancelFunc) {
				budgetCalls++
				if duration != 5*time.Second {
					t.Fatalf("budget = %v", duration)
				}
				child, cancel := context.WithCancelCause(parent)
				expire = cancel
				return child, func() { cancel(nil) }
			}

			got, err := useCase.Evaluate(caller, testRouteID)
			assertExpiredBudget(t, caller, got, err, budgetCalls)
			if len(routes.inputIDs) != test.wantInputs || len(routes.checked) != test.wantChecks || len(forecast.ids) != test.wantForecasts {
				t.Errorf("work after expiry: inputs %d, checks %d, forecasts %d", len(routes.inputIDs), len(routes.checked), len(forecast.ids))
			}
		})
	}
}

func assertExpiredBudget(t *testing.T, caller context.Context, got routeexperience.RouteEvaluation, err error, budgetCalls int) {
	t.Helper()
	assertNoPair(t, got, err, context.DeadlineExceeded)
	if !reflect.DeepEqual(got, routeexperience.RouteEvaluation{}) {
		t.Errorf("nonzero result: %+v", got)
	}
	if caller.Err() != nil || budgetCalls != 1 {
		t.Errorf("caller error = %v, budgets = %d", caller.Err(), budgetCalls)
	}
	if errors.Is(err, routeexperience.ErrRouteRead) || errors.Is(err, routeexperience.ErrPublicationChanged) {
		t.Errorf("expiry became route outcome: %v", err)
	}
}
