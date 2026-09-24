package adminapp

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"

	"github.com/DeJordev/saefora/internal/forecast"
	"github.com/DeJordev/saefora/internal/forecast/pointquery"
)

// TestForecastPointWritesEveryResultLine pins the whole stdout rendering: the
// horizon spans the earliest and latest value whatever their order, each
// variable's effective point is printed once, and solar lines follow.
func TestForecastPointWritesEveryResultLine(t *testing.T) {
	point := forecast.Point{Latitude: 42.5, Longitude: -8.25}
	date := forecast.CivilDate{Year: 2026, Month: time.September, Day: 23}
	value := func(offset time.Duration, reading float64) forecast.NumericValue {
		return forecast.NumericValue{Variable: forecast.VariableAirTemperature, Unit: forecast.UnitDegreesCelsius, Value: reading, ValidInstant: forecastTestInstant.Add(offset), EffectivePoint: point}
	}
	result := pointquery.Result{
		Model: "WRF", Grid: "1km", ModelRun: forecastTestInstant, Center: point,
		Values:        []forecast.NumericValue{value(0, 12), value(-2*time.Hour, 10), value(3*time.Hour, 15)},
		Absences:      []forecast.NumericAbsence{{Cause: forecast.CauseSourceAbsent, SourceField: "snow_level", ValidInstant: forecastTestInstant, Detail: "missing_hour"}},
		SolarDays:     []forecast.SolarDay{{Date: date, Sunrise: forecastTestInstant.Add(-4 * time.Hour), SolarNoon: forecastTestInstant, Sunset: forecastTestInstant.Add(8 * time.Hour)}},
		SolarAbsences: []forecast.SolarAbsence{{Cause: forecast.CauseSourceAbsent, Date: forecast.CivilDate{Year: 2026, Month: time.September, Day: 24}, Detail: "not_published"}},
		Summary:       pointquery.Summary{Outcome: pointquery.OutcomeCacheHit},
	}
	var stdout bytes.Buffer
	writePointResult(&stdout, result)

	want := strings.Join([]string{
		"outcome: cache_hit",
		"model: WRF/1km run=2026-09-23T12:00:00Z horizon=2026-09-23T10:00:00Z..2026-09-23T15:00:00Z",
		"cell_center: 42.500000,-8.250000",
		"effective_point: air_temperature 42.500000,-8.250000",
		"value: air_temperature 2026-09-23T12:00:00Z degrees_celsius=12",
		"value: air_temperature 2026-09-23T10:00:00Z degrees_celsius=10",
		"value: air_temperature 2026-09-23T15:00:00Z degrees_celsius=15",
		"absence: snow_level 2026-09-23T12:00:00Z cause=source_absent detail=missing_hour",
		"solar: 2026-09-23 sunrise=2026-09-23T08:00:00Z noon=2026-09-23T12:00:00Z sunset=2026-09-23T20:00:00Z",
		"solar_absence: 2026-09-24 cause=source_absent detail=not_published",
	}, "\n") + "\n"
	if stdout.String() != want {
		t.Fatalf("stdout =\n%s\nwant\n%s", stdout.String(), want)
	}
}

func TestForecastPointWritesPlaceholdersWithoutRunOrValues(t *testing.T) {
	var stdout bytes.Buffer
	writePointResult(&stdout, pointquery.Result{Summary: pointquery.Summary{Outcome: pointquery.OutcomeUncachedNoRun}})
	if !strings.Contains(stdout.String(), "run=- horizon=-") {
		t.Fatalf("stdout = %q", stdout.String())
	}
}

func TestForecastDispatchRoutesPointCommand(t *testing.T) {
	var stdout, stderr bytes.Buffer
	status := dispatchContext(context.Background(), []string{"point", "--help"}, &stdout, &stderr, connectors{})
	if status != exitSuccess || !strings.HasPrefix(stdout.String(), "Usage: admin forecast point") || stderr.Len() != 0 {
		t.Fatalf("status=%d stdout=%q stderr=%q", status, stdout.String(), stderr.String())
	}
}
