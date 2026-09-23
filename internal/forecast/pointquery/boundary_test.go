package pointquery

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/DeJordev/saefora/internal/forecast"
)

func TestQueryRejectsInvalidInputBeforeAnyDependency(t *testing.T) {
	grid, numeric, solar, observer, cache := &gridFake{}, &numericFake{}, &solarFake{}, &observerFake{}, &cacheFake{}
	service := NewService(grid, numeric, solar, observer, cache, func() time.Time { return time.Time{} })

	_, err := service.Query(context.Background(), forecast.Point{Longitude: 181, Latitude: 42})
	if !errors.Is(err, forecast.ErrInvalidPoint) {
		t.Fatalf("expected invalid point error, got %v", err)
	}
	if grid.calls != 0 || numeric.calls != 0 || solar.calls != 0 || observer.calls != 0 || cache.getCalls != 0 || len(cache.filled) != 0 {
		t.Fatal("invalid input reached a dependency")
	}
}

func TestQuerySummaryContainsOnlyApprovedSafeFields(t *testing.T) {
	want := map[string]bool{
		"Outcome": true, "Model": true, "Grid": true, "ModelRun": true,
		"ObservedRunAdvanced": true, "GapRecorded": true,
		"NumericValues": true, "NumericAbsences": true, "SolarDays": true, "SolarAbsences": true,
	}
	typeOfSummary := reflect.TypeOf(Summary{})
	if typeOfSummary.NumField() != len(want) {
		t.Fatalf("summary has %d fields, expected the approved %d-field safe shape", typeOfSummary.NumField(), len(want))
	}
	for i := 0; i < typeOfSummary.NumField(); i++ {
		if !want[typeOfSummary.Field(i).Name] {
			t.Errorf("summary has unapproved field %q", typeOfSummary.Field(i).Name)
		}
	}
}

func TestQuerySanitizesProviderFailureWhilePreservingCause(t *testing.T) {
	center := forecast.Point{Longitude: -8.5, Latitude: 43.2}
	providerErr := errors.New("secret coordinate -8.5,43.2 and authenticated URL https://private.invalid")
	numeric := &numericFake{err: providerErr}
	cache := &cacheFake{}
	service := NewService(&gridFake{cell: forecast.PointGridCell{Center: center}}, numeric, &solarFake{}, &observerFake{}, cache, func() time.Time { return time.Time{} })

	_, err := service.Query(context.Background(), center)
	if !errors.Is(err, providerErr) {
		t.Fatalf("expected wrapped provider cause, got %v", err)
	}
	if strings.Contains(err.Error(), "-8.5") || strings.Contains(err.Error(), "private.invalid") {
		t.Fatalf("outward error disclosed point-query details: %v", err)
	}
	if len(cache.filled) != 0 {
		t.Fatal("numeric failure wrote a generation")
	}
}

func TestQueryTreatsStaleCacheFillAsUncachedResult(t *testing.T) {
	center := forecast.Point{Longitude: -8.5, Latitude: 43.2}
	modelRun := time.Date(2026, 9, 20, 0, 0, 0, 0, time.UTC)
	response := forecast.NumericForecast{Model: "WRF", Grid: "1km", ModelRun: modelRun, Values: []forecast.NumericValue{{Model: "WRF", Grid: "1km", ModelRun: modelRun, ValidInstant: modelRun.Add(time.Hour), RequestedPoint: center}}}
	observer := &observerFake{observation: forecast.PointRunObservation{CandidateRunID: 2, ObservedRunID: 2}}
	cache := &cacheFake{fillErr: forecast.ErrStalePointGeneration}
	service := NewService(&gridFake{cell: forecast.PointGridCell{Center: center}}, &numericFake{response: response}, &solarFake{}, observer, cache, func() time.Time { return modelRun })

	result, err := service.Query(context.Background(), center)
	if err != nil {
		t.Fatalf("stale fill should return the provider result: %v", err)
	}
	if result.Summary.Outcome != OutcomeUncachedStaleRun || len(result.Values) != 1 {
		t.Fatalf("expected uncached stale provider result, got %+v", result)
	}
}

func TestQueryDoesNotObserveOrStoreWhenNumericFetchCancels(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	center := forecast.Point{Longitude: -8.5, Latitude: 43.2}
	numeric := &numericFake{afterCall: cancel}
	observer, cache := &observerFake{}, &cacheFake{}
	service := NewService(&gridFake{cell: forecast.PointGridCell{Center: center}}, numeric, &solarFake{}, observer, cache, func() time.Time { return time.Time{} })

	_, err := service.Query(ctx, center)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected cancellation, got %v", err)
	}
	if observer.calls != 0 || len(cache.filled) != 0 {
		t.Fatalf("canceled numeric request advanced or filled state: observer=%d fills=%d", observer.calls, len(cache.filled))
	}
}

func TestQuerySanitizesCacheStorageFailure(t *testing.T) {
	center := forecast.Point{Longitude: -8.5, Latitude: 43.2}
	modelRun := time.Date(2026, 9, 20, 0, 0, 0, 0, time.UTC)
	response := forecast.NumericForecast{Model: "WRF", Grid: "1km", ModelRun: modelRun, Values: []forecast.NumericValue{{Model: "WRF", Grid: "1km", ModelRun: modelRun, ValidInstant: modelRun.Add(time.Hour), RequestedPoint: center}}}
	storageErr := errors.New("database error at private endpoint")
	cache := &cacheFake{fillErr: storageErr}
	observer := &observerFake{observation: forecast.PointRunObservation{CandidateRunID: 2, ObservedRunID: 2}}
	service := NewService(&gridFake{cell: forecast.PointGridCell{Center: center}}, &numericFake{response: response}, &solarFake{}, observer, cache, func() time.Time { return modelRun })

	_, err := service.Query(context.Background(), center)
	if !errors.Is(err, storageErr) {
		t.Fatalf("expected wrapped storage failure, got %v", err)
	}
	if strings.Contains(err.Error(), "private endpoint") {
		t.Fatalf("outward error disclosed storage details: %v", err)
	}
}
