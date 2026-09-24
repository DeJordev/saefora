package pointquery

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/DeJordev/saefora/internal/forecast"
)

func TestQueryMissObservesRunFetchesFullSolarCoverageAndFillsCell(t *testing.T) {
	center := forecast.Point{Longitude: -8.5, Latitude: 43.2}
	input := forecast.Point{Longitude: -8.5001, Latitude: 43.2001}
	modelRun := time.Date(2026, 9, 22, 0, 0, 0, 0, time.UTC)
	first, last := modelRun.Add(2*time.Hour), modelRun.Add(50*time.Hour)
	value := forecast.NumericValue{
		Model: "WRF", Grid: "1km", ModelRun: modelRun, ValidInstant: first,
		Variable: forecast.VariableAirTemperature, Unit: forecast.UnitDegreesCelsius, Value: 18,
		RequestedPoint: center, EffectivePoint: forecast.Point{Longitude: -8.49, Latitude: 43.21},
		Provenance: forecast.Provenance{SourceField: "temperature", SourceVersion: "meteosix_v5"},
	}
	raw := []byte(`{"raw":"numeric"}`)
	numeric := &numericFake{response: forecast.NumericForecast{
		Model: "WRF", Grid: "1km", ModelRun: modelRun, RawResponse: raw,
		Values: []forecast.NumericValue{value, {Model: "WRF", Grid: "1km", ModelRun: modelRun, ValidInstant: last, Variable: forecast.VariableAirTemperature, Unit: forecast.UnitDegreesCelsius, Value: 19, RequestedPoint: center, EffectivePoint: center, Provenance: value.Provenance}},
	}}
	cell := forecast.PointGridCell{EastingIndex: 10, NorthingIndex: 20, Center: center}
	grid := &gridFake{cell: cell}
	solarDay := forecast.SolarDay{Point: center, Date: forecast.CivilDate{Year: 2026, Month: 9, Day: 22}, Provenance: value.Provenance}
	solar := &solarFake{days: []forecast.SolarDay{solarDay}}
	observer := &observerFake{observation: forecast.PointRunObservation{CandidateRunID: 7, ObservedRunID: 7, Advanced: true, GapRecorded: true}}
	cache := &cacheFake{}
	retrievedAt := modelRun.Add(time.Hour)
	service := NewService(grid, numeric, solar, observer, cache, func() time.Time { return retrievedAt })

	result, err := service.Query(context.Background(), input)
	if err != nil {
		t.Fatalf("query point: %v", err)
	}
	assertProviderRequests(t, numeric, solar, center, forecast.CivilDate{Year: 2026, Month: 9, Day: 22}, forecast.CivilDate{Year: 2026, Month: 9, Day: 24})
	assertObservedRun(t, observer, modelRun)
	assertFilledCell(t, cache.filled, 7, cell, retrievedAt, raw)
	if result.Summary.Outcome != OutcomeCacheFilled || !result.Summary.ObservedRunAdvanced || !result.Summary.GapRecorded || len(result.Values) != 2 || len(result.SolarDays) != 1 {
		t.Fatalf("unexpected point-query result: %+v", result)
	}
	if result.Center != center || result.Values[0].RequestedPoint != center || result.Values[0].EffectivePoint == input {
		t.Fatalf("result lost normalized point provenance: %+v", result)
	}
}

// assertProviderRequests checks both providers were asked for center, and
// solar for exactly [start, end].
func assertProviderRequests(t *testing.T, numeric *numericFake, solar *solarFake, center forecast.Point, start, end forecast.CivilDate) {
	t.Helper()
	if numeric.point != center || solar.point != center || solar.start != start || solar.end != end {
		t.Fatalf("provider requests did not use normalized centre and full UTC horizon: numeric=%+v solar=%+v [%+v,%+v]", numeric.point, solar.point, solar.start, solar.end)
	}
}

// assertObservedRun checks the WRF 1 km run at modelRun was observed.
func assertObservedRun(t *testing.T, observer *observerFake, modelRun time.Time) {
	t.Helper()
	if observer.model != "WRF" || observer.grid != "1km" || !observer.modelRun.Equal(modelRun) {
		t.Fatalf("observed wrong point run: %+v", observer)
	}
}

// assertFilledCell checks exactly one generation was filled for run and cell
// with the single raw response retrieved at retrievedAt.
func assertFilledCell(t *testing.T, filled []forecast.PointGeneration, run forecast.RunID, cell forecast.PointGridCell, retrievedAt time.Time, raw []byte) {
	t.Helper()
	if len(filled) != 1 || filled[0].RunID != run || filled[0].Cell != cell || len(filled[0].RawResponses) != 1 ||
		!filled[0].RawResponses[0].RetrievedAt.Equal(retrievedAt) || string(filled[0].RawResponses[0].Response) != string(raw) {
		t.Fatalf("cache fill omitted its run, normalized cell, or raw-response metadata: %+v", filled)
	}
}

func TestQueryReturnsUncachedNoRunAbsenceWithoutObservation(t *testing.T) {
	center := forecast.Point{Longitude: -8.5, Latitude: 43.2}
	cell := forecast.PointGridCell{Center: center}
	response := forecast.NumericForecast{Model: "WRF", Grid: "1km", Absences: []forecast.NumericAbsence{{Cause: forecast.CauseTargetError, RequestedPoint: center}}}
	numeric, observer, solar, cache := &numericFake{response: response}, &observerFake{}, &solarFake{}, &cacheFake{}
	service := NewService(&gridFake{cell: cell}, numeric, solar, observer, cache, func() time.Time { return time.Now() })

	result, err := service.Query(context.Background(), center)
	if err != nil {
		t.Fatalf("query point: %v", err)
	}
	if result.Summary.Outcome != OutcomeUncachedNoRun || len(result.Absences) != 1 || observer.calls != 0 || solar.calls != 0 || len(cache.filled) != 0 {
		t.Fatalf("no-run response was observed or cached: result=%+v observer=%d solar=%d fills=%d", result, observer.calls, solar.calls, len(cache.filled))
	}
}

func TestQueryReturnsStaleProviderRunUncached(t *testing.T) {
	center := forecast.Point{Longitude: -8.5, Latitude: 43.2}
	modelRun := time.Date(2026, 9, 20, 0, 0, 0, 0, time.UTC)
	response := forecast.NumericForecast{Model: "WRF", Grid: "1km", ModelRun: modelRun, Values: []forecast.NumericValue{{Model: "WRF", Grid: "1km", ModelRun: modelRun, ValidInstant: modelRun.Add(time.Hour), RequestedPoint: center}}}
	numeric, solar, cache := &numericFake{response: response}, &solarFake{}, &cacheFake{}
	observer := &observerFake{observation: forecast.PointRunObservation{CandidateRunID: 6, ObservedRunID: 7}}
	service := NewService(&gridFake{cell: forecast.PointGridCell{Center: center}}, numeric, solar, observer, cache, func() time.Time { return modelRun })

	result, err := service.Query(context.Background(), center)
	if err != nil {
		t.Fatalf("query point: %v", err)
	}
	if result.Summary.Outcome != OutcomeUncachedStaleRun || len(result.Values) != 1 || solar.calls != 0 || len(cache.filled) != 0 {
		t.Fatalf("stale provider run was not returned uncached: result=%+v solar=%d fills=%d", result, solar.calls, len(cache.filled))
	}
}

func TestQueryDoesNotCacheWhenSolarFetchFails(t *testing.T) {
	center := forecast.Point{Longitude: -8.5, Latitude: 43.2}
	modelRun := time.Date(2026, 9, 20, 0, 0, 0, 0, time.UTC)
	first, last := modelRun.Add(time.Hour), modelRun.Add(50*time.Hour)
	response := forecast.NumericForecast{Model: "WRF", Grid: "1km", ModelRun: modelRun, Values: []forecast.NumericValue{{Model: "WRF", Grid: "1km", ModelRun: modelRun, ValidInstant: first, RequestedPoint: center}, {Model: "WRF", Grid: "1km", ModelRun: modelRun, ValidInstant: last, RequestedPoint: center}}}
	solarErr := errors.New("sensitive provider detail " + "https://private.invalid")
	solar := &solarFake{err: solarErr}
	observer := &observerFake{observation: forecast.PointRunObservation{CandidateRunID: 2, ObservedRunID: 2}}
	cache := &cacheFake{}
	service := NewService(&gridFake{cell: forecast.PointGridCell{Center: center}}, &numericFake{response: response}, solar, observer, cache, func() time.Time { return modelRun })

	result, err := service.Query(context.Background(), center)
	if err != nil {
		t.Fatalf("solar failure should return the numeric forecast: %v", err)
	}
	if result.Summary.Outcome != OutcomeUncachedSolarFail || len(result.SolarAbsences) != 3 || result.SolarAbsences[0].Date.Day != 20 || result.SolarAbsences[2].Date.Day != 22 || result.SolarAbsences[0].Cause != forecast.CauseUnprocessed {
		t.Fatalf("solar failure did not explicitly cover each requested date: %+v", result)
	}
	if len(cache.filled) != 0 {
		t.Fatal("solar failure must leave the generation uncached")
	}
	if strings.Contains(string(result.Summary.Outcome), solarErr.Error()) {
		t.Fatal("summary retained solar provider error text")
	}
}

func TestQueryReturnsSolarCancellationAsSafeError(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	center := forecast.Point{Longitude: -8.5, Latitude: 43.2}
	modelRun := time.Date(2026, 9, 20, 0, 0, 0, 0, time.UTC)
	response := forecast.NumericForecast{Model: "WRF", Grid: "1km", ModelRun: modelRun, Values: []forecast.NumericValue{{Model: "WRF", Grid: "1km", ModelRun: modelRun, ValidInstant: modelRun.Add(time.Hour), RequestedPoint: center}}}
	solar := &solarFake{err: context.Canceled, afterCall: cancel}
	observer := &observerFake{observation: forecast.PointRunObservation{CandidateRunID: 2, ObservedRunID: 2}}
	cache := &cacheFake{}
	service := NewService(&gridFake{cell: forecast.PointGridCell{Center: center}}, &numericFake{response: response}, solar, observer, cache, func() time.Time { return modelRun })

	_, err := service.Query(ctx, center)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected cancellation error, got %v", err)
	}
	if strings.Contains(err.Error(), "sensitive") || len(cache.filled) != 0 {
		t.Fatalf("cancellation leaked details or wrote a generation: %v / %+v", err, cache.filled)
	}
}
