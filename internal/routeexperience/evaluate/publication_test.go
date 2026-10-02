package evaluate

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/DeJordev/saefora/internal/forecast/reads"
	"github.com/DeJordev/saefora/internal/hiking"
	"github.com/DeJordev/saefora/internal/routecatalog/publicroute"
	"github.com/DeJordev/saefora/internal/routeexperience"
)

// assertNoPair requires a whole-operation failure matching every target.
func assertNoPair(t *testing.T, got routeexperience.RouteEvaluation, err error, targets ...error) {
	t.Helper()
	for _, target := range targets {
		if !errors.Is(err, target) {
			t.Errorf("error = %v, want %v", err, target)
		}
	}
	if got.RevisionID != 0 || got.Route.ID != [16]byte{} || got.Evaluation != (routeexperience.Evaluation{}) {
		t.Errorf("returned data with a failure: %+v", got)
	}
}

func TestEvaluateUnavailableRouteIsGenericBeforeAnyForecastRead(t *testing.T) {
	forecastReader := &memoryForecast{}
	routes := &fakeRoutes{inputs: []inputReply{{err: publicroute.ErrNotFound}}}
	got, err := newTestUseCase(routes, forecastReader.evaluator()).Evaluate(context.Background(), testRouteID)
	assertNoPair(t, got, err, routeexperience.ErrRouteUnavailable)
	if errors.Is(err, publicroute.ErrNotFound) || len(forecastReader.ids) != 0 || len(routes.checked) != 0 {
		t.Errorf("error %v leaks provider sentinel or work continued: reads %v checks %v", err, forecastReader.ids, routes.checked)
	}
}

func TestEvaluateFinalUnavailabilityDiscardsEveryOutcome(t *testing.T) {
	run := consulted.Add(-6 * time.Hour)
	ready := &memoryForecast{snapshot: reads.Snapshot{Model: "WRF", Grid: "1km", ModelRun: run, Series: []reads.Series{
		forecastSeries(1, run, []float64{12, 12}, []float64{0, 0}, 3000)}}}
	for name, test := range map[string]struct {
		minutes int
		reader  *memoryForecast
	}{
		"ready":                 {60, ready},
		"unsupported duration":  {721, &memoryForecast{}},
		"temporary failure":     {60, &memoryForecast{err: errors.New("archive offline")}},
		"no promoted run":       {60, &memoryForecast{err: reads.ErrNoPromotedRun}},
		"meteorological defect": {60, &memoryForecast{err: reads.ErrUnknownTargetRevision}},
	} {
		t.Run(name, func(t *testing.T) {
			routes := &fakeRoutes{inputs: []inputReply{{input: routeInput(8, test.minutes, 1, 1, 1)}},
				checks: []checkReply{{state: publicroute.PublicationUnavailable}}}
			got, err := newTestUseCase(routes, test.reader.evaluator()).Evaluate(context.Background(), testRouteID)
			assertNoPair(t, got, err, routeexperience.ErrRouteUnavailable)
		})
	}
}

func TestEvaluateFailsClosedWhenRouteFactsCannotBeVerified(t *testing.T) {
	storage := errors.New("connection reset")
	broken := routeInput(8, 60, 1, 2, 3)
	broken.Targets = broken.Targets[:2]
	for name, routes := range map[string]*fakeRoutes{
		"input storage failure":  {inputs: []inputReply{{err: errors.Join(publicroute.ErrStorageFailure, storage)}}},
		"corrupt input":          {inputs: []inputReply{{err: publicroute.ErrCorruptData}}},
		"points without targets": {inputs: []inputReply{{input: broken}}},
		"non-positive duration":  {inputs: []inputReply{{input: routeInput(8, 0, 1, 2, 3)}}},
		"final check failure": {inputs: []inputReply{{input: routeInput(8, 60, 1, 2, 3)}},
			checks: []checkReply{{err: errors.Join(publicroute.ErrStorageFailure, storage)}}},
		"no publication state": {inputs: []inputReply{{input: routeInput(8, 60, 1, 2, 3)}},
			checks: []checkReply{{state: 0}}},
		"unknown publication state": {inputs: []inputReply{{input: routeInput(8, 60, 1, 2, 3)}},
			checks: []checkReply{{state: 99}}},
	} {
		t.Run(name, func(t *testing.T) {
			forecastReader := &memoryForecast{err: errors.New("evaluator failure must not matter")}
			got, err := newTestUseCase(routes, forecastReader.evaluator()).Evaluate(context.Background(), testRouteID)
			assertNoPair(t, got, err, routeexperience.ErrRouteRead)
		})
	}
}

func TestEvaluateKeepsProviderCausesInsideRouteReadErrors(t *testing.T) {
	storage := errors.New("connection reset")
	routes := &fakeRoutes{inputs: []inputReply{{input: routeInput(8, 60, 1, 2, 3)}},
		checks: []checkReply{{err: errors.Join(publicroute.ErrStorageFailure, storage)}}}
	_, err := newTestUseCase(routes, (&memoryForecast{err: reads.ErrNoPromotedRun}).evaluator()).Evaluate(context.Background(), testRouteID)
	assertNoPair(t, routeexperience.RouteEvaluation{}, err, routeexperience.ErrRouteRead, publicroute.ErrStorageFailure, storage)
}

func readyForecast() *memoryForecast {
	run := consulted.Add(-6 * time.Hour)
	return &memoryForecast{snapshot: reads.Snapshot{Model: "WRF", Grid: "1km", ModelRun: run, Series: []reads.Series{
		forecastSeries(1, run, []float64{12, 12}, []float64{0, 0}, 3000)}}}
}

// replacedRevision is a newer revision of the same route with other facts.
func replacedRevision(minutes int) publicroute.EvaluationInput {
	input := routeInput(9, minutes, 1, 1, 1)
	input.Route.Name.GL = "Ruta substituída"
	return input
}

func TestEvaluateRetriesOnceWithWhollyNewRevisionAfterReplacement(t *testing.T) {
	for name, test := range map[string]struct {
		first, second int
		reader        *memoryForecast
		status        routeexperience.EvaluationStatus
	}{
		"after ready":                {60, 721, readyForecast(), routeexperience.StatusUnsupportedDuration},
		"after unsupported duration": {721, 60, readyForecast(), routeexperience.StatusReady},
		"after no forecast":          {60, 721, &memoryForecast{err: reads.ErrNoPromotedRun}, routeexperience.StatusUnsupportedDuration},
		"after evaluator failure":    {60, 721, &memoryForecast{err: errors.New("archive offline")}, routeexperience.StatusUnsupportedDuration},
	} {
		t.Run(name, func(t *testing.T) {
			second := replacedRevision(test.second)
			routes := &fakeRoutes{
				inputs: []inputReply{{input: routeInput(8, test.first, 1, 1, 1)}, {input: second}},
				checks: []checkReply{{state: publicroute.PublicationReplaced}, {state: publicroute.PublicationUnchanged}},
			}
			got, err := newTestUseCase(routes, test.reader.evaluator()).Evaluate(context.Background(), testRouteID)
			if err != nil {
				t.Fatal(err)
			}
			if got.RevisionID != 9 || got.Route.Name.GL != second.Route.Name.GL || got.EvaluationDurationHours != evaluationDurationHours(test.second) {
				t.Errorf("result mixes revisions: %+v", got)
			}
			if got.Evaluation.Status != test.status || got.Evaluation.Cause != nil || got.ConsultedAt != consulted {
				t.Errorf("evaluation = %+v at %v, want %s at the original instant", got.Evaluation, got.ConsultedAt, test.status)
			}
			assertCheckedRevisions(t, routes, 8, 9)
		})
	}
}

func assertCheckedRevisions(t *testing.T, routes *fakeRoutes, want ...publicroute.RevisionID) {
	t.Helper()
	if len(routes.inputIDs) != len(want) || len(routes.checked) != len(want) {
		t.Fatalf("input reads %d, checks %v, want %v", len(routes.inputIDs), routes.checked, want)
	}
	for i := range want {
		if routes.checked[i] != want[i] {
			t.Errorf("check %d of revision %d, want %d", i, routes.checked[i], want[i])
		}
	}
}

func TestEvaluateFailsWhenPublicationIsReplacedTwice(t *testing.T) {
	routes := &fakeRoutes{
		inputs: []inputReply{{input: routeInput(8, 60, 1, 1, 1)}, {input: replacedRevision(60)}},
		checks: []checkReply{{state: publicroute.PublicationReplaced}, {state: publicroute.PublicationReplaced}},
	}
	got, err := newTestUseCase(routes, readyForecast().evaluator()).Evaluate(context.Background(), testRouteID)
	assertNoPair(t, got, err, routeexperience.ErrPublicationChanged)
	assertCheckedRevisions(t, routes, 8, 9)
}

func TestEvaluateRetryUnavailabilityIsGeneric(t *testing.T) {
	for name, routes := range map[string]*fakeRoutes{
		"retry input": {
			inputs: []inputReply{{input: routeInput(8, 60, 1, 1, 1)}, {err: publicroute.ErrNotFound}},
			checks: []checkReply{{state: publicroute.PublicationReplaced}},
		},
		"retry final check": {
			inputs: []inputReply{{input: routeInput(8, 60, 1, 1, 1)}, {input: replacedRevision(60)}},
			checks: []checkReply{{state: publicroute.PublicationReplaced}, {state: publicroute.PublicationUnavailable}},
		},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := newTestUseCase(routes, readyForecast().evaluator()).Evaluate(context.Background(), testRouteID)
			assertNoPair(t, got, err, routeexperience.ErrRouteUnavailable)
		})
	}
}

func TestEvaluateUsesOneFiveSecondBudgetAcrossRetry(t *testing.T) {
	deadline := time.Now().Add(time.Hour)
	var requested []time.Duration
	routes := &fakeRoutes{
		inputs: []inputReply{{input: routeInput(8, 60, 1, 1, 1)}, {input: replacedRevision(60)}},
		checks: []checkReply{{state: publicroute.PublicationReplaced}, {state: publicroute.PublicationUnchanged}},
	}
	useCase := newTestUseCase(routes, readyForecast().evaluator())
	useCase.withBudget = func(ctx context.Context, budget time.Duration) (context.Context, context.CancelFunc) {
		requested = append(requested, budget)
		return context.WithDeadline(ctx, deadline)
	}
	if _, err := useCase.Evaluate(context.Background(), testRouteID); err != nil {
		t.Fatal(err)
	}
	if len(requested) != 1 || requested[0] != 5*time.Second {
		t.Errorf("requested budgets = %v, want one of 5s", requested)
	}
	for i, got := range routes.deadlines {
		if !got.Equal(deadline) {
			t.Errorf("route call %d deadline = %v, want shared %v", i, got, deadline)
		}
	}
}

func TestNewUseCaseBoundsEvaluationByFiveSeconds(t *testing.T) {
	routes := &fakeRoutes{inputs: []inputReply{{input: routeInput(8, 721, 1, 1, 1)}}, checks: unchanged()}
	before := time.Now()
	if _, err := newTestUseCase(routes, readyForecast().evaluator()).Evaluate(context.Background(), testRouteID); err != nil {
		t.Fatal(err)
	}
	after := time.Now()
	if got := routes.deadlines[0]; got.Before(before.Add(5*time.Second)) || got.After(after.Add(5*time.Second)) {
		t.Errorf("deadline = %v, want five seconds after a start in [%v, %v]", got, before, after)
	}
}

func TestNewUseCaseKeepsEarlierCallerDeadline(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	callerDeadline, _ := ctx.Deadline()
	routes := &fakeRoutes{inputs: []inputReply{{input: routeInput(8, 721, 1, 1, 1)}}, checks: unchanged()}
	if _, err := newTestUseCase(routes, readyForecast().evaluator()).Evaluate(ctx, testRouteID); err != nil {
		t.Fatal(err)
	}
	for i, got := range routes.deadlines {
		if !got.Equal(callerDeadline) {
			t.Errorf("route call %d deadline = %v, want caller's %v", i, got, callerDeadline)
		}
	}
}

// stage names one point of the operation where cancellation strikes; the
// zero value names none.
type stage int

const (
	beforeStart stage = iota + 1
	duringInput
	duringEvaluation
	duringFirstCheck
	duringRetryInput
	duringFinalCheck
)

// interruptedRun cancels the operation at stage with cause; every call still
// answers successfully afterwards, the first check reporting a replacement.
func interruptedRun(t *testing.T, at stage, cause error) (routeexperience.RouteEvaluation, error, *fakeRoutes) {
	t.Helper()
	ctx, cancel := context.WithCancelCause(context.Background())
	defer cancel(nil)
	strike := func(current stage) {
		if current == at {
			cancel(cause)
		}
	}
	routes := &fakeRoutes{
		inputs:  []inputReply{{input: routeInput(8, 60, 1, 1, 1)}, {input: replacedRevision(60)}},
		checks:  []checkReply{{state: publicroute.PublicationReplaced}, {state: publicroute.PublicationUnchanged}},
		onInput: func(_ context.Context, call int) { strike(map[int]stage{1: duringInput, 2: duringRetryInput}[call]) },
		onCheck: func(_ context.Context, call int) {
			strike(map[int]stage{1: duringFirstCheck, 2: duringFinalCheck}[call])
		},
	}
	evaluator := func(ctx context.Context, request hiking.Request, clock func() time.Time) (hiking.Result, error) {
		strike(duringEvaluation)
		return readyForecast().evaluator()(ctx, request, clock)
	}
	strike(beforeStart)
	got, err := newTestUseCase(routes, evaluator).Evaluate(ctx, testRouteID)
	return got, err, routes
}

func TestEvaluateReturnsNoPairWhenCancelledAtAnyStage(t *testing.T) {
	for _, at := range []stage{beforeStart, duringInput, duringEvaluation, duringFirstCheck, duringRetryInput, duringFinalCheck} {
		for _, cause := range []error{context.Canceled, context.DeadlineExceeded} {
			got, err, routes := interruptedRun(t, at, cause)
			assertNoPair(t, got, err, cause)
			if errors.Is(err, routeexperience.ErrRouteRead) || errors.Is(err, routeexperience.ErrRouteUnavailable) {
				t.Errorf("stage %d: interruption reported as route outcome: %v", at, err)
			}
			if at == beforeStart && len(routes.inputIDs) != 0 {
				t.Errorf("already-cancelled caller still read the route %d times", len(routes.inputIDs))
			}
		}
	}
}
