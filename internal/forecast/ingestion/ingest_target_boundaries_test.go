package ingestion

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/DeJordev/saefora/internal/forecast"
)

var boundaryPoint = Point{Longitude: -8.5, Latitude: 43.2}

func boundaryTarget() TargetReference {
	return TargetReference{Revision: 7, Point: boundaryPoint}
}

func TestIngestTargetRejectsInvalidInputBeforeFetching(t *testing.T) {
	ended := time.Date(2026, 9, 20, 0, 0, 0, 0, time.UTC)
	cases := []struct {
		name   string
		ctx    context.Context
		target TargetReference
		clock  Clock
	}{
		{"nil context", nil, boundaryTarget(), fixedClock()},
		{"inactive target", context.Background(), TargetReference{Revision: 7, Point: boundaryPoint, ValidUntil: &ended}, fixedClock()},
		{"invalid point", context.Background(), TargetReference{Revision: 7, Point: Point{Longitude: 200, Latitude: 43.2}}, fixedClock()},
		{"non-positive revision", context.Background(), TargetReference{Point: boundaryPoint}, fixedClock()},
		{"nil dependency", context.Background(), boundaryTarget(), nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			provider := &fakeNumericProvider{response: validNumericForecast()}

			_, err := IngestTarget(tc.ctx, tc.target, provider, &fakeSolarProvider{}, &fakeRawResponseStore{}, &fakeValueStore{}, tc.clock)
			if err == nil {
				t.Fatal("expected invalid input to be rejected")
			}
			if provider.calls != 0 {
				t.Fatalf("expected no provider call, got %d", provider.calls)
			}
		})
	}
}

func TestIngestTargetStopsWhenCanceledDuringFetch(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	provider := &fakeNumericProvider{response: validNumericForecast(), afterFetch: cancel}
	rawStore := &fakeRawResponseStore{}

	_, err := IngestTarget(ctx, boundaryTarget(), provider, &fakeSolarProvider{}, rawStore, &fakeValueStore{}, fixedClock())
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected cancellation after the fetch, got %v", err)
	}
	if len(rawStore.artifacts) != 0 {
		t.Fatalf("expected no raw artifact after cancellation, got %d", len(rawStore.artifacts))
	}
}

// TestIngestTargetStopsArchiveWhenCanceledAfterValues cancels right after the
// numeric values are stored, so the next archive step must stop.
func TestIngestTargetStopsArchiveWhenCanceledAfterValues(t *testing.T) {
	sky := func(response NumericForecast) NumericForecast {
		response.SkyConditions = []SkyCondition{{
			Model: response.Model, Grid: response.Grid, ModelRun: response.ModelRun,
			ValidInstant: response.ModelRun.Add(time.Hour), Code: "SUNNY",
			RequestedPoint: boundaryPoint, EffectivePoint: boundaryPoint,
			Provenance: Provenance{SourceField: "sky_state", SourceVersion: "meteosix_v5"},
		}}
		return response
	}
	absence := func(response NumericForecast) NumericForecast {
		response.Absences = []NumericAbsence{{Cause: CauseSourceAbsent, SourceField: "wind", RequestedPoint: boundaryPoint, ValidInstant: response.ModelRun.Add(time.Hour)}}
		return response
	}
	cases := []struct {
		name     string
		response NumericForecast
	}{
		{"before sky conditions", sky(validNumericForecast())},
		{"before absences", absence(validNumericForecast())},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			valueStore := &fakeValueStore{afterValue: cancel}

			_, err := IngestTarget(ctx, boundaryTarget(), &fakeNumericProvider{response: tc.response}, &fakeSolarProvider{}, &fakeRawResponseStore{}, valueStore, fixedClock())
			if !errors.Is(err, context.Canceled) {
				t.Fatalf("expected cancellation, got %v", err)
			}
			if len(valueStore.values) != 1 || len(valueStore.sky) != 0 || len(valueStore.absences) != 0 {
				t.Fatalf("expected only the value stored, got values=%d sky=%d absences=%d", len(valueStore.values), len(valueStore.sky), len(valueStore.absences))
			}
		})
	}
}

// TestIngestTargetRecordsSolarAbsenceFailures covers both ways storing solar
// absences can stop after the solar days: cancellation and a store error.
// Neither invalidates the atmospheric result.
func TestIngestTargetRecordsSolarAbsenceFailures(t *testing.T) {
	storeErr := errors.New("solar absence store failed")
	response := validNumericForecast()
	start, _, _ := forecast.SolarCoverageRange(response)
	cases := []struct {
		name   string
		cancel bool
		err    error
		want   error
	}{
		{"cancellation", true, nil, context.Canceled},
		{"store error", false, storeErr, storeErr},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			solarProvider := &fakeSolarProvider{
				days:     []SolarDay{{Point: boundaryPoint, Date: start}},
				absences: []SolarAbsence{{Cause: CauseSourceAbsent, Point: boundaryPoint, Date: start}},
			}
			valueStore := &fakeValueStore{solarAbsenceErr: tc.err}
			if tc.cancel {
				valueStore.afterSolarDay = cancel
			}

			result, err := IngestTarget(ctx, boundaryTarget(), &fakeNumericProvider{response: response}, solarProvider, &fakeRawResponseStore{}, valueStore, fixedClock())
			if err != nil {
				t.Fatalf("expected the atmospheric pass to still succeed, got %v", err)
			}
			if !errors.Is(result.Solar.Err, tc.want) || result.Solar.Days != 1 || result.Solar.Absences != 0 {
				t.Fatalf("expected one stored day and a recorded absence failure, got %+v", result.Solar)
			}
		})
	}
}
