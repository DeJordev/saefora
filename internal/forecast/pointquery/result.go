package pointquery

import (
	"time"

	"github.com/DeJordev/saefora/internal/forecast"
)

func resultFromGeneration(g forecast.PointGeneration, model, grid string, modelRun time.Time, center forecast.Point, outcome Outcome, advanced, gap bool) Result {
	result := Result{
		Model: model, Grid: grid, ModelRun: modelRun, Center: center,
		Values: g.Values, Absences: g.Absences, SolarDays: g.SolarDays, SolarAbsences: g.SolarAbsences,
	}
	result.Summary = summary(result, outcome, advanced, gap)
	return result
}

func resultFromNumeric(numeric forecast.NumericForecast, center forecast.Point, outcome Outcome, advanced, gap bool) Result {
	return resultFromNumericWithSolar(numeric, center, outcome, forecast.PointRunObservation{Advanced: advanced, GapRecorded: gap}, nil, nil)
}

func resultFromNumericWithSolar(numeric forecast.NumericForecast, center forecast.Point, outcome Outcome, observation forecast.PointRunObservation, days []forecast.SolarDay, solarAbsences []forecast.SolarAbsence) Result {
	result := Result{
		Model: numeric.Model, Grid: numeric.Grid, ModelRun: numeric.ModelRun, Center: center,
		Values: numeric.Values, Absences: numeric.Absences, SolarDays: days, SolarAbsences: solarAbsences,
	}
	result.Summary = summary(result, outcome, observation.Advanced, observation.GapRecorded)
	return result
}

func resultWithSolarFailure(numeric forecast.NumericForecast, center forecast.Point, start, end forecast.CivilDate, observation forecast.PointRunObservation) Result {
	var absences []forecast.SolarAbsence
	for date := start; ; date = nextCivilDate(date) {
		absences = append(absences, forecast.SolarAbsence{Cause: forecast.CauseUnprocessed, Point: center, Date: date})
		if date == end {
			break
		}
	}
	return resultFromNumericWithSolar(numeric, center, OutcomeUncachedSolarFail, observation, nil, absences)
}

func summary(result Result, outcome Outcome, advanced, gap bool) Summary {
	return Summary{
		Outcome: outcome, Model: result.Model, Grid: result.Grid, ModelRun: result.ModelRun,
		ObservedRunAdvanced: advanced, GapRecorded: gap,
		NumericValues: len(result.Values), NumericAbsences: len(result.Absences),
		SolarDays: len(result.SolarDays), SolarAbsences: len(result.SolarAbsences),
	}
}

func nextCivilDate(date forecast.CivilDate) forecast.CivilDate {
	next := time.Date(date.Year, date.Month, date.Day, 0, 0, 0, 0, time.UTC).AddDate(0, 0, 1)
	return forecast.CivilDate{Year: next.Year(), Month: next.Month(), Day: next.Day()}
}
