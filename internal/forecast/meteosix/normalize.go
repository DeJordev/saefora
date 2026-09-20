package meteosix

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/DeJordev/saefora/internal/forecast"
)

const sourceContractVersion = "meteosix_v5"

// scalarMapping is the fixed canonical variable and unit for one MeteoSIX
// source field that is not wind or sky_state.
type scalarMapping struct {
	variable forecast.CanonicalVariable
	unit     forecast.Unit
}

var scalarMappings = map[string]scalarMapping{
	"temperature":               {forecast.VariableAirTemperature, forecast.UnitDegreesCelsius},
	"precipitation_amount":      {forecast.VariableHourlyPrecipitation, forecast.UnitMillimetres},
	"relative_humidity":         {forecast.VariableRelativeHumidity, forecast.UnitPercent},
	"cloud_area_fraction":       {forecast.VariableCloudCover, forecast.UnitPercent},
	"air_pressure_at_sea_level": {forecast.VariableSeaLevelPressure, forecast.UnitHectopascals},
	"snow_level":                {forecast.VariableSnowLevel, forecast.UnitMetres},
}

const (
	windSourceField     = "wind"
	skyStateSourceField = "sky_state"

	windToMetresPerSecond = 3.6

	wrfModel   = "WRF"
	wrf1KmGrid = "1km"
)

type numericFeatureCollection struct {
	Features []numericFeature `json:"features"`
}

type numericFeature struct {
	Properties numericProperties `json:"properties"`
}

type numericProperties struct {
	Days []numericDay `json:"days"`
}

type numericDay struct {
	Variables []numericVariable `json:"variables"`
}

type numericVariable struct {
	Name     string          `json:"name"`
	Geometry numericGeometry `json:"geometry"`
	Values   []numericValue  `json:"values"`
}

type numericGeometry struct {
	Coordinates []float64 `json:"coordinates"`
}

type numericValue struct {
	TimeInstant    string          `json:"timeInstant"`
	ModelRun       string          `json:"modelRun"`
	Value          json.RawMessage `json:"value"`
	ModuleValue    *float64        `json:"moduleValue"`
	DirectionValue *float64        `json:"directionValue"`
}

// NormalizeNumeric decodes one successful NumericBatch's raw response into
// canonical values and sky conditions. points must be the exact, ordered
// point slice the batch was requested with (batch.PointCount entries); the
// i-th response feature is associated with points[i].
//
// NormalizeNumeric is contracted only for a fully valid response: every
// requested feature, day, variable and value present and well-formed. Its
// behaviour on a missing feature, absent value or malformed element is
// undefined in FC-04 and is defined by FC-05.
func NormalizeNumeric(batch NumericBatch, points []Point) ([]forecast.NumericValue, []forecast.SkyCondition, error) {
	if len(points) != batch.PointCount {
		return nil, nil, fmt.Errorf("meteosix: normalize numeric: got %d points, batch reports %d", len(points), batch.PointCount)
	}

	var collection numericFeatureCollection
	if err := json.Unmarshal(batch.RawResponse, &collection); err != nil {
		return nil, nil, fmt.Errorf("meteosix: normalize numeric: decode response: %w", err)
	}
	if len(collection.Features) < len(points) {
		return nil, nil, fmt.Errorf("meteosix: normalize numeric: got %d features, expected at least %d", len(collection.Features), len(points))
	}

	var values []forecast.NumericValue
	var skyConditions []forecast.SkyCondition

	for i, point := range points {
		requestedPoint := forecast.Point{Longitude: point.Longitude, Latitude: point.Latitude}

		for _, day := range collection.Features[i].Properties.Days {
			for _, variable := range day.Variables {
				variableValues, variableSkyConditions, err := normalizeVariable(variable, requestedPoint)
				if err != nil {
					return nil, nil, err
				}
				values = append(values, variableValues...)
				skyConditions = append(skyConditions, variableSkyConditions...)
			}
		}
	}

	return values, skyConditions, nil
}

// normalizeVariable dispatches one day's variable object to its mapping and
// returns the NumericValue and/or SkyCondition entries it produces. On
// success, at most one of the two returned slices is non-empty.
func normalizeVariable(
	variable numericVariable,
	requestedPoint forecast.Point,
) ([]forecast.NumericValue, []forecast.SkyCondition, error) {
	if len(variable.Geometry.Coordinates) != 2 {
		return nil, nil, fmt.Errorf("meteosix: normalize numeric: %s geometry has %d coordinates, want 2", variable.Name, len(variable.Geometry.Coordinates))
	}
	effectivePoint := forecast.Point{
		Longitude: variable.Geometry.Coordinates[0],
		Latitude:  variable.Geometry.Coordinates[1],
	}

	switch variable.Name {
	case windSourceField:
		values, err := normalizeWindValues(variable.Values, requestedPoint, effectivePoint)
		return values, nil, err
	case skyStateSourceField:
		skyConditions, err := normalizeSkyStateValues(variable.Values, requestedPoint, effectivePoint)
		return nil, skyConditions, err
	default:
		mapping, ok := scalarMappings[variable.Name]
		if !ok {
			return nil, nil, fmt.Errorf("meteosix: normalize numeric: unrecognized source field %q", variable.Name)
		}
		values, err := normalizeScalarValues(variable.Name, mapping, variable.Values, requestedPoint, effectivePoint)
		return values, nil, err
	}
}

func normalizeScalarValues(
	sourceField string,
	mapping scalarMapping,
	rawValues []numericValue,
	requestedPoint, effectivePoint forecast.Point,
) ([]forecast.NumericValue, error) {
	results := make([]forecast.NumericValue, 0, len(rawValues))
	for _, raw := range rawValues {
		validInstant, modelRun, err := parseInstants(raw)
		if err != nil {
			return nil, err
		}

		var value *float64
		if err := json.Unmarshal(raw.Value, &value); err != nil {
			return nil, fmt.Errorf("meteosix: normalize numeric: decode %s value: %w", sourceField, err)
		}
		if value == nil {
			return nil, fmt.Errorf("meteosix: normalize numeric: %s value is absent", sourceField)
		}

		results = append(results, forecast.NumericValue{
			Model:          wrfModel,
			Grid:           wrf1KmGrid,
			ModelRun:       modelRun,
			ValidInstant:   validInstant,
			Variable:       mapping.variable,
			Unit:           mapping.unit,
			Value:          *value,
			RequestedPoint: requestedPoint,
			EffectivePoint: effectivePoint,
			Provenance:     newProvenance(sourceField),
		})
	}
	return results, nil
}

func normalizeWindValues(
	rawValues []numericValue,
	requestedPoint, effectivePoint forecast.Point,
) ([]forecast.NumericValue, error) {
	results := make([]forecast.NumericValue, 0, len(rawValues)*2)
	for _, raw := range rawValues {
		validInstant, modelRun, err := parseInstants(raw)
		if err != nil {
			return nil, err
		}
		if raw.ModuleValue == nil || raw.DirectionValue == nil {
			return nil, fmt.Errorf("meteosix: normalize numeric: wind value missing moduleValue or directionValue")
		}

		provenance := newProvenance(windSourceField)

		results = append(results,
			forecast.NumericValue{
				Model:          wrfModel,
				Grid:           wrf1KmGrid,
				ModelRun:       modelRun,
				ValidInstant:   validInstant,
				Variable:       forecast.VariableWindSpeed,
				Unit:           forecast.UnitMetresPerSecond,
				Value:          *raw.ModuleValue / windToMetresPerSecond,
				RequestedPoint: requestedPoint,
				EffectivePoint: effectivePoint,
				Provenance:     provenance,
			},
			forecast.NumericValue{
				Model:          wrfModel,
				Grid:           wrf1KmGrid,
				ModelRun:       modelRun,
				ValidInstant:   validInstant,
				Variable:       forecast.VariableWindDirection,
				Unit:           forecast.UnitDegrees,
				Value:          *raw.DirectionValue,
				RequestedPoint: requestedPoint,
				EffectivePoint: effectivePoint,
				Provenance:     provenance,
			},
		)
	}
	return results, nil
}

func normalizeSkyStateValues(
	rawValues []numericValue,
	requestedPoint, effectivePoint forecast.Point,
) ([]forecast.SkyCondition, error) {
	results := make([]forecast.SkyCondition, 0, len(rawValues))
	for _, raw := range rawValues {
		validInstant, modelRun, err := parseInstants(raw)
		if err != nil {
			return nil, err
		}

		var code *string
		if err := json.Unmarshal(raw.Value, &code); err != nil {
			return nil, fmt.Errorf("meteosix: normalize numeric: decode sky_state value: %w", err)
		}
		if code == nil {
			return nil, fmt.Errorf("meteosix: normalize numeric: sky_state value is absent")
		}

		results = append(results, forecast.SkyCondition{
			Model:          wrfModel,
			Grid:           wrf1KmGrid,
			ModelRun:       modelRun,
			ValidInstant:   validInstant,
			Code:           *code,
			RequestedPoint: requestedPoint,
			EffectivePoint: effectivePoint,
			Provenance:     newProvenance(skyStateSourceField),
		})
	}
	return results, nil
}

func newProvenance(sourceField string) forecast.Provenance {
	return forecast.Provenance{SourceField: sourceField, SourceVersion: sourceContractVersion}
}

func parseInstants(raw numericValue) (validInstant, modelRun time.Time, err error) {
	validInstant, err = time.Parse(time.RFC3339, raw.TimeInstant)
	if err != nil {
		return time.Time{}, time.Time{}, fmt.Errorf("meteosix: normalize numeric: parse timeInstant: %w", err)
	}
	modelRun, err = time.Parse(time.RFC3339, raw.ModelRun)
	if err != nil {
		return time.Time{}, time.Time{}, fmt.Errorf("meteosix: normalize numeric: parse modelRun: %w", err)
	}
	return validInstant.UTC(), modelRun.UTC(), nil
}
