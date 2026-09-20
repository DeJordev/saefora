// Package forecast holds source-independent forecast domain types. No
// MeteoSIX-specific detail may cross into this package.
package forecast

import "time"

// CanonicalVariable identifies a source-independent forecast variable.
type CanonicalVariable string

const (
	VariableAirTemperature      CanonicalVariable = "air_temperature"
	VariableHourlyPrecipitation CanonicalVariable = "hourly_precipitation"
	VariableWindSpeed           CanonicalVariable = "wind_speed"
	VariableWindDirection       CanonicalVariable = "wind_direction"
	VariableRelativeHumidity    CanonicalVariable = "relative_humidity"
	VariableCloudCover          CanonicalVariable = "cloud_cover"
	VariableSeaLevelPressure    CanonicalVariable = "sea_level_pressure"
	VariableSnowLevel           CanonicalVariable = "snow_level"
	VariableSkyCondition        CanonicalVariable = "sky_condition"
)

// Unit identifies a canonical unit. It is empty for a variable that carries
// no unit, such as VariableSkyCondition.
type Unit string

const (
	UnitDegreesCelsius  Unit = "degrees_celsius"
	UnitMillimetres     Unit = "millimetres"
	UnitMetresPerSecond Unit = "metres_per_second"
	UnitDegrees         Unit = "degrees"
	UnitPercent         Unit = "percent"
	UnitHectopascals    Unit = "hectopascals"
	UnitMetres          Unit = "metres"
)

// Point is a WGS 84 coordinate in longitude/latitude order.
type Point struct {
	Longitude float64
	Latitude  float64
}

// Provenance names the source field and source contract version a value or
// sky condition was normalized from.
type Provenance struct {
	SourceField   string
	SourceVersion string
}

// NumericValue is one normalized finite-number forecast value.
type NumericValue struct {
	Model          string
	Grid           string
	ModelRun       time.Time
	ValidInstant   time.Time
	Variable       CanonicalVariable
	Unit           Unit
	Value          float64
	RequestedPoint Point
	EffectivePoint Point
	Provenance     Provenance
}

// SkyCondition is one normalized categorical sky-state observation.
type SkyCondition struct {
	Model          string
	Grid           string
	ModelRun       time.Time
	ValidInstant   time.Time
	Code           string
	RequestedPoint Point
	EffectivePoint Point
	Provenance     Provenance
}
