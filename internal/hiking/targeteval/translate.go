package targeteval

import (
	"fmt"

	"github.com/DeJordev/saefora/internal/forecast"
	"github.com/DeJordev/saefora/internal/forecast/reads"
	"github.com/DeJordev/saefora/internal/hiking"
)

func translate(snapshot reads.Snapshot, request hiking.Request) (hiking.Forecast, error) {
	seriesByID, err := validatedSeriesByID(snapshot, request)
	if err != nil {
		return hiking.Forecast{}, err
	}
	input := hiking.Forecast{Model: snapshot.Model, Grid: snapshot.Grid, ModelRun: snapshot.ModelRun,
		Points: make([]hiking.PointForecast, len(request.Points))}
	for i, point := range request.Points {
		input.Points[i] = translateSeries(seriesByID[point.TargetRevision], point)
	}
	return input, nil
}

// validatedSeriesByID requires exactly one consistent series per distinct
// requested target revision; points sharing a target reuse that series.
func validatedSeriesByID(snapshot reads.Snapshot, request hiking.Request) (map[hiking.TargetRevisionID]reads.Series, error) {
	requested := make(map[hiking.TargetRevisionID]struct{}, len(request.Points))
	for _, point := range request.Points {
		requested[point.TargetRevision] = struct{}{}
	}
	if !validSnapshotHeader(snapshot, len(requested)) {
		return nil, fmt.Errorf("read current hiking forecast: inconsistent snapshot identity or series count")
	}
	seriesByID := make(map[hiking.TargetRevisionID]reads.Series, len(snapshot.Series))
	for _, series := range snapshot.Series {
		id := hiking.TargetRevisionID(series.TargetRevision)
		if _, ok := requested[id]; !ok {
			return nil, fmt.Errorf("read current hiking forecast: unexpected snapshot series")
		}
		if _, duplicate := seriesByID[id]; duplicate {
			return nil, fmt.Errorf("read current hiking forecast: duplicate snapshot series")
		}
		if series.Model != snapshot.Model || series.Grid != snapshot.Grid || !series.ModelRun.Equal(snapshot.ModelRun) {
			return nil, fmt.Errorf("read current hiking forecast: inconsistent snapshot series")
		}
		seriesByID[id] = series
	}
	return seriesByID, nil
}

func validSnapshotHeader(snapshot reads.Snapshot, targets int) bool {
	return snapshot.Model == "WRF" && snapshot.Grid == "1km" && !snapshot.ModelRun.IsZero() && len(snapshot.Series) == targets
}

func translateSeries(series reads.Series, request hiking.PointRequest) hiking.PointForecast {
	point := hiking.PointForecast{Reference: hiking.PointReference{
		Source: hiking.SourceTargetRevision, TargetRevision: request.TargetRevision,
		Coordinate: coordinate(series.RequestedPoint),
	}, Altitude: request.Altitude}
	for _, value := range series.Values {
		variable, ok := numericVariable(value.Variable)
		if !ok {
			continue
		}
		point.Values = append(point.Values, hiking.Value{Variable: variable, Instant: value.ValidInstant, Value: value.Value})
		effective := hiking.EffectivePoint{Variable: variable, Coordinate: coordinate(value.EffectivePoint)}
		if !hasEffectivePoint(point.EffectivePoints, effective) {
			point.EffectivePoints = append(point.EffectivePoints, effective)
		}
	}
	for _, absence := range series.Absences {
		point.Absences = append(point.Absences, numericAbsences(absence)...)
	}
	for _, day := range series.SolarDays {
		point.SolarDays = append(point.SolarDays, hiking.SolarDay{
			Date: civilDate(day.Date), Sunrise: day.Sunrise, Sunset: day.Sunset,
		})
	}
	for _, absence := range series.SolarAbsences {
		point.SolarAbsences = append(point.SolarAbsences, solarAbsence(absence))
	}
	if series.Coverage == reads.CoverageAttemptFailed || series.Coverage == reads.CoverageNotAttempted {
		cause := hiking.AbsenceCause(series.Coverage)
		point.Absences = append(point.Absences, hiking.Absence{Scope: hiking.ScopePoint, Cause: cause})
		point.SolarAbsences = append(point.SolarAbsences, hiking.SolarAbsence{Scope: hiking.SolarScopeAll, Cause: cause})
	}
	return point
}

func coordinate(point forecast.Point) hiking.Coordinate {
	return hiking.Coordinate{Latitude: point.Latitude, Longitude: point.Longitude}
}

func civilDate(date forecast.CivilDate) hiking.CivilDate {
	return hiking.CivilDate{Year: date.Year, Month: date.Month, Day: date.Day}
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

func hasEffectivePoint(points []hiking.EffectivePoint, candidate hiking.EffectivePoint) bool {
	for _, point := range points {
		if point == candidate {
			return true
		}
	}
	return false
}

func numericAbsences(absence forecast.NumericAbsence) []hiking.Absence {
	if absence.SourceField == "" && absence.Cause == forecast.CauseTargetError {
		return []hiking.Absence{{Scope: hiking.ScopePoint, Cause: hiking.AbsenceCause(absence.Cause)}}
	}
	variables := sourceVariables(absence.SourceField)
	if len(variables) == 0 {
		return nil
	}
	scope := hiking.ScopeInstant
	if absence.ValidInstant.IsZero() {
		scope = hiking.ScopeVariable
	}
	result := make([]hiking.Absence, 0, len(variables))
	for _, variable := range variables {
		result = append(result, hiking.Absence{Scope: scope, Variable: variable,
			Instant: absence.ValidInstant, Cause: hiking.AbsenceCause(absence.Cause)})
	}
	return result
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

func solarAbsence(absence forecast.SolarAbsence) hiking.SolarAbsence {
	result := hiking.SolarAbsence{Scope: hiking.SolarScopeDay, Date: civilDate(absence.Date),
		Cause: hiking.AbsenceCause(absence.Cause)}
	if absence.Date == (forecast.CivilDate{}) {
		result.Scope = hiking.SolarScopeAll
	}
	return result
}
