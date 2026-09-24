package pointquery

import (
	"context"
	"testing"
	"time"

	"github.com/DeJordev/saefora/internal/forecast"
)

type gridFake struct {
	cell  forecast.PointGridCell
	calls int
	err   error
}

func (f *gridFake) Normalize(context.Context, forecast.Point) (forecast.PointGridCell, error) {
	f.calls++
	return f.cell, f.err
}

type numericFake struct {
	calls     int
	point     forecast.Point
	response  forecast.NumericForecast
	err       error
	afterCall func()
}

func (f *numericFake) FetchPointNumeric(_ context.Context, point forecast.Point) (forecast.NumericForecast, error) {
	f.calls++
	f.point = point
	if f.afterCall != nil {
		f.afterCall()
	}
	return f.response, f.err
}

type solarFake struct {
	calls     int
	point     forecast.Point
	start     forecast.CivilDate
	end       forecast.CivilDate
	days      []forecast.SolarDay
	absences  []forecast.SolarAbsence
	err       error
	afterCall func()
}

func (f *solarFake) FetchSolar(_ context.Context, point forecast.Point, start, end forecast.CivilDate) ([]forecast.SolarDay, []forecast.SolarAbsence, error) {
	f.calls++
	f.point, f.start, f.end = point, start, end
	if f.afterCall != nil {
		f.afterCall()
	}
	return f.days, f.absences, f.err
}

type observerFake struct {
	calls       int
	model       string
	grid        string
	modelRun    time.Time
	observation forecast.PointRunObservation
	err         error
	afterCall   func()
}

func (f *observerFake) ObservePointRunAndRecordGap(_ context.Context, model, grid string, modelRun time.Time) (forecast.PointRunObservation, error) {
	f.calls++
	f.model, f.grid, f.modelRun = model, grid, modelRun
	if f.afterCall != nil {
		f.afterCall()
	}
	return f.observation, f.err
}

type cacheFake struct {
	observed forecast.ObservedRunIdentity
	found    bool
	value    forecast.PointGeneration
	hit      bool
	getCalls int
	getErr   error
	fillErr  error
	filled   []forecast.PointGeneration
}

func (f *cacheFake) CurrentObservedRun(context.Context, string, string) (forecast.ObservedRunIdentity, bool, error) {
	return f.observed, f.found, nil
}

func (f *cacheFake) Get(context.Context, forecast.RunID, forecast.PointGridCell) (forecast.PointGeneration, bool, error) {
	f.getCalls++
	return f.value, f.hit, f.getErr
}

func (f *cacheFake) Fill(_ context.Context, generation forecast.PointGeneration) (forecast.PointGeneration, error) {
	f.filled = append(f.filled, generation)
	return generation, f.fillErr
}

func TestQueryReturnsCurrentCacheHitWithoutCallingProviders(t *testing.T) {
	center := forecast.Point{Longitude: -8.5, Latitude: 43.2}
	modelRun := time.Date(2026, 9, 22, 0, 0, 0, 0, time.UTC)
	cell := forecast.PointGridCell{EastingIndex: 7, NorthingIndex: 9, Center: center}
	value := forecast.NumericValue{
		Model: "WRF", Grid: "1km", ModelRun: modelRun, ValidInstant: modelRun.Add(time.Hour),
		Variable: forecast.VariableAirTemperature, Unit: forecast.UnitDegreesCelsius, Value: 17,
		RequestedPoint: center, EffectivePoint: center,
		Provenance: forecast.Provenance{SourceField: "temperature", SourceVersion: "meteosix_v5"},
	}
	cache := &cacheFake{
		observed: forecast.ObservedRunIdentity{ID: 42, ModelRun: modelRun}, found: true,
		value: forecast.PointGeneration{RunID: 42, Cell: cell, Values: []forecast.NumericValue{value}}, hit: true,
	}
	numeric, solar, observer := &numericFake{}, &solarFake{}, &observerFake{}
	service := NewService(&gridFake{cell: cell}, numeric, solar, observer, cache, func() time.Time { return modelRun })

	result, err := service.Query(context.Background(), forecast.Point{Longitude: -8.51, Latitude: 43.19})
	if err != nil {
		t.Fatalf("query point: %v", err)
	}
	assertResultIdentity(t, result, modelRun, center)
	if len(result.Values) != 1 || result.Values[0] != value || result.Summary.Outcome != OutcomeCacheHit {
		t.Fatalf("unexpected cache-hit result: %+v", result)
	}
	if cache.getCalls != 1 || numeric.calls != 0 || solar.calls != 0 || observer.calls != 0 {
		t.Fatalf("cache hit did external work: get=%d numeric=%d solar=%d observe=%d", cache.getCalls, numeric.calls, solar.calls, observer.calls)
	}
}

// assertResultIdentity checks result names the WRF 1 km run at modelRun and
// the normalized cell centre.
func assertResultIdentity(t *testing.T, result Result, modelRun time.Time, center forecast.Point) {
	t.Helper()
	if result.Model != "WRF" || result.Grid != "1km" || !result.ModelRun.Equal(modelRun) || result.Center != center {
		t.Fatalf("unexpected point result identity: %+v", result)
	}
}
