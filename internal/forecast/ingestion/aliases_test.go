package ingestion

import "github.com/DeJordev/saefora/internal/forecast"

type (
	TargetRevisionID   = forecast.TargetRevisionID
	TargetReference    = forecast.TargetReference
	Point              = forecast.Point
	Provenance         = forecast.Provenance
	NumericValue       = forecast.NumericValue
	SkyCondition       = forecast.SkyCondition
	NumericAbsence     = forecast.NumericAbsence
	SolarDay           = forecast.SolarDay
	SolarAbsence       = forecast.SolarAbsence
	CivilDate          = forecast.CivilDate
	NumericForecast    = forecast.NumericForecast
	IngestTargetResult = forecast.IngestTargetResult
	SolarIngestOutcome = forecast.SolarIngestOutcome
	AbsenceCause       = forecast.AbsenceCause
	Clock              = forecast.Clock
)

const (
	CauseSourceAbsent          = forecast.CauseSourceAbsent
	CauseTargetError           = forecast.CauseTargetError
	CauseNormalizationRejected = forecast.CauseNormalizationRejected
	CauseUnprocessed           = forecast.CauseUnprocessed
	VariableAirTemperature     = forecast.VariableAirTemperature
	UnitDegreesCelsius         = forecast.UnitDegreesCelsius
)
