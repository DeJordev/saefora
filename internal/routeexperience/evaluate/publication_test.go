package evaluate

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/DeJordev/saefora/internal/forecast/reads"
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
