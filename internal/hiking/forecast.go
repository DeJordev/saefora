package hiking

import "time"

// Variable is a forecast variable the hiking evaluation reads.
type Variable string

const (
	// CauseMissing means an expected value has no value or explained absence.
	CauseMissing AbsenceCause = "missing"
	// VariableTemperature is the air temperature in °C.
	VariableTemperature Variable = "air_temperature"
	// VariablePrecipitation is the precipitation in mm over the hour ending
	// at the value's instant.
	VariablePrecipitation Variable = "hourly_precipitation"
	// VariableWindSpeed is the wind speed in m/s, as the source supplies it.
	VariableWindSpeed Variable = "wind_speed"
	// VariableWindDirection is the wind direction in degrees.
	VariableWindDirection Variable = "wind_direction"
	// VariableSnowLevel is the snow level in metres.
	VariableSnowLevel Variable = "snow_level"
)

// AbsenceCause is why an expected value is absent.
type AbsenceCause string

const (
	// CauseSourceAbsent means the source returned no value for an expected
	// element.
	CauseSourceAbsent AbsenceCause = "source_absent"
	// CauseTargetError means the source reported a localized coordinate
	// error.
	CauseTargetError AbsenceCause = "target_error"
	// CauseNormalizationRejected means the element violated the provider
	// contract and normalization rejected it.
	CauseNormalizationRejected AbsenceCause = "normalization_rejected"
	// CauseUnprocessed means an attempt failed before the element could be
	// normalized.
	CauseUnprocessed AbsenceCause = "unprocessed"
	// CauseAttemptFailed means the point was in the snapshot of at least one
	// pass for the run, but no recorded attempt succeeded.
	CauseAttemptFailed AbsenceCause = "attempt_failed"
	// CauseNotAttempted means no pass for the run snapshotted the point.
	CauseNotAttempted AbsenceCause = "not_attempted"
)

// AbsenceScope states which expected values an absence covers.
type AbsenceScope string

const (
	// ScopeInstant covers the absence's Variable at its Instant.
	ScopeInstant AbsenceScope = "instant"
	// ScopeVariable covers the absence's Variable at every instant.
	ScopeVariable AbsenceScope = "variable"
	// ScopePoint covers every variable of the point at every instant.
	ScopePoint AbsenceScope = "point"
)

// Value is one numeric forecast value for a point.
type Value struct {
	Variable Variable
	Instant  time.Time // UTC
	Value    float64
}

// Absence is one explained gap in a point's forecast. Variable is empty and
// Instant zero exactly when Scope says they do not apply.
type Absence struct {
	Scope    AbsenceScope
	Variable Variable
	Instant  time.Time
	Cause    AbsenceCause
}

// CivilDate is a calendar day with no time of day or zone.
type CivilDate struct {
	Year  int
	Month time.Month
	Day   int
}

// SolarDay is the sunrise and sunset of one point on one UTC date.
type SolarDay struct {
	Date    CivilDate
	Sunrise time.Time // UTC
	Sunset  time.Time // UTC
}

// SolarAbsenceScope states which solar days an absence covers.
type SolarAbsenceScope string

const (
	// SolarScopeDay covers the absence's Date only.
	SolarScopeDay SolarAbsenceScope = "day"
	// SolarScopeAll covers every requested day.
	SolarScopeAll SolarAbsenceScope = "all"
)

// SolarAbsence is one explained gap in a point's solar information. Date is
// zero exactly when Scope is SolarScopeAll.
type SolarAbsence struct {
	Scope SolarAbsenceScope
	Date  CivilDate
	Cause AbsenceCause
}

// EffectivePoint is the coordinate the source used for one variable.
type EffectivePoint struct {
	Variable   Variable
	Coordinate Coordinate
}

// PointReference identifies an evaluation point without its input
// coordinate: a target revision and its registered point, or the
// normalized cell centre of an ad-hoc query.
type PointReference struct {
	Source         PointSource
	TargetRevision TargetRevisionID // SourceTargetRevision only
	Coordinate     Coordinate       // registered point, or cell centre
}

// PointForecast is everything one run supplies for one evaluation point.
type PointForecast struct {
	Reference       PointReference
	Altitude        *float64
	EffectivePoints []EffectivePoint
	Values          []Value
	Absences        []Absence
	SolarDays       []SolarDay
	SolarAbsences   []SolarAbsence
}

// Forecast is one run of one model and grid for every evaluation point, in
// caller order. It is built from a validated Request.
type Forecast struct {
	Model    string
	Grid     string
	ModelRun time.Time
	Points   []PointForecast
}
