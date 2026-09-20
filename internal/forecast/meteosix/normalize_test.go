package meteosix

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/DeJordev/saefora/internal/forecast"
)

func loadNumericValidFixture(t *testing.T) []byte {
	t.Helper()

	raw, err := os.ReadFile("testdata/numeric-valid.json")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	return raw
}

func fixturePoints() []Point {
	return []Point{
		{Longitude: -8.5, Latitude: 43.2},
		{Longitude: -8.5, Latitude: 43.2},
	}
}

func validNumericBatch(t *testing.T) NumericBatch {
	t.Helper()

	return NumericBatch{FirstPointIndex: 0, PointCount: 2, RawResponse: loadNumericValidFixture(t)}
}

// normalizeValidFixture runs NormalizeNumeric against the shared valid
// fixture and points, failing the test on error. It is the common
// arrange+act step for every test that expects success.
func normalizeValidFixture(t *testing.T) ([]forecast.NumericValue, []forecast.SkyCondition) {
	t.Helper()

	values, skyConditions, err := NormalizeNumeric(validNumericBatch(t), fixturePoints())
	if err != nil {
		t.Fatalf("NormalizeNumeric: %v", err)
	}
	return values, skyConditions
}

func mustParseInstant(t *testing.T, value string) time.Time {
	t.Helper()

	instant, err := time.Parse(time.RFC3339, value)
	if err != nil {
		t.Fatalf("parse instant %q: %v", value, err)
	}
	return instant
}

func TestNormalizeNumericValidMapsAllEightSourceFields(t *testing.T) {
	values, skyConditions := normalizeValidFixture(t)

	wantVariables := map[forecast.CanonicalVariable]bool{
		forecast.VariableAirTemperature:      false,
		forecast.VariableHourlyPrecipitation: false,
		forecast.VariableWindSpeed:           false,
		forecast.VariableWindDirection:       false,
		forecast.VariableRelativeHumidity:    false,
		forecast.VariableCloudCover:          false,
		forecast.VariableSeaLevelPressure:    false,
		forecast.VariableSnowLevel:           false,
	}
	for _, value := range values {
		if _, ok := wantVariables[value.Variable]; !ok {
			t.Fatalf("unexpected canonical variable %q", value.Variable)
		}
		wantVariables[value.Variable] = true
	}
	for variable, seen := range wantVariables {
		if !seen {
			t.Errorf("canonical variable %q was never produced", variable)
		}
	}

	if len(skyConditions) == 0 {
		t.Fatal("expected at least one SkyCondition")
	}
}

// TestNormalizeNumericValidPreservesSourceFieldAndVersionForEveryVariable
// proves the "source field/version" part of acceptance criterion 2 for every
// canonical variable, not just wind (SourceField) and sky_state
// (SourceVersion), which the other tests already happen to cover.
func TestNormalizeNumericValidPreservesSourceFieldAndVersionForEveryVariable(t *testing.T) {
	values, skyConditions := normalizeValidFixture(t)

	wantSourceFieldByVariable := map[forecast.CanonicalVariable]string{
		forecast.VariableAirTemperature:      "temperature",
		forecast.VariableHourlyPrecipitation: "precipitation_amount",
		forecast.VariableWindSpeed:           "wind",
		forecast.VariableWindDirection:       "wind",
		forecast.VariableRelativeHumidity:    "relative_humidity",
		forecast.VariableCloudCover:          "cloud_area_fraction",
		forecast.VariableSeaLevelPressure:    "air_pressure_at_sea_level",
		forecast.VariableSnowLevel:           "snow_level",
	}

	for _, value := range values {
		wantSourceField, ok := wantSourceFieldByVariable[value.Variable]
		if !ok {
			t.Fatalf("no expected SourceField recorded for canonical variable %q", value.Variable)
		}
		if value.Provenance.SourceField != wantSourceField {
			t.Errorf("%s: Provenance.SourceField = %q, want %q", value.Variable, value.Provenance.SourceField, wantSourceField)
		}
		if value.Provenance.SourceVersion != "meteosix_v5" {
			t.Errorf("%s: Provenance.SourceVersion = %q, want meteosix_v5", value.Variable, value.Provenance.SourceVersion)
		}
	}

	for _, sky := range skyConditions {
		if sky.Provenance.SourceField != "sky_state" {
			t.Errorf("sky condition Provenance.SourceField = %q, want sky_state", sky.Provenance.SourceField)
		}
		if sky.Provenance.SourceVersion != "meteosix_v5" {
			t.Errorf("sky condition Provenance.SourceVersion = %q, want meteosix_v5", sky.Provenance.SourceVersion)
		}
	}
}

func TestNormalizeNumericValidConvertsWindSpeedFromKmhToMetresPerSecond(t *testing.T) {
	values, _ := normalizeValidFixture(t)

	var speed, direction *forecast.NumericValue
	for i := range values {
		switch values[i].Variable {
		case forecast.VariableWindSpeed:
			speed = &values[i]
		case forecast.VariableWindDirection:
			direction = &values[i]
		}
	}
	if speed == nil || direction == nil {
		t.Fatal("expected both wind speed and wind direction values")
	}

	const wantSpeedMetresPerSecond = 10.0 // 36 km/h / 3.6
	if speed.Value != wantSpeedMetresPerSecond {
		t.Errorf("wind speed = %v, want %v", speed.Value, wantSpeedMetresPerSecond)
	}
	if speed.Unit != forecast.UnitMetresPerSecond {
		t.Errorf("wind speed unit = %q, want %q", speed.Unit, forecast.UnitMetresPerSecond)
	}
	if direction.Value != 180 {
		t.Errorf("wind direction = %v, want 180", direction.Value)
	}
	if direction.Unit != forecast.UnitDegrees {
		t.Errorf("wind direction unit = %q, want %q", direction.Unit, forecast.UnitDegrees)
	}
	if speed.Provenance.SourceField != "wind" || direction.Provenance.SourceField != "wind" {
		t.Errorf("expected both wind values to carry SourceField \"wind\", got %q and %q", speed.Provenance.SourceField, direction.Provenance.SourceField)
	}
}

func TestNormalizeNumericValidPreservesSkyConditionCodeAndDropsIconURL(t *testing.T) {
	_, skyConditions := normalizeValidFixture(t)

	if len(skyConditions) != 1 {
		t.Fatalf("expected exactly one SkyCondition, got %d", len(skyConditions))
	}
	sky := skyConditions[0]
	if sky.Code != "SUNNY" {
		t.Errorf("sky condition code = %q, want SUNNY", sky.Code)
	}
	if sky.Provenance.SourceVersion != "meteosix_v5" {
		t.Errorf("sky condition source version = %q, want meteosix_v5", sky.Provenance.SourceVersion)
	}

	raw := loadNumericValidFixture(t)
	if !strings.Contains(string(raw), "iconURL") {
		t.Fatal("fixture must contain an iconURL to prove it is discarded, not merely absent")
	}
	// A type-level guarantee: forecast.SkyCondition and forecast.NumericValue
	// have no field that could hold an icon URL, so no reflection check is
	// needed here beyond the fixture containing one.
}

func TestNormalizeNumericValidPreservesRequestedAndEffectivePoints(t *testing.T) {
	values, _ := normalizeValidFixture(t)

	requested := forecast.Point{Longitude: -8.5, Latitude: 43.2}
	adjustedEffective := forecast.Point{Longitude: -8.501, Latitude: 43.201}
	unadjustedEffective := forecast.Point{Longitude: -8.5, Latitude: 43.2}

	var sawAdjusted, sawUnadjusted bool
	for _, value := range values {
		if value.RequestedPoint != requested {
			t.Fatalf("value %+v: RequestedPoint = %v, want %v", value, value.RequestedPoint, requested)
		}
		switch value.Variable {
		case forecast.VariableAirTemperature:
			// point[1]'s temperature (value 99) is deliberately unadjusted
			// in the fixture; only point[0]'s readings (15, 16) exercise
			// the adjusted geometry case here.
			if value.Value == 15 || value.Value == 16 {
				if value.EffectivePoint != adjustedEffective {
					t.Errorf("temperature EffectivePoint = %v, want %v (adjusted)", value.EffectivePoint, adjustedEffective)
				}
				sawAdjusted = true
			}
		case forecast.VariableHourlyPrecipitation:
			if value.EffectivePoint != unadjustedEffective {
				t.Errorf("precipitation EffectivePoint = %v, want %v (unadjusted)", value.EffectivePoint, unadjustedEffective)
			}
			sawUnadjusted = true
		}
		if value.Model != "WRF" || value.Grid != "1km" {
			t.Errorf("value %+v: Model/Grid = %q/%q, want WRF/1km", value, value.Model, value.Grid)
		}
	}
	if !sawAdjusted || !sawUnadjusted {
		t.Fatal("fixture must exercise both an adjusted and an unadjusted effective point")
	}
}

func TestNormalizeNumericValidConcatenatesMultiDaySeriesInOrder(t *testing.T) {
	values, _ := normalizeValidFixture(t)

	requested := forecast.Point{Longitude: -8.5, Latitude: 43.2}
	var series []forecast.NumericValue
	for _, value := range values {
		if value.Variable == forecast.VariableAirTemperature && value.RequestedPoint == requested {
			series = append(series, value)
		}
	}

	// Both point[0] (two days) and point[1] (one day, distinct value) report
	// temperature, so filter to point[0]'s two-day series by instant.
	var point0Series []forecast.NumericValue
	for _, value := range series {
		if value.Value == 15 || value.Value == 16 {
			point0Series = append(point0Series, value)
		}
	}

	if len(point0Series) != 2 {
		t.Fatalf("expected a 2-instant temperature series for point[0], got %d", len(point0Series))
	}
	wantFirst := mustParseInstant(t, "2026-09-20T00:00:00Z")
	wantSecond := mustParseInstant(t, "2026-09-21T00:00:00Z")
	if !point0Series[0].ValidInstant.Equal(wantFirst) || point0Series[0].Value != 15 {
		t.Errorf("first instant = %v/%v, want %v/15", point0Series[0].ValidInstant, point0Series[0].Value, wantFirst)
	}
	if !point0Series[1].ValidInstant.Equal(wantSecond) || point0Series[1].Value != 16 {
		t.Errorf("second instant = %v/%v, want %v/16", point0Series[1].ValidInstant, point0Series[1].Value, wantSecond)
	}
	if !point0Series[0].ModelRun.Equal(point0Series[1].ModelRun) {
		t.Errorf("expected both instants to share the same model run, got %v and %v", point0Series[0].ModelRun, point0Series[1].ModelRun)
	}
}

func TestNormalizeNumericValidAttributesDuplicateCoordinatesByPosition(t *testing.T) {
	values, _ := normalizeValidFixture(t)

	var point1Temperature *forecast.NumericValue
	for i := range values {
		if values[i].Variable == forecast.VariableAirTemperature && values[i].Value == 99 {
			point1Temperature = &values[i]
		}
	}
	if point1Temperature == nil {
		t.Fatal("expected point[1]'s distinct temperature value (99) to be present")
	}
	wantRequested := forecast.Point{Longitude: -8.5, Latitude: 43.2}
	if point1Temperature.RequestedPoint != wantRequested {
		t.Errorf("point[1] temperature RequestedPoint = %v, want %v", point1Temperature.RequestedPoint, wantRequested)
	}
}

func TestNormalizeNumericRejectsPointCountMismatch(t *testing.T) {
	_, _, err := NormalizeNumeric(validNumericBatch(t), []Point{{Longitude: -8.5, Latitude: 43.2}})
	if err == nil {
		t.Fatal("expected an error when points does not match batch.PointCount")
	}
	if strings.Contains(err.Error(), "-8.5") {
		t.Errorf("error must not contain a coordinate: %v", err)
	}
}

func TestNormalizeNumericRejectsFewerFeaturesThanPoints(t *testing.T) {
	raw := []byte(`{"type":"FeatureCollection","features":[]}`)
	batch := NumericBatch{FirstPointIndex: 0, PointCount: 2, RawResponse: raw}

	_, _, err := NormalizeNumeric(batch, fixturePoints())
	if err == nil {
		t.Fatal("expected an error when there are fewer features than points")
	}
}

// rawFeatureWithCoordinates builds a one-point, one-variable, one-value
// response whose variable geometry uses the given raw "coordinates" JSON
// fragment (e.g. "[-8.5,43.2]", "[]", "null"), so tests can isolate
// malformed/degenerate geometry from an otherwise valid response.
func rawFeatureWithCoordinates(coordinatesJSON string) []byte {
	return []byte(`{"type":"FeatureCollection","features":[{"type":"Feature","geometry":{"type":"Point","coordinates":[-8.5,43.2]},"properties":{"days":[{"variables":[{"name":"temperature","geometry":{"type":"Point","coordinates":` + coordinatesJSON + `},"values":[{"timeInstant":"2026-09-20T00:00:00+00:00","modelRun":"2026-09-20T00:00:00+00:00","value":15}]}]}]}}]}`)
}

// A geometry with fewer than two coordinates, or none at all, is the same
// class of bug as a null value: Go's json.Unmarshal into a [2]float64 array
// silently zero-fills missing elements instead of erroring, which would
// fabricate an EffectivePoint of (0,0) — a plausible-looking coordinate —
// instead of failing. CONTEXT.md's "Punto efectivo de pronóstico" requires
// this provenance to be exact, never a silent default.
func TestNormalizeNumericRejectsShortCoordinates(t *testing.T) {
	batch := NumericBatch{FirstPointIndex: 0, PointCount: 1, RawResponse: rawFeatureWithCoordinates("[-8.5]")}

	_, _, err := NormalizeNumeric(batch, []Point{{Longitude: -8.5, Latitude: 43.2}})
	if err == nil {
		t.Fatal("expected an error for a one-element coordinates array, not a fabricated (0,0) latitude")
	}
}

func TestNormalizeNumericRejectsEmptyCoordinates(t *testing.T) {
	batch := NumericBatch{FirstPointIndex: 0, PointCount: 1, RawResponse: rawFeatureWithCoordinates("[]")}

	_, _, err := NormalizeNumeric(batch, []Point{{Longitude: -8.5, Latitude: 43.2}})
	if err == nil {
		t.Fatal("expected an error for an empty coordinates array, not a fabricated (0,0) point")
	}
}

func TestNormalizeNumericRejectsNullCoordinates(t *testing.T) {
	batch := NumericBatch{FirstPointIndex: 0, PointCount: 1, RawResponse: rawFeatureWithCoordinates("null")}

	_, _, err := NormalizeNumeric(batch, []Point{{Longitude: -8.5, Latitude: 43.2}})
	if err == nil {
		t.Fatal("expected an error for null coordinates, not a fabricated (0,0) point")
	}
}

func TestNormalizeNumericRejectsUnrecognizedSourceField(t *testing.T) {
	raw := []byte(`{"type":"FeatureCollection","features":[{"type":"Feature","geometry":{"type":"Point","coordinates":[-8.5,43.2]},"properties":{"days":[{"variables":[{"name":"sea_water_salinity","geometry":{"type":"Point","coordinates":[-8.5,43.2]},"values":[{"timeInstant":"2026-09-20T00:00:00+00:00","modelRun":"2026-09-20T00:00:00+00:00","value":35}]}]}]}}]}`)
	batch := NumericBatch{FirstPointIndex: 0, PointCount: 1, RawResponse: raw}

	_, _, err := NormalizeNumeric(batch, []Point{{Longitude: -8.5, Latitude: 43.2}})
	if err == nil {
		t.Fatal("expected an error for a source field outside the eight approved WRF variables")
	}
}

// A "null" value/model run is the documented MeteoSIX shape for "no data for
// this hour" (an hour within range that simply was not produced). Silently
// decoding it as 0 would misrepresent absence as a real reading, which
// SPEC.md's Missing data section forbids. FC-04 does not classify the cause
// (that is FC-05's job), but it must not fabricate a value either.
func TestNormalizeNumericRejectsNullScalarValue(t *testing.T) {
	raw := []byte(`{"type":"FeatureCollection","features":[{"type":"Feature","geometry":{"type":"Point","coordinates":[-8.5,43.2]},"properties":{"days":[{"variables":[{"name":"temperature","geometry":{"type":"Point","coordinates":[-8.5,43.2]},"values":[{"timeInstant":"2026-09-20T00:00:00+00:00","modelRun":"2026-09-20T00:00:00+00:00","value":null}]}]}]}}]}`)
	batch := NumericBatch{FirstPointIndex: 0, PointCount: 1, RawResponse: raw}

	_, _, err := NormalizeNumeric(batch, []Point{{Longitude: -8.5, Latitude: 43.2}})
	if err == nil {
		t.Fatal("expected an error for a null temperature value, not a fabricated 0")
	}
}

func TestNormalizeNumericRejectsNullSkyStateValue(t *testing.T) {
	raw := []byte(`{"type":"FeatureCollection","features":[{"type":"Feature","geometry":{"type":"Point","coordinates":[-8.5,43.2]},"properties":{"days":[{"variables":[{"name":"sky_state","geometry":{"type":"Point","coordinates":[-8.5,43.2]},"values":[{"timeInstant":"2026-09-20T00:00:00+00:00","modelRun":"2026-09-20T00:00:00+00:00","value":null}]}]}]}}]}`)
	batch := NumericBatch{FirstPointIndex: 0, PointCount: 1, RawResponse: raw}

	_, _, err := NormalizeNumeric(batch, []Point{{Longitude: -8.5, Latitude: 43.2}})
	if err == nil {
		t.Fatal("expected an error for a null sky_state value, not a fabricated empty code")
	}
}
