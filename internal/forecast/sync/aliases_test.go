package sync

import (
	"github.com/DeJordev/saefora/internal/forecast"
	"github.com/DeJordev/saefora/internal/forecast/ingestion"
	"github.com/DeJordev/saefora/internal/forecast/operations"
	"github.com/DeJordev/saefora/internal/forecast/targets"
)

type (
	TargetRegistry       = targets.TargetRegistry
	NumericProvider      = forecast.NumericProvider
	SolarProvider        = forecast.SolarProvider
	RawResponseStore     = ingestion.RawResponseStore
	ValueStore           = ingestion.ValueStore
	PassCoordinatorStore = forecast.PassCoordinatorStore
	TargetRevisionID     = forecast.TargetRevisionID
	TargetReference      = forecast.TargetReference
	Point                = forecast.Point
	NumericForecast      = forecast.NumericForecast
	NumericValue         = forecast.NumericValue
	NumericAbsence       = forecast.NumericAbsence
	Provenance           = forecast.Provenance
	RunID                = forecast.RunID
	PassID               = forecast.PassID
	IngestTargetResult   = forecast.IngestTargetResult
	SyncJobID            = operations.SyncJobID
	SyncJobSummary       = operations.SyncJobSummary
	OperationalStore     = operations.OperationalStore
	FailureCategory      = operations.FailureCategory
)

const (
	CauseTargetError       = forecast.CauseTargetError
	VariableAirTemperature = forecast.VariableAirTemperature
	UnitDegreesCelsius     = forecast.UnitDegreesCelsius
	FailureProvider        = operations.FailureProvider
	FailureRunIdentity     = operations.FailureRunIdentity
	SyncOutcomePartial     = operations.SyncOutcomePartial
	SyncOutcomeFailed      = operations.SyncOutcomeFailed
)
