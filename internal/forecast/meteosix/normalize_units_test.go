package meteosix

import (
	"fmt"
	"testing"

	"github.com/DeJordev/saefora/internal/forecast"
)

// The live service serves `degc`, `kmh` and `deg` while the manual's variable
// table documents `degC` and `kmh_deg` (FC-32 live run 2). Both spellings of
// each field normalize; every other label, including case variants outside
// the closed set, stays invalid_unit.

func TestNormalizeNumericTemperatureUnitLabels(t *testing.T) {
	tests := []struct {
		units    string
		accepted bool
	}{
		{units: "degc", accepted: true},
		{units: "degC", accepted: true},
		{units: "DEGC", accepted: false},
		{units: "degK", accepted: false},
	}
	for _, tt := range tests {
		t.Run(tt.units, func(t *testing.T) {
			variable := fmt.Sprintf(`{"name":"temperature","model":"WRF","grid":"1km","units":%q,"geometry":{"type":"Point","coordinates":[-8.5,43.2]},"values":[{"timeInstant":"2026-09-20T01:00:00+00:00","modelRun":"2026-09-20T00:00:00+00:00","value":15}]}`, tt.units)
			values, absences := normalizeOneVariable(t, variable)

			if !tt.accepted {
				assertRejectedUnit(t, values, absences)
				return
			}
			if len(absences) != 0 || len(values) != 1 {
				t.Fatalf("values = %+v, absences = %+v; want one value", values, absences)
			}
			if got := values[0]; got.Variable != forecast.VariableAirTemperature || got.Unit != forecast.UnitDegreesCelsius || got.Value != 15 {
				t.Fatalf("value = %+v, want 15 degrees_celsius air_temperature", got)
			}
		})
	}
}

func TestNormalizeNumericWindUnitLabels(t *testing.T) {
	tests := []struct {
		moduleUnits    string
		directionUnits string
		accepted       bool
	}{
		{moduleUnits: "kmh", directionUnits: "deg", accepted: true},
		{moduleUnits: "kmh_deg", directionUnits: "kmh_deg", accepted: true},
		{moduleUnits: "KMH", directionUnits: "deg", accepted: false},
		{moduleUnits: "ms", directionUnits: "deg", accepted: false},
		{moduleUnits: "kmh", directionUnits: "DEG", accepted: false},
		{moduleUnits: "kmh", directionUnits: "kmh", accepted: false},
	}
	for _, tt := range tests {
		t.Run(tt.moduleUnits+"/"+tt.directionUnits, func(t *testing.T) {
			variable := fmt.Sprintf(`{"name":"wind","model":"WRF","grid":"1km","moduleUnits":%q,"directionUnits":%q,"geometry":{"type":"Point","coordinates":[-8.5,43.2]},"values":[{"timeInstant":"2026-09-20T01:00:00+00:00","modelRun":"2026-09-20T00:00:00+00:00","moduleValue":36,"directionValue":180}]}`, tt.moduleUnits, tt.directionUnits)
			values, absences := normalizeOneVariable(t, variable)

			if !tt.accepted {
				assertRejectedUnit(t, values, absences)
				return
			}
			if len(absences) != 0 || len(values) != 2 {
				t.Fatalf("values = %+v, absences = %+v; want speed and direction", values, absences)
			}
			byVariable := map[forecast.CanonicalVariable]forecast.NumericValue{values[0].Variable: values[0], values[1].Variable: values[1]}
			if speed := byVariable[forecast.VariableWindSpeed]; speed.Unit != forecast.UnitMetresPerSecond || speed.Value != 10 {
				t.Fatalf("wind speed = %+v, want 10 metres_per_second", speed)
			}
			if direction := byVariable[forecast.VariableWindDirection]; direction.Unit != forecast.UnitDegrees || direction.Value != 180 {
				t.Fatalf("wind direction = %+v, want 180 degrees", direction)
			}
		})
	}
}

func normalizeOneVariable(t *testing.T, variable string) ([]forecast.NumericValue, []forecast.NumericAbsence) {
	t.Helper()
	raw := []byte(`{"type":"FeatureCollection","features":[{"type":"Feature","geometry":{"type":"Point","coordinates":[-8.5,43.2]},"properties":{"days":[{"variables":[` + variable + `]}]}}]}`)
	values, _, absences, err := NormalizeNumeric(NumericBatch{PointCount: 1, RawResponse: raw}, []Point{{Longitude: -8.5, Latitude: 43.2}})
	if err != nil {
		t.Fatalf("NormalizeNumeric: %v", err)
	}
	return values, absences
}

func assertRejectedUnit(t *testing.T, values []forecast.NumericValue, absences []forecast.NumericAbsence) {
	t.Helper()
	if len(values) != 0 {
		t.Fatalf("expected no values for a rejected unit, got %+v", values)
	}
	assertSingleAbsence(t, absences, forecast.CauseNormalizationRejected, "invalid_unit")
}
