// Package forecast holds source-independent forecast domain types. No
// MeteoSIX-specific detail may cross into this package.
package forecast

import "time"

// CanonicalVariable identifies a source-independent forecast variable. Sky
// condition has no CanonicalVariable constant: it is identified by the
// SkyCondition type itself rather than by tagging a NumericValue.
type CanonicalVariable string

const (
	// VariableAirTemperature is air temperature, in UnitDegreesCelsius.
	VariableAirTemperature CanonicalVariable = "air_temperature"
	// VariableHourlyPrecipitation is hourly precipitation, in UnitMillimetres.
	VariableHourlyPrecipitation CanonicalVariable = "hourly_precipitation"
	// VariableWindSpeed is wind speed, in UnitMetresPerSecond.
	VariableWindSpeed CanonicalVariable = "wind_speed"
	// VariableWindDirection is wind direction, in UnitDegrees.
	VariableWindDirection CanonicalVariable = "wind_direction"
	// VariableRelativeHumidity is relative humidity, in UnitPercent.
	VariableRelativeHumidity CanonicalVariable = "relative_humidity"
	// VariableCloudCover is cloud cover, in UnitPercent.
	VariableCloudCover CanonicalVariable = "cloud_cover"
	// VariableSeaLevelPressure is sea-level pressure, in UnitHectopascals.
	VariableSeaLevelPressure CanonicalVariable = "sea_level_pressure"
	// VariableSnowLevel is snow level, in UnitMetres.
	VariableSnowLevel CanonicalVariable = "snow_level"
)

// Unit identifies a canonical unit. It is empty for a variable that carries
// no unit, such as SkyCondition's code.
type Unit string

const (
	// UnitDegreesCelsius is degrees Celsius (°C).
	UnitDegreesCelsius Unit = "degrees_celsius"
	// UnitMillimetres is millimetres (mm).
	UnitMillimetres Unit = "millimetres"
	// UnitMetresPerSecond is metres per second (m/s).
	UnitMetresPerSecond Unit = "metres_per_second"
	// UnitDegrees is degrees of arc (°).
	UnitDegrees Unit = "degrees"
	// UnitPercent is percent (%).
	UnitPercent Unit = "percent"
	// UnitHectopascals is hectopascals (hPa).
	UnitHectopascals Unit = "hectopascals"
	// UnitMetres is metres (m).
	UnitMetres Unit = "metres"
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
