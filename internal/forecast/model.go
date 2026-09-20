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

// AbsenceCause classifies why an expected value, sky condition or whole
// target is missing. A cause is recorded instead of a fabricated zero,
// bad-weather value or unqualified null.
type AbsenceCause string

const (
	// CauseSourceAbsent is the source returning no value for an expected
	// element.
	CauseSourceAbsent AbsenceCause = "source_absent"
	// CauseTargetError is the source reporting a localized coordinate error.
	CauseTargetError AbsenceCause = "target_error"
	// CauseNormalizationRejected is an element that violated the provider
	// contract (bad type, timestamp, unit, non-finite number, geometry or
	// model/grid).
	CauseNormalizationRejected AbsenceCause = "normalization_rejected"
	// CauseUnprocessed is an attempt that produced no usable result before
	// normalization. No producer in this package returns it yet; it is
	// reserved for the future ingestion/job layer that can observe an
	// attempt failing before a response exists.
	CauseUnprocessed AbsenceCause = "unprocessed"
)

// NumericAbsence is one explicit, known-cause gap left in place of a
// NumericValue or SkyCondition. SourceField is empty only for
// CauseTargetError, which affects the whole requested point rather than one
// variable. ValidInstant is the zero time.Time when the absence is not
// attributable to a single instant (CauseTargetError, or a whole
// variable-day absence). Detail is a short, safe diagnostic code, never
// provider free text beyond the source's own short exception code.
type NumericAbsence struct {
	Cause          AbsenceCause
	SourceField    string
	RequestedPoint Point
	ValidInstant   time.Time
	Detail         string
}

// CivilDate is a calendar day with no time-of-day or zone. It identifies the
// day solar events belong to, kept distinct from the UTC instant of an event
// within that day so a civil day is never confused with a precise moment.
type CivilDate struct {
	Year  int
	Month time.Month
	Day   int
}

// SolarDay is one normalized day of solar information for a point. Solar
// information is not a model variable: unlike NumericValue, it has no Model,
// Grid or ModelRun (ADR 0033). It also has no separate effective point: the
// source always returns solar values for the exact requested point.
type SolarDay struct {
	Point      Point
	Date       CivilDate
	Sunrise    time.Time // UTC
	SolarNoon  time.Time // UTC
	Sunset     time.Time // UTC
	Duration   time.Duration
	Provenance Provenance
}

// SolarAbsence is one explicit, known-cause gap left in place of a SolarDay.
// Date is the zero CivilDate for CauseTargetError, which affects every day
// requested for the point rather than one day.
type SolarAbsence struct {
	Cause  AbsenceCause
	Point  Point
	Date   CivilDate
	Detail string
}
