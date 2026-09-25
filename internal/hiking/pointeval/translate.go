package pointeval

import (
	"github.com/DeJordev/saefora/internal/forecast"
	"github.com/DeJordev/saefora/internal/forecast/pointquery"
	"github.com/DeJordev/saefora/internal/hiking"
)

func translate(result pointquery.Result, request hiking.PointRequest) hiking.Forecast {
	point := hiking.PointForecast{Reference: hiking.PointReference{Source: hiking.SourceCoordinate,
		Coordinate: hiking.Coordinate{Latitude: result.Center.Latitude, Longitude: result.Center.Longitude}}, Altitude: request.Altitude}
	for _, value := range result.Values {
		variable, ok := numericVariable(value.Variable)
		if !ok {
			continue
		}
		point.Values = append(point.Values, hiking.Value{Variable: variable, Instant: value.ValidInstant, Value: value.Value})
		effective := hiking.EffectivePoint{Variable: variable, Coordinate: hiking.Coordinate{Latitude: value.EffectivePoint.Latitude, Longitude: value.EffectivePoint.Longitude}}
		if !hasEffectivePoint(point.EffectivePoints, effective) {
			point.EffectivePoints = append(point.EffectivePoints, effective)
		}
	}
	for _, absence := range result.Absences {
		point.Absences = append(point.Absences, numericAbsences(absence)...)
	}
	for _, day := range result.SolarDays {
		point.SolarDays = append(point.SolarDays, hiking.SolarDay{Date: hiking.CivilDate{Year: day.Date.Year, Month: day.Date.Month, Day: day.Date.Day}, Sunrise: day.Sunrise, Sunset: day.Sunset})
	}
	for _, absence := range result.SolarAbsences {
		translated := hiking.SolarAbsence{Scope: hiking.SolarScopeDay, Date: hiking.CivilDate{Year: absence.Date.Year, Month: absence.Date.Month, Day: absence.Date.Day}, Cause: hiking.AbsenceCause(absence.Cause)}
		if absence.Date == (forecast.CivilDate{}) {
			translated.Scope = hiking.SolarScopeAll
		}
		point.SolarAbsences = append(point.SolarAbsences, translated)
	}
	return hiking.Forecast{Model: result.Model, Grid: result.Grid, ModelRun: result.ModelRun, Points: []hiking.PointForecast{point}}
}

func numericVariable(variable forecast.CanonicalVariable) (hiking.Variable, bool) {
	switch variable {
	case forecast.VariableAirTemperature:
		return hiking.VariableTemperature, true
	case forecast.VariableHourlyPrecipitation:
		return hiking.VariablePrecipitation, true
	case forecast.VariableWindSpeed:
		return hiking.VariableWindSpeed, true
	case forecast.VariableWindDirection:
		return hiking.VariableWindDirection, true
	case forecast.VariableSnowLevel:
		return hiking.VariableSnowLevel, true
	default:
		return "", false
	}
}

func sourceVariables(field string) []hiking.Variable {
	switch field {
	case "temperature":
		return []hiking.Variable{hiking.VariableTemperature}
	case "precipitation_amount":
		return []hiking.Variable{hiking.VariablePrecipitation}
	case "wind":
		return []hiking.Variable{hiking.VariableWindSpeed, hiking.VariableWindDirection}
	case "snow_level":
		return []hiking.Variable{hiking.VariableSnowLevel}
	default:
		return nil
	}
}

func numericAbsences(absence forecast.NumericAbsence) []hiking.Absence {
	if absence.SourceField == "" && absence.Cause == forecast.CauseTargetError {
		return []hiking.Absence{{Scope: hiking.ScopePoint, Cause: hiking.AbsenceCause(absence.Cause)}}
	}
	variables := sourceVariables(absence.SourceField)
	scope := hiking.ScopeInstant
	if absence.ValidInstant.IsZero() {
		scope = hiking.ScopeVariable
	}
	result := make([]hiking.Absence, 0, len(variables))
	for _, variable := range variables {
		result = append(result, hiking.Absence{Scope: scope, Variable: variable, Instant: absence.ValidInstant, Cause: hiking.AbsenceCause(absence.Cause)})
	}
	return result
}

func hasEffectivePoint(points []hiking.EffectivePoint, candidate hiking.EffectivePoint) bool {
	for _, point := range points {
		if point == candidate {
			return true
		}
	}
	return false
}
