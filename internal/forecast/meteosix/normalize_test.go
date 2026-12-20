package meteosix

import (
	"fmt"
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

	values, skyConditions, absences, err := NormalizeNumeric(validNumericBatch(t), fixturePoints())
	if err != nil {
		t.Fatalf("NormalizeNumeric: %v", err)
	}
	if len(absences) != 0 {
		t.Fatalf("expected no absences for the fully-valid fixture, got %+v", absences)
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

	speed, direction := findWindValues(values)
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

// findWindValues returns the last wind speed and wind direction in values,
// or nil for a variable that is missing.
func findWindValues(values []forecast.NumericValue) (speed, direction *forecast.NumericValue) {
	for i := range values {
		switch values[i].Variable {
		case forecast.VariableWindSpeed:
			speed = &values[i]
		case forecast.VariableWindDirection:
			direction = &values[i]
		}
	}
	return speed, direction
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
		adjusted, unadjusted := checkFixtureEffectivePoint(t, value, adjustedEffective, unadjustedEffective)
		sawAdjusted = sawAdjusted || adjusted
		sawUnadjusted = sawUnadjusted || unadjusted
		if value.Model != "WRF" || value.Grid != "1km" {
			t.Errorf("value %+v: Model/Grid = %q/%q, want WRF/1km", value, value.Model, value.Grid)
		}
	}
	if !sawAdjusted || !sawUnadjusted {
		t.Fatal("fixture must exercise both an adjusted and an unadjusted effective point")
	}
}

// checkFixtureEffectivePoint checks value's effective point where the
// fixture pins it, and reports whether value was the adjusted point[0]
// temperature or the unadjusted precipitation.
func checkFixtureEffectivePoint(t *testing.T, value forecast.NumericValue, adjustedEffective, unadjustedEffective forecast.Point) (adjusted, unadjusted bool) {
	t.Helper()
	switch value.Variable {
	case forecast.VariableAirTemperature:
		// point[1]'s temperature (value 99) is deliberately unadjusted in the
		// fixture; only point[0]'s readings (15, 16) exercise the adjusted
		// geometry case here.
		if value.Value != 15 && value.Value != 16 {
			return false, false
		}
		if value.EffectivePoint != adjustedEffective {
			t.Errorf("temperature EffectivePoint = %v, want %v (adjusted)", value.EffectivePoint, adjustedEffective)
		}
		return true, false
	case forecast.VariableHourlyPrecipitation:
		if value.EffectivePoint != unadjustedEffective {
			t.Errorf("precipitation EffectivePoint = %v, want %v (unadjusted)", value.EffectivePoint, unadjustedEffective)
		}
		return false, true
	}
	return false, false
}

func TestNormalizeNumericValidConcatenatesMultiDaySeriesInOrder(t *testing.T) {
	values, _ := normalizeValidFixture(t)

	point0Series := pointZeroTemperatureSeries(values, forecast.Point{Longitude: -8.5, Latitude: 43.2})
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

// pointZeroTemperatureSeries returns point[0]'s temperature values at
// requested. Both point[0] (two days) and point[1] (one day, distinct value)
// report temperature, so the series is filtered by point[0]'s values.
func pointZeroTemperatureSeries(values []forecast.NumericValue, requested forecast.Point) []forecast.NumericValue {
	var series []forecast.NumericValue
	for _, value := range values {
		if value.Variable == forecast.VariableAirTemperature && value.RequestedPoint == requested && (value.Value == 15 || value.Value == 16) {
			series = append(series, value)
		}
	}
	return series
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
	_, _, _, err := NormalizeNumeric(validNumericBatch(t), []Point{{Longitude: -8.5, Latitude: 43.2}})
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

	_, _, _, err := NormalizeNumeric(batch, fixturePoints())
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
// instead of failing. The effective-forecast-point contract requires this
// provenance to be exact, never a silent default. The normalizer isolates this
// as a normalization_rejected absence for the one affected variable rather
// than failing the whole batch.
func TestNormalizeNumericRejectsShortCoordinates(t *testing.T) {
	batch := NumericBatch{FirstPointIndex: 0, PointCount: 1, RawResponse: rawFeatureWithCoordinates("[-8.5]")}

	values, _, absences, err := NormalizeNumeric(batch, []Point{{Longitude: -8.5, Latitude: 43.2}})
	if err != nil {
		t.Fatalf("NormalizeNumeric: %v", err)
	}
	if len(values) != 0 {
		t.Fatalf("expected no values for a one-element coordinates array, not a fabricated (0,0) latitude, got %+v", values)
	}
	assertSingleAbsence(t, absences, forecast.CauseNormalizationRejected, "invalid_geometry")
}

func TestNormalizeNumericRejectsEmptyCoordinates(t *testing.T) {
	batch := NumericBatch{FirstPointIndex: 0, PointCount: 1, RawResponse: rawFeatureWithCoordinates("[]")}

	values, _, absences, err := NormalizeNumeric(batch, []Point{{Longitude: -8.5, Latitude: 43.2}})
	if err != nil {
		t.Fatalf("NormalizeNumeric: %v", err)
	}
	if len(values) != 0 {
		t.Fatalf("expected no values for an empty coordinates array, not a fabricated (0,0) point, got %+v", values)
	}
	assertSingleAbsence(t, absences, forecast.CauseNormalizationRejected, "invalid_geometry")
}

func TestNormalizeNumericRejectsNullCoordinates(t *testing.T) {
	batch := NumericBatch{FirstPointIndex: 0, PointCount: 1, RawResponse: rawFeatureWithCoordinates("null")}

	values, _, absences, err := NormalizeNumeric(batch, []Point{{Longitude: -8.5, Latitude: 43.2}})
	if err != nil {
		t.Fatalf("NormalizeNumeric: %v", err)
	}
	if len(values) != 0 {
		t.Fatalf("expected no values for null coordinates, not a fabricated (0,0) point, got %+v", values)
	}
	assertSingleAbsence(t, absences, forecast.CauseNormalizationRejected, "invalid_geometry")
}

func TestNormalizeNumericRejectsUnrecognizedSourceField(t *testing.T) {
	raw := []byte(`{"type":"FeatureCollection","features":[{"type":"Feature","geometry":{"type":"Point","coordinates":[-8.5,43.2]},"properties":{"days":[{"variables":[{"name":"sea_water_salinity","geometry":{"type":"Point","coordinates":[-8.5,43.2]},"values":[{"timeInstant":"2026-09-20T00:00:00+00:00","modelRun":"2026-09-20T00:00:00+00:00","value":35}]}]}]}}]}`)
	batch := NumericBatch{FirstPointIndex: 0, PointCount: 1, RawResponse: raw}

	_, _, _, err := NormalizeNumeric(batch, []Point{{Longitude: -8.5, Latitude: 43.2}})
	if err == nil {
		t.Fatal("expected an error for a source field outside the eight approved WRF variables")
	}
}

// assertSingleAbsence fails the test unless absences contains exactly one
// entry with the given cause and detail.
func assertSingleAbsence(t *testing.T, absences []forecast.NumericAbsence, wantCause forecast.AbsenceCause, wantDetail string) forecast.NumericAbsence {
	t.Helper()

	if len(absences) != 1 {
		t.Fatalf("expected exactly one absence, got %+v", absences)
	}
	got := absences[0]
	if got.Cause != wantCause {
		t.Errorf("absence cause = %q, want %q", got.Cause, wantCause)
	}
	if got.Detail != wantDetail {
		t.Errorf("absence detail = %q, want %q", got.Detail, wantDetail)
	}
	return got
}

// A "null" value/model run is the documented MeteoSIX shape for "no data for
// this hour" (an hour within range that simply was not produced). It is
// classified as a source_absent absence for that one instant, not a
// fabricated 0 and not a whole-batch failure.
func TestNormalizeNumericIsolatesNullScalarValueAsSourceAbsent(t *testing.T) {
	raw := []byte(`{"type":"FeatureCollection","features":[{"type":"Feature","geometry":{"type":"Point","coordinates":[-8.5,43.2]},"properties":{"days":[{"variables":[{"name":"temperature","model":"WRF","grid":"1km","units":"degC","geometry":{"type":"Point","coordinates":[-8.5,43.2]},"values":[{"timeInstant":"2026-09-20T00:00:00+00:00","modelRun":null,"value":null},{"timeInstant":"2026-09-20T01:00:00+00:00","modelRun":"2026-09-20T00:00:00+00:00","value":15}]}]}]}}]}`)
	batch := NumericBatch{FirstPointIndex: 0, PointCount: 1, RawResponse: raw}

	values, _, absences, err := NormalizeNumeric(batch, []Point{{Longitude: -8.5, Latitude: 43.2}})
	if err != nil {
		t.Fatalf("NormalizeNumeric: %v", err)
	}
	if len(values) != 1 {
		t.Fatalf("expected the sibling valid instant to survive, got %+v", values)
	}
	absence := assertSingleAbsence(t, absences, forecast.CauseSourceAbsent, "")
	if absence.SourceField != "temperature" {
		t.Errorf("absence SourceField = %q, want temperature", absence.SourceField)
	}
	wantInstant := mustParseInstant(t, "2026-09-20T00:00:00Z")
	if !absence.ValidInstant.Equal(wantInstant) {
		t.Errorf("absence ValidInstant = %v, want %v", absence.ValidInstant, wantInstant)
	}
}

func TestNormalizeNumericIsolatesNullSkyStateValueAsSourceAbsent(t *testing.T) {
	raw := []byte(`{"type":"FeatureCollection","features":[{"type":"Feature","geometry":{"type":"Point","coordinates":[-8.5,43.2]},"properties":{"days":[{"variables":[{"name":"sky_state","model":"WRF","grid":"1km","geometry":{"type":"Point","coordinates":[-8.5,43.2]},"values":[{"timeInstant":"2026-09-20T00:00:00+00:00","modelRun":null,"value":null}]}]}]}}]}`)
	batch := NumericBatch{FirstPointIndex: 0, PointCount: 1, RawResponse: raw}

	_, skyConditions, absences, err := NormalizeNumeric(batch, []Point{{Longitude: -8.5, Latitude: 43.2}})
	if err != nil {
		t.Fatalf("NormalizeNumeric: %v", err)
	}
	if len(skyConditions) != 0 {
		t.Fatalf("expected no sky conditions, got %+v", skyConditions)
	}
	assertSingleAbsence(t, absences, forecast.CauseSourceAbsent, "")
}

func TestNormalizeNumericIsolatesNullWindValueAsSourceAbsent(t *testing.T) {
	raw := []byte(`{"type":"FeatureCollection","features":[{"type":"Feature","geometry":{"type":"Point","coordinates":[-8.5,43.2]},"properties":{"days":[{"variables":[{"name":"wind","model":"WRF","grid":"1km","moduleUnits":"kmh_deg","directionUnits":"kmh_deg","geometry":{"type":"Point","coordinates":[-8.5,43.2]},"values":[{"timeInstant":"2026-09-20T00:00:00+00:00","modelRun":null,"moduleValue":null,"directionValue":null}]}]}]}}]}`)
	batch := NumericBatch{FirstPointIndex: 0, PointCount: 1, RawResponse: raw}

	values, _, absences, err := NormalizeNumeric(batch, []Point{{Longitude: -8.5, Latitude: 43.2}})
	if err != nil {
		t.Fatalf("NormalizeNumeric: %v", err)
	}
	if len(values) != 0 {
		t.Fatalf("expected no wind values, got %+v", values)
	}
	assertSingleAbsence(t, absences, forecast.CauseSourceAbsent, "")
}

// The manual documents modelRun and the value field(s) as always null
// together for an absent hour (§4.7). This test locks in the deliberate,
// reviewed decision that a null modelRun alone is trusted as that signal:
// an (undocumented, provider-contract-violating) response that nulls
// modelRun but still carries a value is still classified source_absent for
// that instant, not silently normalized using the orphaned value. See
// absentInstant's doc comment for the trust boundary this rests on.
func TestNormalizeNumericTreatsNullModelRunAsSourceAbsentEvenWithAValue(t *testing.T) {
	raw := []byte(`{"type":"FeatureCollection","features":[{"type":"Feature","geometry":{"type":"Point","coordinates":[-8.5,43.2]},"properties":{"days":[{"variables":[{"name":"temperature","model":"WRF","grid":"1km","units":"degC","geometry":{"type":"Point","coordinates":[-8.5,43.2]},"values":[{"timeInstant":"2026-09-20T00:00:00+00:00","modelRun":null,"value":42}]}]}]}}]}`)
	batch := NumericBatch{FirstPointIndex: 0, PointCount: 1, RawResponse: raw}

	values, _, absences, err := NormalizeNumeric(batch, []Point{{Longitude: -8.5, Latitude: 43.2}})
	if err != nil {
		t.Fatalf("NormalizeNumeric: %v", err)
	}
	if len(values) != 0 {
		t.Fatalf("expected the orphaned value to be excluded, not normalized, got %+v", values)
	}
	assertSingleAbsence(t, absences, forecast.CauseSourceAbsent, "")
}

func TestNormalizeNumericTreatsNullModelRunAsSourceAbsentEvenWithWindValues(t *testing.T) {
	raw := []byte(`{"type":"FeatureCollection","features":[{"type":"Feature","geometry":{"type":"Point","coordinates":[-8.5,43.2]},"properties":{"days":[{"variables":[{"name":"wind","model":"WRF","grid":"1km","moduleUnits":"kmh_deg","directionUnits":"kmh_deg","geometry":{"type":"Point","coordinates":[-8.5,43.2]},"values":[{"timeInstant":"2026-09-20T00:00:00+00:00","modelRun":null,"moduleValue":36,"directionValue":180}]}]}]}}]}`)
	batch := NumericBatch{FirstPointIndex: 0, PointCount: 1, RawResponse: raw}

	values, _, absences, err := NormalizeNumeric(batch, []Point{{Longitude: -8.5, Latitude: 43.2}})
	if err != nil {
		t.Fatalf("NormalizeNumeric: %v", err)
	}
	if len(values) != 0 {
		t.Fatalf("expected the orphaned wind values to be excluded, not normalized, got %+v", values)
	}
	assertSingleAbsence(t, absences, forecast.CauseSourceAbsent, "")
}

// A whole variable with no data for the day omits both geometry and values
// (both null), per §4.7 of the MeteoSIX manual. The normalizer records one
// source_absent absence for the variable, without misreading the (also
// absent) geometry as a defect.
func TestNormalizeNumericIsolatesWholeVariableAbsenceAsSourceAbsent(t *testing.T) {
	raw := []byte(`{"type":"FeatureCollection","features":[{"type":"Feature","geometry":{"type":"Point","coordinates":[-8.5,43.2]},"properties":{"days":[{"variables":[{"name":"snow_level","geometry":null,"values":null},{"name":"temperature","model":"WRF","grid":"1km","units":"degC","geometry":{"type":"Point","coordinates":[-8.5,43.2]},"values":[{"timeInstant":"2026-09-20T00:00:00+00:00","modelRun":"2026-09-20T00:00:00+00:00","value":15}]}]}]}}]}`)
	batch := NumericBatch{FirstPointIndex: 0, PointCount: 1, RawResponse: raw}

	values, _, absences, err := NormalizeNumeric(batch, []Point{{Longitude: -8.5, Latitude: 43.2}})
	if err != nil {
		t.Fatalf("NormalizeNumeric: %v", err)
	}
	if len(values) != 1 {
		t.Fatalf("expected the sibling temperature value to survive, got %+v", values)
	}
	absence := assertSingleAbsence(t, absences, forecast.CauseSourceAbsent, "")
	if absence.SourceField != "snow_level" {
		t.Errorf("absence SourceField = %q, want snow_level", absence.SourceField)
	}
	if !absence.ValidInstant.IsZero() {
		t.Errorf("absence ValidInstant = %v, want zero (no instant known)", absence.ValidInstant)
	}
}

// A Feature-level exception is MeteoSIX's per-location error shape (§4.6.2):
// properties is null and a sibling exception object carries a short code.
// It affects the whole requested point; every other point in the batch is
// unaffected.
func TestNormalizeNumericIsolatesFeatureExceptionAsTargetError(t *testing.T) {
	raw := []byte(`{"type":"FeatureCollection","features":[` +
		`{"type":"Feature","geometry":null,"properties":null,"exception":{"code":"216","message":"O punto indicado cae fora dos limites"}},` +
		`{"type":"Feature","geometry":{"type":"Point","coordinates":[-8.6,43.3]},"properties":{"days":[{"variables":[{"name":"temperature","model":"WRF","grid":"1km","units":"degC","geometry":{"type":"Point","coordinates":[-8.6,43.3]},"values":[{"timeInstant":"2026-09-20T00:00:00+00:00","modelRun":"2026-09-20T00:00:00+00:00","value":15}]}]}]}}]}`)
	batch := NumericBatch{FirstPointIndex: 0, PointCount: 2, RawResponse: raw}
	points := []Point{{Longitude: -8.29504, Latitude: 43.47569}, {Longitude: -8.6, Latitude: 43.3}}

	values, _, absences, err := NormalizeNumeric(batch, points)
	if err != nil {
		t.Fatalf("NormalizeNumeric: %v", err)
	}
	if len(values) != 1 {
		t.Fatalf("expected the sibling point's value to survive, got %+v", values)
	}
	wantSurvivor := forecast.Point{Longitude: points[1].Longitude, Latitude: points[1].Latitude}
	if values[0].RequestedPoint != wantSurvivor {
		t.Fatalf("the surviving value must belong to the sibling point, got %+v, want %v", values[0].RequestedPoint, wantSurvivor)
	}
	absence := assertSingleAbsence(t, absences, forecast.CauseTargetError, "216")
	wantErroring := forecast.Point{Longitude: points[0].Longitude, Latitude: points[0].Latitude}
	if absence.RequestedPoint != wantErroring {
		t.Errorf("absence RequestedPoint = %v, want %v", absence.RequestedPoint, wantErroring)
	}
	if absence.SourceField != "" {
		t.Errorf("target_error absence SourceField = %q, want empty", absence.SourceField)
	}
	if strings.Contains(fmt.Sprintf("%+v", absences), "límites") || strings.Contains(fmt.Sprintf("%+v", absences), "limites") {
		t.Errorf("absence must not carry the provider's free-text message: %+v", absences)
	}
}

func TestNormalizeNumericRejectsNonFiniteScalarValue(t *testing.T) {
	raw := []byte(`{"type":"FeatureCollection","features":[{"type":"Feature","geometry":{"type":"Point","coordinates":[-8.5,43.2]},"properties":{"days":[{"variables":[{"name":"temperature","model":"WRF","grid":"1km","units":"degC","geometry":{"type":"Point","coordinates":[-8.5,43.2]},"values":[{"timeInstant":"2026-09-20T00:00:00+00:00","modelRun":"2026-09-20T00:00:00+00:00","value":1e400}]}]}]}}]}`)
	batch := NumericBatch{FirstPointIndex: 0, PointCount: 1, RawResponse: raw}

	values, _, absences, err := NormalizeNumeric(batch, []Point{{Longitude: -8.5, Latitude: 43.2}})
	if err != nil {
		t.Fatalf("NormalizeNumeric: %v", err)
	}
	if len(values) != 0 {
		t.Fatalf("expected no values for a non-finite number, got %+v", values)
	}
	assertSingleAbsence(t, absences, forecast.CauseNormalizationRejected, "non_finite_number")
}

func TestNormalizeNumericRejectsWrongTypeScalarValue(t *testing.T) {
	raw := []byte(`{"type":"FeatureCollection","features":[{"type":"Feature","geometry":{"type":"Point","coordinates":[-8.5,43.2]},"properties":{"days":[{"variables":[{"name":"temperature","model":"WRF","grid":"1km","units":"degC","geometry":{"type":"Point","coordinates":[-8.5,43.2]},"values":[{"timeInstant":"2026-09-20T00:00:00+00:00","modelRun":"2026-09-20T00:00:00+00:00","value":"warm"}]}]}]}}]}`)
	batch := NumericBatch{FirstPointIndex: 0, PointCount: 1, RawResponse: raw}

	values, _, absences, err := NormalizeNumeric(batch, []Point{{Longitude: -8.5, Latitude: 43.2}})
	if err != nil {
		t.Fatalf("NormalizeNumeric: %v", err)
	}
	if len(values) != 0 {
		t.Fatalf("expected no values for a wrong-type value, got %+v", values)
	}
	assertSingleAbsence(t, absences, forecast.CauseNormalizationRejected, "invalid_type")
}

func TestNormalizeNumericRejectsMalformedTimestamp(t *testing.T) {
	raw := []byte(`{"type":"FeatureCollection","features":[{"type":"Feature","geometry":{"type":"Point","coordinates":[-8.5,43.2]},"properties":{"days":[{"variables":[{"name":"temperature","model":"WRF","grid":"1km","units":"degC","geometry":{"type":"Point","coordinates":[-8.5,43.2]},"values":[{"timeInstant":"not-a-time","modelRun":"2026-09-20T00:00:00+00:00","value":15}]}]}]}}]}`)
	batch := NumericBatch{FirstPointIndex: 0, PointCount: 1, RawResponse: raw}

	values, _, absences, err := NormalizeNumeric(batch, []Point{{Longitude: -8.5, Latitude: 43.2}})
	if err != nil {
		t.Fatalf("NormalizeNumeric: %v", err)
	}
	if len(values) != 0 {
		t.Fatalf("expected no values for a malformed timestamp, got %+v", values)
	}
	assertSingleAbsence(t, absences, forecast.CauseNormalizationRejected, "invalid_timestamp")
}

func TestNormalizeNumericRejectsMismatchedModel(t *testing.T) {
	raw := []byte(`{"type":"FeatureCollection","features":[{"type":"Feature","geometry":{"type":"Point","coordinates":[-8.5,43.2]},"properties":{"days":[{"variables":[{"name":"temperature","model":"GFS","grid":"1km","units":"degC","geometry":{"type":"Point","coordinates":[-8.5,43.2]},"values":[{"timeInstant":"2026-09-20T00:00:00+00:00","modelRun":"2026-09-20T00:00:00+00:00","value":15}]}]}]}}]}`)
	batch := NumericBatch{FirstPointIndex: 0, PointCount: 1, RawResponse: raw}

	values, _, absences, err := NormalizeNumeric(batch, []Point{{Longitude: -8.5, Latitude: 43.2}})
	if err != nil {
		t.Fatalf("NormalizeNumeric: %v", err)
	}
	if len(values) != 0 {
		t.Fatalf("expected no values for a mismatched model, got %+v", values)
	}
	assertSingleAbsence(t, absences, forecast.CauseNormalizationRejected, "invalid_model_grid")
}

func TestNormalizeNumericRejectsMismatchedUnit(t *testing.T) {
	raw := []byte(`{"type":"FeatureCollection","features":[{"type":"Feature","geometry":{"type":"Point","coordinates":[-8.5,43.2]},"properties":{"days":[{"variables":[{"name":"temperature","model":"WRF","grid":"1km","units":"degF","geometry":{"type":"Point","coordinates":[-8.5,43.2]},"values":[{"timeInstant":"2026-09-20T00:00:00+00:00","modelRun":"2026-09-20T00:00:00+00:00","value":15}]}]}]}}]}`)
	batch := NumericBatch{FirstPointIndex: 0, PointCount: 1, RawResponse: raw}

	values, _, absences, err := NormalizeNumeric(batch, []Point{{Longitude: -8.5, Latitude: 43.2}})
	if err != nil {
		t.Fatalf("NormalizeNumeric: %v", err)
	}
	if len(values) != 0 {
		t.Fatalf("expected no values for a mismatched unit, got %+v", values)
	}
	assertSingleAbsence(t, absences, forecast.CauseNormalizationRejected, "invalid_unit")
}

// wind validates its own moduleUnits/directionUnits fields (distinct from
// the scalar units check above); this proves that branch independently
// instead of relying on the scalar case to stand in for it.
func TestNormalizeNumericRejectsMismatchedWindUnit(t *testing.T) {
	raw := []byte(`{"type":"FeatureCollection","features":[{"type":"Feature","geometry":{"type":"Point","coordinates":[-8.5,43.2]},"properties":{"days":[{"variables":[{"name":"wind","model":"WRF","grid":"1km","moduleUnits":"knots","directionUnits":"kmh_deg","geometry":{"type":"Point","coordinates":[-8.5,43.2]},"values":[{"timeInstant":"2026-09-20T00:00:00+00:00","modelRun":"2026-09-20T00:00:00+00:00","moduleValue":36,"directionValue":180}]}]}]}}]}`)
	batch := NumericBatch{FirstPointIndex: 0, PointCount: 1, RawResponse: raw}

	values, _, absences, err := NormalizeNumeric(batch, []Point{{Longitude: -8.5, Latitude: 43.2}})
	if err != nil {
		t.Fatalf("NormalizeNumeric: %v", err)
	}
	if len(values) != 0 {
		t.Fatalf("expected no values for a mismatched wind unit, got %+v", values)
	}
	assertSingleAbsence(t, absences, forecast.CauseNormalizationRejected, "invalid_unit")
}

// TestNormalizeNumericMixedFixturePreservesValidSiblings checks one response
// combining a whole-point provider error,
// a whole-variable absence, per-instant absences (scalar and wind) and a
// malformed-geometry rejection must still normalize every unaffected
// sibling value and sky condition, each tagged with the right cause.
func TestNormalizeNumericMixedFixturePreservesValidSiblings(t *testing.T) {
	raw, err := os.ReadFile("testdata/numeric-mixed.json")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	batch := NumericBatch{FirstPointIndex: 0, PointCount: 2, RawResponse: raw}
	points := []Point{{Longitude: -8.5, Latitude: 43.2}, {Longitude: -8.6, Latitude: 43.3}}

	values, skyConditions, absences, err := NormalizeNumeric(batch, points)
	if err != nil {
		t.Fatalf("NormalizeNumeric: %v", err)
	}

	wantVariables := map[forecast.CanonicalVariable]float64{
		forecast.VariableAirTemperature: 15,
		forecast.VariableWindSpeed:      10,
		forecast.VariableWindDirection:  180,
	}
	assertSurvivingValues(t, values, wantVariables)

	if len(skyConditions) != 1 || skyConditions[0].Code != "SUNNY" {
		t.Fatalf("expected exactly one surviving SUNNY sky condition, got %+v", skyConditions)
	}

	if len(absences) != 5 {
		t.Fatalf("expected 5 absences total, got %d: %+v", len(absences), absences)
	}
	assertAbsenceCauses(t, absences, map[forecast.AbsenceCause]int{
		forecast.CauseSourceAbsent:          3, // temperature hour, wind hour, snow_level whole-variable
		forecast.CauseNormalizationRejected: 1, // precipitation_amount malformed geometry
		forecast.CauseTargetError:           1, // point[1]'s provider exception
	})
}

// assertSurvivingValues checks values holds exactly one value per variable
// in want, with its wanted reading.
func assertSurvivingValues(t *testing.T, values []forecast.NumericValue, want map[forecast.CanonicalVariable]float64) {
	t.Helper()
	if len(values) != len(want) {
		t.Fatalf("expected %d surviving values, got %+v", len(want), values)
	}
	for _, value := range values {
		reading, ok := want[value.Variable]
		if !ok {
			t.Errorf("unexpected surviving variable %q", value.Variable)
			continue
		}
		if value.Value != reading {
			t.Errorf("%s = %v, want %v", value.Variable, value.Value, reading)
		}
	}
}

// assertAbsenceCauses checks absences counts per cause as want.
func assertAbsenceCauses(t *testing.T, absences []forecast.NumericAbsence, want map[forecast.AbsenceCause]int) {
	t.Helper()
	byCause := map[forecast.AbsenceCause]int{}
	for _, absence := range absences {
		byCause[absence.Cause]++
	}
	for cause, count := range want {
		if byCause[cause] != count {
			t.Errorf("absences with cause %q = %d, want %d", cause, byCause[cause], count)
		}
	}
}

func TestNormalizeNumericKeepsExtremeButFiniteValues(t *testing.T) {
	raw := []byte(`{"type":"FeatureCollection","features":[{"type":"Feature","geometry":{"type":"Point","coordinates":[-8.5,43.2]},"properties":{"days":[{"variables":[{"name":"temperature","model":"WRF","grid":"1km","units":"degC","geometry":{"type":"Point","coordinates":[-8.5,43.2]},"values":[{"timeInstant":"2026-09-20T00:00:00+00:00","modelRun":"2026-09-20T00:00:00+00:00","value":-60}]},{"name":"precipitation_amount","model":"WRF","grid":"1km","units":"lm2","geometry":{"type":"Point","coordinates":[-8.5,43.2]},"values":[{"timeInstant":"2026-09-20T00:00:00+00:00","modelRun":"2026-09-20T00:00:00+00:00","value":500}]}]}]}}]}`)
	batch := NumericBatch{FirstPointIndex: 0, PointCount: 1, RawResponse: raw}

	values, _, absences, err := NormalizeNumeric(batch, []Point{{Longitude: -8.5, Latitude: 43.2}})
	if err != nil {
		t.Fatalf("NormalizeNumeric: %v", err)
	}
	if len(absences) != 0 {
		t.Fatalf("expected no absences for extreme-but-finite values, got %+v", absences)
	}
	if len(values) != 2 {
		t.Fatalf("expected both extreme values to survive, got %+v", values)
	}
}

func TestNormalizeNumericAcceptsHourOnlyTimezoneOffsets(t *testing.T) {
	testCases := []struct {
		name             string
		timeInstant      string
		modelRun         string
		wantValidInstant time.Time
		wantModelRun     time.Time
	}{
		{
			name:             "positive hour-only offset",
			timeInstant:      "2026-12-19T01:00:00+01",
			modelRun:         "2026-12-18T13:00:00+01",
			wantValidInstant: time.Date(2026, 12, 19, 0, 0, 0, 0, time.UTC),
			wantModelRun:     time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC),
		},
		{
			name:             "negative hour-only offset",
			timeInstant:      "2026-12-19T00:00:00-02",
			modelRun:         "2026-12-18T22:00:00-02",
			wantValidInstant: time.Date(2026, 12, 19, 2, 0, 0, 0, time.UTC),
			wantModelRun:     time.Date(2026, 12, 19, 0, 0, 0, 0, time.UTC),
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			raw := []byte(fmt.Sprintf(
				`{"type":"FeatureCollection","features":[{"type":"Feature","geometry":{"type":"Point","coordinates":[-8.5,43.2]},"properties":{"days":[{"variables":[{"name":"temperature","model":"WRF","grid":"1km","units":"degC","geometry":{"type":"Point","coordinates":[-8.5,43.2]},"values":[{"timeInstant":%q,"modelRun":%q,"value":7.5}]},{"name":"sky_state","model":"WRF","grid":"1km","geometry":{"type":"Point","coordinates":[-8.5,43.2]},"values":[{"timeInstant":%q,"modelRun":%q,"value":"SUNNY"}]}]}]}}]}`,
				testCase.timeInstant, testCase.modelRun, testCase.timeInstant, testCase.modelRun,
			))
			batch := NumericBatch{FirstPointIndex: 0, PointCount: 1, RawResponse: raw}

			values, skyConditions, absences, err := NormalizeNumeric(batch, []Point{{Longitude: -8.5, Latitude: 43.2}})
			if err != nil {
				t.Fatalf("NormalizeNumeric: %v", err)
			}
			if len(absences) != 0 {
				t.Fatalf("expected no absences, got %+v", absences)
			}
			if len(values) != 1 || !values[0].ValidInstant.Equal(testCase.wantValidInstant) || !values[0].ModelRun.Equal(testCase.wantModelRun) {
				t.Fatalf("unexpected normalized values %+v (want valid=%s run=%s)", values, testCase.wantValidInstant, testCase.wantModelRun)
			}
			if len(skyConditions) != 1 || !skyConditions[0].ValidInstant.Equal(testCase.wantValidInstant) || !skyConditions[0].ModelRun.Equal(testCase.wantModelRun) {
				t.Fatalf("unexpected normalized skyConditions %+v (want valid=%s run=%s)", skyConditions, testCase.wantValidInstant, testCase.wantModelRun)
			}
		})
	}
}

func TestNormalizeNumericRejectsInvalidAndMissingOffsetTimestamps(t *testing.T) {
	testCases := []struct {
		name        string
		timeInstant string
		modelRun    string
	}{
		{name: "missing timezone offset in timeInstant", timeInstant: "2026-12-19T01:00:00", modelRun: "2026-12-18T12:00:00+00:00"},
		{name: "missing timezone offset in modelRun", timeInstant: "2026-12-19T01:00:00+01", modelRun: "2026-12-18T12:00:00"},
		{name: "out-of-range hour offset", timeInstant: "2026-12-19T01:00:00+25", modelRun: "2026-12-18T12:00:00+00:00"},
		{name: "incomplete timezone offset", timeInstant: "2026-12-19T01:00:00+01:", modelRun: "2026-12-18T12:00:00+00:00"},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			raw := []byte(fmt.Sprintf(
				`{"type":"FeatureCollection","features":[{"type":"Feature","geometry":{"type":"Point","coordinates":[-8.5,43.2]},"properties":{"days":[{"variables":[{"name":"temperature","model":"WRF","grid":"1km","units":"degC","geometry":{"type":"Point","coordinates":[-8.5,43.2]},"values":[{"timeInstant":%q,"modelRun":%q,"value":15}]}]}]}}]}`,
				testCase.timeInstant, testCase.modelRun,
			))
			batch := NumericBatch{FirstPointIndex: 0, PointCount: 1, RawResponse: raw}

			values, _, absences, err := NormalizeNumeric(batch, []Point{{Longitude: -8.5, Latitude: 43.2}})
			if err != nil {
				t.Fatalf("NormalizeNumeric: %v", err)
			}
			if len(values) != 0 {
				t.Fatalf("expected no values for invalid timestamp, got %+v", values)
			}
			assertSingleAbsence(t, absences, forecast.CauseNormalizationRejected, "invalid_timestamp")
		})
	}
}
