package postgres_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/DeJordev/saefora/internal/forecast"
	forecastpostgres "github.com/DeJordev/saefora/internal/forecast/postgres"
)

// validPointGeneration has one valid item of every kind for its cell.
func validPointGeneration() forecast.PointGeneration {
	run := time.Date(2026, 9, 23, 6, 0, 0, 0, time.UTC)
	center := forecast.Point{Longitude: -8.3, Latitude: 42.6}
	date := forecast.CivilDate{Year: 2026, Month: time.September, Day: 23}
	provenance := forecast.Provenance{SourceField: "temperature", SourceVersion: "fixture-v1"}
	return forecast.PointGeneration{
		RunID: 1, Cell: forecast.PointGridCell{Center: center},
		Values: []forecast.NumericValue{{
			Model: "WRF", Grid: "1km", ModelRun: run, ValidInstant: run.Add(time.Hour),
			Variable: forecast.VariableAirTemperature, Unit: forecast.UnitDegreesCelsius, Value: 17,
			EffectivePoint: center, Provenance: provenance,
		}},
		Absences:      []forecast.NumericAbsence{{Cause: forecast.CauseSourceAbsent, SourceField: "snow_level", ValidInstant: run.Add(time.Hour)}},
		SolarDays:     []forecast.SolarDay{{Date: date, Sunrise: run, SolarNoon: run.Add(6 * time.Hour), Sunset: run.Add(12 * time.Hour), Duration: 12 * time.Hour, Provenance: provenance}},
		SolarAbsences: []forecast.SolarAbsence{{Cause: forecast.CauseSourceAbsent, Date: date}},
		RawResponses:  []forecast.PointRawResponse{{RetrievedAt: run, Response: []byte(`{}`)}},
	}
}

// TestPointCacheFillRejectsAnInvalidGenerationBeforeAnyIO rejects each
// invalid part of a generation; the nil database proves no I/O happens.
func TestPointCacheFillRejectsAnInvalidGenerationBeforeAnyIO(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*forecast.PointGeneration)
		stale  bool
	}{
		{"non-positive run", func(g *forecast.PointGeneration) { g.RunID = 0 }, true},
		{"invalid cell centre", func(g *forecast.PointGeneration) { g.Cell.Center.Latitude = 91 }, false},
		{"invalid value", func(g *forecast.PointGeneration) { g.Values[0].Unit = "" }, false},
		{"invalid absence", func(g *forecast.PointGeneration) { g.Absences[0].Cause = "secret" }, false},
		{"invalid solar day", func(g *forecast.PointGeneration) { g.SolarDays[0].Provenance.SourceField = "" }, false},
		{"invalid solar absence", func(g *forecast.PointGeneration) { g.SolarAbsences[0].Cause = "secret" }, false},
		{"empty raw response", func(g *forecast.PointGeneration) { g.RawResponses[0].Response = nil }, false},
		{"zero raw retrieval", func(g *forecast.PointGeneration) { g.RawResponses[0].RetrievedAt = time.Time{} }, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			generation := validPointGeneration()
			tc.mutate(&generation)

			_, err := forecastpostgres.NewPointCacheStore(nil).Fill(context.Background(), generation)
			if err == nil || errors.Is(err, forecast.ErrStalePointGeneration) != tc.stale || errors.Is(err, forecastpostgres.ErrPointCacheStorage) {
				t.Fatalf("expected a validation error (stale=%v), got %v", tc.stale, err)
			}
		})
	}
}

// TestPointCacheFillReachesStorageForAValidGeneration proves the fixture
// passes validation: with no database handle, only the transaction fails.
func TestPointCacheFillReachesStorageForAValidGeneration(t *testing.T) {
	_, err := forecastpostgres.NewPointCacheStore(nil).Fill(context.Background(), validPointGeneration())
	if !errors.Is(err, forecastpostgres.ErrPointCacheStorage) {
		t.Fatalf("expected the valid generation to reach storage, got %v", err)
	}
}
