package evaluate

import (
	"context"
	"errors"
	"math"
	"reflect"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/DeJordev/saefora/internal/forecast"
	"github.com/DeJordev/saefora/internal/forecast/reads"
	"github.com/DeJordev/saefora/internal/hiking"
	"github.com/DeJordev/saefora/internal/hiking/targeteval"
	"github.com/DeJordev/saefora/internal/routecatalog"
	"github.com/DeJordev/saefora/internal/routecatalog/publicroute"
	"github.com/DeJordev/saefora/internal/routeexperience"
)

var (
	testRouteID = uuid.MustParse("0b8f6d0e-6f55-4c4a-9d0c-3c7d3e1b2a10")
	consulted   = time.Date(2026, 9, 25, 10, 0, 0, 0, time.UTC)
)

type inputReply struct {
	input publicroute.EvaluationInput
	err   error
}

type checkReply struct {
	state publicroute.PublicationState
	err   error
}

// fakeRoutes answers scripted replies in order and records what it was asked.
// A hook, when set, runs inside the call before it answers.
type fakeRoutes struct {
	inputs    []inputReply
	checks    []checkReply
	onInput   func(ctx context.Context, call int)
	onCheck   func(ctx context.Context, call int)
	inputIDs  []uuid.UUID
	checked   []publicroute.RevisionID
	deadlines []time.Time
}

func (f *fakeRoutes) GetEvaluationInput(ctx context.Context, routeID uuid.UUID) (publicroute.EvaluationInput, error) {
	f.inputIDs = append(f.inputIDs, routeID)
	f.recordDeadline(ctx)
	if f.onInput != nil {
		f.onInput(ctx, len(f.inputIDs))
	}
	reply := f.inputs[len(f.inputIDs)-1]
	return reply.input, reply.err
}

func (f *fakeRoutes) CheckPublication(ctx context.Context, _ uuid.UUID, expected publicroute.RevisionID) (publicroute.PublicationState, error) {
	f.checked = append(f.checked, expected)
	f.recordDeadline(ctx)
	if f.onCheck != nil {
		f.onCheck(ctx, len(f.checked))
	}
	reply := f.checks[len(f.checked)-1]
	return reply.state, reply.err
}

func (f *fakeRoutes) recordDeadline(ctx context.Context) {
	deadline, _ := ctx.Deadline()
	f.deadlines = append(f.deadlines, deadline)
}

// memoryForecast is an in-memory current-run reader for the real evaluator.
type memoryForecast struct {
	snapshot reads.Snapshot
	err      error
	ids      [][]forecast.TargetRevisionID
}

func (m *memoryForecast) ReadCurrent(_ context.Context, _, _ string, ids []forecast.TargetRevisionID) (reads.Snapshot, error) {
	m.ids = append(m.ids, append([]forecast.TargetRevisionID(nil), ids...))
	return m.snapshot, m.err
}

func (m *memoryForecast) evaluator() routeexperience.HikingEvaluator {
	return func(ctx context.Context, request hiking.Request, clock func() time.Time) (hiking.Result, error) {
		return targeteval.Evaluate(ctx, request, m, clock)
	}
}

func altitude(v float64) *float64 { return &v }

// routeInput is a published revision whose points use targets in order.
func routeInput(revision publicroute.RevisionID, minutes int, targets ...forecast.TargetRevisionID) publicroute.EvaluationInput {
	route := publicroute.Route{ID: testRouteID, Name: publicroute.Text{GL: "Ruta"}, IntendedDurationMinutes: minutes}
	for i := range targets {
		coordinate := routecatalog.Coordinate{Latitude: 42 + float64(i)/100, Longitude: -8}
		route.Track = append(route.Track, coordinate)
		route.Points = append(route.Points, publicroute.Point{Order: i, Coordinate: coordinate, AltitudeMeters: altitude(400 + 500*float64(i))})
	}
	return publicroute.EvaluationInput{Route: route, RevisionID: revision, Targets: targets}
}

func unchanged() []checkReply {
	return []checkReply{{state: publicroute.PublicationUnchanged}}
}

func newTestUseCase(routes routeexperience.RoutePublication, evaluator routeexperience.HikingEvaluator) *UseCase {
	return NewUseCase(routes, evaluator, func() time.Time { return consulted.In(time.FixedZone("CEST", 2*3600)) })
}

// forecastSeries holds hourly values from the consultation instant on.
// A NaN temperature is left out and reported as source-absent.
func forecastSeries(id forecast.TargetRevisionID, run time.Time, temperatures, precipitation []float64, snowLevel float64) reads.Series {
	series := reads.Series{TargetRevision: id, Model: "WRF", Grid: "1km", ModelRun: run,
		SolarDays: []forecast.SolarDay{{Date: forecast.CivilDate{Year: 2026, Month: 9, Day: 25},
			Sunrise: consulted.Add(-4 * time.Hour), Sunset: consulted.Add(10 * time.Hour)}}}
	for hour, temperature := range temperatures {
		instant := consulted.Add(time.Duration(hour) * time.Hour)
		series.Values = append(series.Values,
			forecast.NumericValue{Variable: forecast.VariableWindSpeed, ValidInstant: instant, Value: 2},
			forecast.NumericValue{Variable: forecast.VariableHourlyPrecipitation, ValidInstant: instant, Value: precipitation[hour]},
			forecast.NumericValue{Variable: forecast.VariableSnowLevel, ValidInstant: instant, Value: snowLevel})
		if math.IsNaN(temperature) {
			series.Absences = append(series.Absences, forecast.NumericAbsence{SourceField: "temperature", ValidInstant: instant, Cause: forecast.CauseSourceAbsent})
			continue
		}
		series.Values = append(series.Values, forecast.NumericValue{Variable: forecast.VariableAirTemperature, ValidInstant: instant, Value: temperature})
	}
	return series
}

func TestEvaluationDurationHoursRoundsUpWithoutOverflow(t *testing.T) {
	for minutes, want := range map[int]int{1: 1, 59: 1, 60: 1, 61: 2, 220: 4, 720: 12, 721: 13, math.MaxInt32: 35791395} {
		if got := evaluationDurationHours(minutes); got != want {
			t.Errorf("hours(%d) = %d, want %d", minutes, got, want)
		}
	}
}

func TestEvaluateReturnsOneCoherentRevision(t *testing.T) {
	run := consulted.Add(-6 * time.Hour)
	input := routeInput(41, 61, 9, 2, 9)
	forecastReader := &memoryForecast{snapshot: reads.Snapshot{Model: "WRF", Grid: "1km", ModelRun: run, Series: []reads.Series{
		forecastSeries(2, run, []float64{12, 12, 12}, []float64{0, 0, 0}, 3000),
		forecastSeries(9, run, []float64{12, 12, 12}, []float64{0, 0, 0}, 1000),
	}}}
	routes := &fakeRoutes{inputs: []inputReply{{input: input}}, checks: unchanged()}

	got, err := newTestUseCase(routes, forecastReader.evaluator()).Evaluate(context.Background(), testRouteID)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got.Route, input.Route) || got.RevisionID != 41 || got.EvaluationDurationHours != 2 {
		t.Fatalf("route = %+v revision %d hours %d", got.Route, got.RevisionID, got.EvaluationDurationHours)
	}
	if got.ConsultedAt != consulted || got.ConsultedAt.Location() != time.UTC {
		t.Errorf("consulted at = %v, want %v in UTC", got.ConsultedAt, consulted)
	}
	type observedCalls struct {
		inputs   []uuid.UUID
		checks   []publicroute.RevisionID
		forecast [][]forecast.TargetRevisionID
	}
	calls := observedCalls{routes.inputIDs, routes.checked, forecastReader.ids}
	want := observedCalls{[]uuid.UUID{testRouteID}, []publicroute.RevisionID{41}, [][]forecast.TargetRevisionID{{9, 2}}}
	if !reflect.DeepEqual(calls, want) {
		t.Errorf("calls = %+v, want one input read, one check of 41 and one forecast read of [9 2]: %+v", calls, want)
	}
	assertPoints(t, got.Evaluation, input)
	warnings := got.Evaluation.Result.Windows[0].Warnings
	if len(warnings) != 1 || warnings[0].PointOrder != 2 {
		t.Errorf("warnings = %+v, want snow warning only at the later high point 2", warnings)
	}
}

func assertPoints(t *testing.T, evaluation routeexperience.Evaluation, input publicroute.EvaluationInput) {
	t.Helper()
	if evaluation.Status != routeexperience.StatusReady || evaluation.Result == nil || len(evaluation.Result.Points) != len(input.Targets) {
		t.Fatalf("evaluation = %+v", evaluation)
	}
	for i, point := range evaluation.Result.Points {
		want := input.Route.Points[i]
		if point.Order != i || point.Reference.TargetRevision != hiking.TargetRevisionID(input.Targets[i]) || *point.Altitude != *want.AltitudeMeters {
			t.Errorf("point %d = %+v, want target %d altitude %v", i, point, input.Targets[i], *want.AltitudeMeters)
		}
	}
}

func TestEvaluatePreservesEvaluatorResultUnchanged(t *testing.T) {
	run := consulted.Add(-40 * time.Hour)
	nan := math.NaN()
	snapshot := reads.Snapshot{Model: "WRF", Grid: "1km", ModelRun: run, Series: []reads.Series{
		forecastSeries(5, run, []float64{12, 12, 27, 12, nan, 12}, []float64{0, 0, 0, 5, 0, 0}, 1000),
	}}
	input := routeInput(7, 60, 5, 5, 5)
	routes := &fakeRoutes{inputs: []inputReply{{input: input}}, checks: unchanged()}

	got, err := newTestUseCase(routes, (&memoryForecast{snapshot: snapshot}).evaluator()).Evaluate(context.Background(), testRouteID)
	if err != nil {
		t.Fatal(err)
	}
	request := hiking.Request{Duration: 1, Points: []hiking.PointRequest{
		{Source: hiking.SourceTargetRevision, TargetRevision: 5, Altitude: altitude(400)},
		{Source: hiking.SourceTargetRevision, TargetRevision: 5, Altitude: altitude(900)},
		{Source: hiking.SourceTargetRevision, TargetRevision: 5, Altitude: altitude(1400)},
	}}
	want, err := targeteval.Evaluate(context.Background(), request, &memoryForecast{snapshot: snapshot}, func() time.Time { return consulted })
	if err != nil {
		t.Fatal(err)
	}
	if got.Evaluation.Status != routeexperience.StatusReady || !reflect.DeepEqual(*got.Evaluation.Result, want) {
		t.Fatalf("evaluation = %+v, want ready with %+v", got.Evaluation, want)
	}
	categories := map[hiking.Category]bool{}
	for _, window := range want.Windows {
		categories[window.Category] = true
	}
	if len(categories) != 4 || len(want.Warnings) != 1 || want.Warnings[0].Code != hiking.WarningStaleRun {
		t.Errorf("fixture categories = %v, warnings = %+v; want all four and stale_run", categories, want.Warnings)
	}
}

func TestEvaluateMapsEvaluatorOutcomes(t *testing.T) {
	run := consulted.Add(-6 * time.Hour)
	empty := reads.Snapshot{Model: "WRF", Grid: "1km", ModelRun: run, Series: []reads.Series{{TargetRevision: 3, Model: "WRF", Grid: "1km", ModelRun: run}}}
	short := reads.Snapshot{Model: "WRF", Grid: "1km", ModelRun: run, Series: []reads.Series{
		forecastSeries(3, run, []float64{12, 12}, []float64{0, 0}, 3000)}}
	readFailure := errors.New("archive offline")
	for _, test := range []struct {
		name       string
		reader     *memoryForecast
		status     routeexperience.EvaluationStatus
		reason     routeexperience.EvaluationReason
		withResult bool
		cause      error
	}{
		{"no promoted run", &memoryForecast{err: reads.ErrNoPromotedRun}, routeexperience.StatusNoForecast, routeexperience.ReasonNoPromotedRun, false, nil},
		{"no horizon", &memoryForecast{snapshot: empty}, routeexperience.StatusNoForecast, routeexperience.ReasonNoHorizon, true, nil},
		{"horizon shorter than route", &memoryForecast{snapshot: short}, routeexperience.StatusInsufficientHorizon, routeexperience.ReasonHorizonShorterThanDuration, true, nil},
		{"unknown target", &memoryForecast{err: reads.ErrUnknownTargetRevision}, routeexperience.StatusTemporaryFailure, "", false, reads.ErrUnknownTargetRevision},
		{"read failure", &memoryForecast{err: readFailure}, routeexperience.StatusTemporaryFailure, "", false, readFailure},
	} {
		t.Run(test.name, func(t *testing.T) {
			routes := &fakeRoutes{inputs: []inputReply{{input: routeInput(7, 180, 3, 3, 3)}}, checks: unchanged()}
			got, err := newTestUseCase(routes, test.reader.evaluator()).Evaluate(context.Background(), testRouteID)
			if err != nil {
				t.Fatal(err)
			}
			evaluation := got.Evaluation
			if evaluation.Status != test.status || evaluation.Reason != test.reason || (evaluation.Result != nil) != test.withResult {
				t.Fatalf("evaluation = %+v", evaluation)
			}
			if test.withResult && !evaluation.Result.ModelRun.Equal(run) {
				t.Errorf("run metadata = %v, want %v", evaluation.Result.ModelRun, run)
			}
			if !errors.Is(evaluation.Cause, test.cause) || (test.cause == nil) != (evaluation.Cause == nil) {
				t.Errorf("cause = %v, want %v", evaluation.Cause, test.cause)
			}
		})
	}
}

func TestEvaluateRejectsDurationAboveTwelveHoursWithoutForecastRead(t *testing.T) {
	for _, minutes := range []int{721, math.MaxInt32} {
		forecastReader := &memoryForecast{}
		routes := &fakeRoutes{inputs: []inputReply{{input: routeInput(3, minutes, 1, 2, 3)}}, checks: unchanged()}
		got, err := newTestUseCase(routes, forecastReader.evaluator()).Evaluate(context.Background(), testRouteID)
		if err != nil {
			t.Fatal(err)
		}
		if got.Evaluation != (routeexperience.Evaluation{Status: routeexperience.StatusUnsupportedDuration}) || got.EvaluationDurationHours != evaluationDurationHours(minutes) {
			t.Errorf("minutes %d: evaluation = %+v hours %d", minutes, got.Evaluation, got.EvaluationDurationHours)
		}
		if len(forecastReader.ids) != 0 || len(routes.checked) != 1 {
			t.Errorf("minutes %d: forecast reads %v, publication checks %d", minutes, forecastReader.ids, len(routes.checked))
		}
	}
}
