package windows

import (
	"time"

	"github.com/DeJordev/saefora/internal/hiking"
)

type indicatorState struct {
	code     hiking.Indicator
	worst    *hiking.ConditionObservation
	absences []hiking.ConditionAbsence
}

func (state *indicatorState) observe(observation hiking.ConditionObservation) {
	if state.worst == nil || worseOrEarlier(observation, *state.worst) {
		state.worst = &observation
	}
}

func (state *indicatorState) missing(pointOrder int, instant time.Time, date hiking.CivilDate, cause hiking.AbsenceCause) {
	state.absences = append(state.absences, hiking.ConditionAbsence{
		Indicator: state.code, PointOrder: pointOrder,
		Instant: instant, SolarDate: date, Cause: cause,
	})
}

func (state indicatorState) result() hiking.IndicatorResult {
	result := hiking.IndicatorResult{Indicator: state.code, Category: hiking.CategoryFavorable,
		WorstObservation: state.worst, Absences: state.absences}
	if state.worst != nil {
		known := state.worst.Category
		result.WorstKnown = &known
	}
	if state.worst != nil && state.worst.Category == hiking.CategoryUnfavorable {
		result.Category = hiking.CategoryUnfavorable
	} else if len(state.absences) > 0 {
		result.Category = hiking.CategoryIncomplete
	} else if state.worst != nil {
		result.Category = state.worst.Category
	}
	return result
}

func severity(category hiking.Category) int {
	switch category {
	case hiking.CategoryUnfavorable:
		return 3
	case hiking.CategoryMixed:
		return 2
	default:
		return 1
	}
}

func evaluateWindow(window hiking.Window, points []hiking.PointForecast) hiking.Window {
	states := [4]indicatorState{
		{code: hiking.IndicatorPrecipitation},
		{code: hiking.IndicatorWind},
		{code: hiking.IndicatorTemperature},
		{code: hiking.IndicatorDaylight},
	}
	for order, point := range points {
		evaluateNumeric(&states[0], point, order, window.Start.Add(time.Hour), window.End, classifyPrecipitation, hiking.VariablePrecipitation)
		evaluateNumeric(&states[1], point, order, window.Start, window.End, classifyWind, hiking.VariableWindSpeed)
		evaluateNumeric(&states[2], point, order, window.Start, window.End, classifyTemperature, hiking.VariableTemperature)
		evaluateDaylight(&states[3], point, order, window)
		window.SnowAbsences = append(window.SnowAbsences, missingSnow(point, order, window)...)
		collectSnow(&window, point, order)
	}
	window.Category = hiking.CategoryFavorable
	for _, state := range states {
		result := state.result()
		window.Indicators = append(window.Indicators, result)
		window.Category = worseWindowCategory(window.Category, result.Category)
	}
	window.LimitingCondition = limitingCondition(window, points)
	return window
}

func worseWindowCategory(current, next hiking.Category) hiking.Category {
	if current == hiking.CategoryUnfavorable || next == hiking.CategoryUnfavorable {
		return hiking.CategoryUnfavorable
	}
	if current == hiking.CategoryIncomplete || next == hiking.CategoryIncomplete {
		return hiking.CategoryIncomplete
	}
	if current == hiking.CategoryMixed || next == hiking.CategoryMixed {
		return hiking.CategoryMixed
	}
	return hiking.CategoryFavorable
}

func evaluateNumeric(state *indicatorState, point hiking.PointForecast, order int, first, end time.Time, classify func(float64) hiking.Category, variable hiking.Variable) {
	for instant := first; !instant.After(end); instant = instant.Add(time.Hour) {
		value, found := valueAt(point.Values, variable, instant)
		if found {
			shown := value
			if variable == hiking.VariableWindSpeed {
				shown = windKilometresPerHour(value)
			}
			state.observe(hiking.ConditionObservation{Indicator: state.code, Category: classify(value),
				PointOrder: order, Instant: instant, Value: &shown})
		} else {
			state.missing(order, instant, hiking.CivilDate{}, numericAbsenceCause(point.Absences, variable, instant))
		}
	}
}

func valueAt(values []hiking.Value, variable hiking.Variable, instant time.Time) (float64, bool) {
	for _, value := range values {
		if value.Variable == variable && value.Instant.Equal(instant) {
			return value.Value, true
		}
	}
	return 0, false
}

func evaluateDaylight(state *indicatorState, point hiking.PointForecast, order int, window hiking.Window) {
	date := utcDate(window.Start)
	for _, day := range point.SolarDays {
		if day.Date == date {
			category := classifyDaylight(window.Start, window.End, day)
			state.observe(hiking.ConditionObservation{Indicator: state.code, Category: category,
				PointOrder: order, Instant: daylightInstant(window, day, category),
				Sunrise: &day.Sunrise, Sunset: &day.Sunset})
			return
		}
	}
	if utcDate(window.End) != date {
		state.observe(hiking.ConditionObservation{Indicator: state.code, Category: hiking.CategoryUnfavorable,
			PointOrder: order, Instant: window.End})
	}
	state.missing(order, time.Time{}, date, solarAbsenceCause(point.SolarAbsences, date))
}

func utcDate(instant time.Time) hiking.CivilDate {
	year, month, day := instant.UTC().Date()
	return hiking.CivilDate{Year: year, Month: month, Day: day}
}

func missingSnow(point hiking.PointForecast, order int, window hiking.Window) []hiking.ConditionAbsence {
	var absences []hiking.ConditionAbsence
	for instant := window.Start; !instant.After(window.End); instant = instant.Add(time.Hour) {
		if _, found := valueAt(point.Values, hiking.VariableSnowLevel, instant); !found {
			absences = append(absences, hiking.ConditionAbsence{
				Indicator: hiking.IndicatorSnowLevel, PointOrder: order,
				Instant: instant, Cause: numericAbsenceCause(point.Absences, hiking.VariableSnowLevel, instant),
			})
		}
	}
	return absences
}
