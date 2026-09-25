package hiking

import "time"

// Category is a hiking-v1 condition classification.
type Category string

const (
	// CategoryFavorable means the condition satisfies the favourable range.
	CategoryFavorable Category = "favorable"
	// CategoryMixed means the condition falls in a mixed range.
	CategoryMixed Category = "mixed"
	// CategoryUnfavorable means the condition falls in an unfavourable range.
	CategoryUnfavorable Category = "unfavorable"
	// CategoryIncomplete means an absent required value could change the category.
	CategoryIncomplete Category = "incomplete"
)

// Indicator identifies one independently classified hiking condition.
type Indicator string

const (
	// IndicatorPrecipitation classifies hourly precipitation.
	IndicatorPrecipitation Indicator = "precipitation"
	// IndicatorWind classifies mean wind speed.
	IndicatorWind Indicator = "wind"
	// IndicatorTemperature classifies air temperature.
	IndicatorTemperature Indicator = "temperature"
	// IndicatorDaylight classifies the daylight interval.
	IndicatorDaylight Indicator = "daylight"
	// IndicatorSnowLevel identifies optional snow-level absences.
	IndicatorSnowLevel Indicator = "snow_level"
)

// ConditionAbsence identifies one expected value without a forecast.
// SolarDate is set instead of Instant for daylight.
type ConditionAbsence struct {
	Indicator  Indicator
	PointOrder int
	Instant    time.Time
	SolarDate  CivilDate
	Cause      AbsenceCause
}

// ConditionObservation is the known evidence selected for a condition.
// Value uses mm, rounded km/h, or °C according to Indicator; solar times
// apply only to daylight. WindDirection is set only on a wind limit.
type ConditionObservation struct {
	Indicator     Indicator
	Category      Category
	PointOrder    int
	Instant       time.Time
	Value         *float64
	Sunrise       *time.Time
	Sunset        *time.Time
	WindDirection *float64
}

// IndicatorResult is the category and known evidence for one condition.
// WorstKnown is nil when no required value was present.
type IndicatorResult struct {
	Indicator        Indicator
	Category         Category
	WorstKnown       *Category
	WorstObservation *ConditionObservation
	Absences         []ConditionAbsence
}

// EmptyReason explains a result with no candidate window.
type EmptyReason string

const (
	// EmptyNoHorizon means the forecast has no instant at or after the
	// first candidate start.
	EmptyNoHorizon EmptyReason = "no_horizon"
	// EmptyHorizonShorterThanDuration means the horizon ends before the
	// first candidate window would.
	EmptyHorizonShorterThanDuration EmptyReason = "horizon_shorter_than_duration"
)

// PointResult describes one evaluation point in caller order.
type PointResult struct {
	Order           int // 0-based caller position
	Reference       PointReference
	Altitude        *float64
	EffectivePoints []EffectivePoint
}

// WarningCode identifies an informational finding that does not change a category.
type WarningCode string

const (
	// WarningSnowLevelNearPoint reports snow level near a point's altitude.
	WarningSnowLevelNearPoint WarningCode = "snow_level_near_point"
	// WarningStaleRun reports a model run older than the policy threshold.
	WarningStaleRun WarningCode = "stale_run"
)

// SnowReading is a known snow level at one point and UTC instant.
type SnowReading struct {
	PointOrder int
	Instant    time.Time
	Level      float64
}

// WindowWarning identifies the first qualifying point and instant and the
// lowest qualifying snow level in the window.
type WindowWarning struct {
	Code        WarningCode
	PointOrder  int
	Instant     time.Time
	LowestLevel float64
}

// ResultWarning reports a run-level finding and its age.
type ResultWarning struct {
	Code WarningCode
	Age  time.Duration
}

// Window is one candidate window [Start, End] on whole UTC hours.
// Indicators always holds precipitation, wind, temperature and daylight, in
// that order.
// LimitingCondition is set exactly when Category is mixed or unfavorable.
type Window struct {
	Start             time.Time
	End               time.Time
	Category          Category
	Indicators        []IndicatorResult
	LimitingCondition *ConditionObservation
	SnowAbsences      []ConditionAbsence
	SnowReadings      []SnowReading
	Warnings          []WindowWarning
}

// Result is the evaluation of every candidate window in the horizon.
// Windows is non-nil and empty exactly when EmptyReason is set.
type Result struct {
	PolicyVersion string
	Model         string
	Grid          string
	ModelRun      time.Time
	RunAge        time.Duration
	Warnings      []ResultWarning
	Points        []PointResult
	Windows       []Window
	EmptyReason   EmptyReason
}
