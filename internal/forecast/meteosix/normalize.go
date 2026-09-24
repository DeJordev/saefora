package meteosix

import (
	"encoding/json"
	"fmt"
	"math"
	"slices"

	"github.com/DeJordev/saefora/internal/forecast"
)

const sourceContractVersion = "meteosix_v5"

// scalarMapping is the fixed canonical variable, unit and accepted provider
// unit labels for one MeteoSIX source field that is not wind or sky_state.
type scalarMapping struct {
	variable      forecast.CanonicalVariable
	unit          forecast.Unit
	providerUnits []string
}

var scalarMappings = map[string]scalarMapping{
	// The live service serves "degc"; the manual's variable table says "degC".
	"temperature":               {forecast.VariableAirTemperature, forecast.UnitDegreesCelsius, []string{"degc", "degC"}},
	"precipitation_amount":      {forecast.VariableHourlyPrecipitation, forecast.UnitMillimetres, []string{"lm2"}},
	"relative_humidity":         {forecast.VariableRelativeHumidity, forecast.UnitPercent, []string{"perc"}},
	"cloud_area_fraction":       {forecast.VariableCloudCover, forecast.UnitPercent, []string{"perc"}},
	"air_pressure_at_sea_level": {forecast.VariableSeaLevelPressure, forecast.UnitHectopascals, []string{"hpa"}},
	"snow_level":                {forecast.VariableSnowLevel, forecast.UnitMetres, []string{"m"}},
}

// Accepted wind unit labels. The live service serves "kmh" and "deg"; the
// manual's variable table labels both fields "kmh_deg". The module is
// converted from km/h either way.
var (
	windModuleUnits    = []string{"kmh", "kmh_deg"}
	windDirectionUnits = []string{"deg", "kmh_deg"}
)

const (
	windSourceField     = "wind"
	skyStateSourceField = "sky_state"

	windToMetresPerSecond = 3.6

	wrfModel   = "WRF"
	wrf1KmGrid = "1km"

	// Safe diagnostic codes for forecast.CauseNormalizationRejected. Never a
	// provider value, coordinate or free-text message.
	detailInvalidType      = "invalid_type"
	detailInvalidTimestamp = "invalid_timestamp"
	detailNonFiniteNumber  = "non_finite_number"
	detailInvalidGeometry  = "invalid_geometry"
	detailInvalidUnit      = "invalid_unit"
	detailInvalidModelGrid = "invalid_model_grid"
)

type numericFeatureCollection struct {
	Features []numericFeature `json:"features"`
}

type numericFeature struct {
	Properties numericProperties  `json:"properties"`
	Exception  *providerException `json:"exception"`
}

// providerException is MeteoSIX's per-location error shape (manual §4.6.2):
// present only when the whole requested point could not be served. Only
// Code is ever surfaced; Message is provider free text and is never
// propagated past this package.
type providerException struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type numericProperties struct {
	Days []numericDay `json:"days"`
}

type numericDay struct {
	Variables []numericVariable `json:"variables"`
}

type numericVariable struct {
	Name           string           `json:"name"`
	Model          *string          `json:"model"`
	Grid           *string          `json:"grid"`
	Units          *string          `json:"units"`
	ModuleUnits    *string          `json:"moduleUnits"`
	DirectionUnits *string          `json:"directionUnits"`
	Geometry       *numericGeometry `json:"geometry"`
	Values         []numericValue   `json:"values"`
}

// numericGeometry keeps Coordinates as raw bytes rather than []float64:
// unmarshaling a single malformed coordinate anywhere in a multi-point,
// multi-day response would otherwise fail NormalizeNumeric's one top-level
// json.Unmarshal, aborting the whole batch instead of isolating the one
// affected variable.
type numericGeometry struct {
	Coordinates json.RawMessage `json:"coordinates"`
}

// numericValue keeps every value field as raw bytes for the same reason:
// a per-instant decode is deferred so one malformed value cannot fail the
// top-level decode and take down unrelated instants, variables or points.
type numericValue struct {
	TimeInstant    string          `json:"timeInstant"`
	ModelRun       *string         `json:"modelRun"`
	Value          json.RawMessage `json:"value"`
	ModuleValue    json.RawMessage `json:"moduleValue"`
	DirectionValue json.RawMessage `json:"directionValue"`
}

// NormalizeNumeric decodes one successful NumericBatch's raw response into
// canonical values, sky conditions and absences. points must be the exact,
// ordered point slice the batch was requested with (batch.PointCount
// entries); the i-th response feature is associated with points[i].
//
// A malformed element or a documented provider absence/error excludes only
// its own element or block and is reported as a forecast.NumericAbsence;
// every unaffected sibling value and sky condition still normalizes.
// error is reserved for structural conditions that make the whole batch
// unusable: a point-count mismatch, fewer response features than points, or
// a source field name outside the eight approved WRF variables.
func NormalizeNumeric(batch NumericBatch, points []Point) ([]forecast.NumericValue, []forecast.SkyCondition, []forecast.NumericAbsence, error) {
	if len(points) != batch.PointCount {
		return nil, nil, nil, fmt.Errorf("meteosix: normalize numeric: got %d points, batch reports %d", len(points), batch.PointCount)
	}

	var collection numericFeatureCollection
	if err := json.Unmarshal(batch.RawResponse, &collection); err != nil {
		return nil, nil, nil, fmt.Errorf("meteosix: normalize numeric: decode response: %w", err)
	}
	if len(collection.Features) < len(points) {
		return nil, nil, nil, fmt.Errorf("meteosix: normalize numeric: got %d features, expected at least %d", len(collection.Features), len(points))
	}

	var values []forecast.NumericValue
	var skyConditions []forecast.SkyCondition
	var absences []forecast.NumericAbsence

	for i, point := range points {
		requestedPoint := forecast.Point{Longitude: point.Longitude, Latitude: point.Latitude}
		featureValues, featureSkyConditions, featureAbsences, err := normalizeFeature(collection.Features[i], requestedPoint)
		if err != nil {
			return nil, nil, nil, err
		}
		values = append(values, featureValues...)
		skyConditions = append(skyConditions, featureSkyConditions...)
		absences = append(absences, featureAbsences...)
	}

	return values, skyConditions, absences, nil
}

// normalizeFeature normalizes every day's variables for one requested
// point, or records the whole point as a target error when the provider
// returned an exception for it.
func normalizeFeature(feature numericFeature, requestedPoint forecast.Point) ([]forecast.NumericValue, []forecast.SkyCondition, []forecast.NumericAbsence, error) {
	if feature.Exception != nil {
		return nil, nil, []forecast.NumericAbsence{{
			Cause:          forecast.CauseTargetError,
			RequestedPoint: requestedPoint,
			Detail:         feature.Exception.Code,
		}}, nil
	}

	var values []forecast.NumericValue
	var skyConditions []forecast.SkyCondition
	var absences []forecast.NumericAbsence
	for _, day := range feature.Properties.Days {
		for _, variable := range day.Variables {
			variableValues, variableSkyConditions, variableAbsences, err := normalizeVariable(variable, requestedPoint)
			if err != nil {
				return nil, nil, nil, err
			}
			values = append(values, variableValues...)
			skyConditions = append(skyConditions, variableSkyConditions...)
			absences = append(absences, variableAbsences...)
		}
	}
	return values, skyConditions, absences, nil
}

// normalizeVariable dispatches one day's variable object to its mapping and
// returns the NumericValue/SkyCondition entries it produces plus any
// absence recorded for it. On success, at most one of the two value slices
// is non-empty. error is returned only for a source field outside the eight
// approved WRF variables, which remains a structural, whole-batch defect.
func normalizeVariable(
	variable numericVariable,
	requestedPoint forecast.Point,
) ([]forecast.NumericValue, []forecast.SkyCondition, []forecast.NumericAbsence, error) {
	if len(variable.Values) == 0 {
		// The manual documents this shape (both geometry and values null)
		// as "no data for this variable on this day", not a defect: do not
		// evaluate geometry/model/grid/units for it.
		return nil, nil, []forecast.NumericAbsence{{
			Cause:          forecast.CauseSourceAbsent,
			SourceField:    variable.Name,
			RequestedPoint: requestedPoint,
		}}, nil
	}

	effectivePoint, ok := decodeEffectivePoint(variable.Geometry)
	if !ok {
		return nil, nil, rejectedVariable(variable.Name, requestedPoint, detailInvalidGeometry), nil
	}
	if mismatched(variable.Model, wrfModel) || mismatched(variable.Grid, wrf1KmGrid) {
		return nil, nil, rejectedVariable(variable.Name, requestedPoint, detailInvalidModelGrid), nil
	}

	switch variable.Name {
	case windSourceField:
		values, absences := normalizeWindVariable(variable, requestedPoint, effectivePoint)
		return values, nil, absences, nil
	case skyStateSourceField:
		skyConditions, absences := normalizeSkyStateValues(variable.Values, requestedPoint, effectivePoint)
		return nil, skyConditions, absences, nil
	default:
		values, absences, err := normalizeScalarVariable(variable, requestedPoint, effectivePoint)
		return values, nil, absences, err
	}
}

// normalizeWindVariable rejects the whole variable when either wind unit is
// not the served one, and otherwise normalizes its values.
func normalizeWindVariable(variable numericVariable, requestedPoint, effectivePoint forecast.Point) ([]forecast.NumericValue, []forecast.NumericAbsence) {
	if unaccepted(variable.ModuleUnits, windModuleUnits) || unaccepted(variable.DirectionUnits, windDirectionUnits) {
		return nil, rejectedVariable(variable.Name, requestedPoint, detailInvalidUnit)
	}
	return normalizeWindValues(variable.Values, requestedPoint, effectivePoint)
}

// normalizeScalarVariable maps one of the approved scalar source fields,
// rejecting the whole variable when its unit is not an accepted one. error
// reports a source field outside the approved variables.
func normalizeScalarVariable(variable numericVariable, requestedPoint, effectivePoint forecast.Point) ([]forecast.NumericValue, []forecast.NumericAbsence, error) {
	mapping, ok := scalarMappings[variable.Name]
	if !ok {
		return nil, nil, fmt.Errorf("meteosix: normalize numeric: unrecognized source field %q", variable.Name)
	}
	if unaccepted(variable.Units, mapping.providerUnits) {
		return nil, rejectedVariable(variable.Name, requestedPoint, detailInvalidUnit), nil
	}
	values, absences := normalizeScalarValues(variable.Name, mapping, variable.Values, requestedPoint, effectivePoint)
	return values, absences, nil
}

// decodeEffectivePoint decodes a variable's geometry.coordinates into a
// Point. ok is false when the geometry is missing, malformed (not exactly
// two coordinates) or non-finite.
func decodeEffectivePoint(geometry *numericGeometry) (point forecast.Point, ok bool) {
	if geometry == nil {
		return forecast.Point{}, false
	}
	var coordinates []float64
	if err := json.Unmarshal(geometry.Coordinates, &coordinates); err != nil || len(coordinates) != 2 {
		return forecast.Point{}, false
	}
	longitude, latitude := coordinates[0], coordinates[1]
	if math.IsNaN(longitude) || math.IsInf(longitude, 0) || math.IsNaN(latitude) || math.IsInf(latitude, 0) {
		return forecast.Point{}, false
	}
	return forecast.Point{Longitude: longitude, Latitude: latitude}, true
}

// mismatched reports whether value is present and differs from want.
func mismatched(value *string, want string) bool {
	return value != nil && *value != want
}

// unaccepted reports whether value is present and not one of the accepted
// labels. Comparison is exact, so a case variant outside the set is rejected.
func unaccepted(value *string, accepted []string) bool {
	return value != nil && !slices.Contains(accepted, *value)
}

// rejectedVariable builds the single normalization_rejected absence that
// invalidates every instant of one variable-day block.
func rejectedVariable(sourceField string, requestedPoint forecast.Point, detail string) []forecast.NumericAbsence {
	return []forecast.NumericAbsence{{
		Cause:          forecast.CauseNormalizationRejected,
		SourceField:    sourceField,
		RequestedPoint: requestedPoint,
		Detail:         detail,
	}}
}
