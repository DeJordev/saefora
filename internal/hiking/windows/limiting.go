package windows

import (
	"time"

	"github.com/DeJordev/saefora/internal/hiking"
)

func earlierOrWorse(next, current hiking.ConditionObservation) bool {
	if severity(next.Category) != severity(current.Category) {
		return severity(next.Category) > severity(current.Category)
	}
	return next.Instant.Before(current.Instant) ||
		(next.Instant.Equal(current.Instant) && next.PointOrder < current.PointOrder)
}

func limitingCondition(window hiking.Window, points []hiking.PointForecast) *hiking.ConditionObservation {
	if window.Category != hiking.CategoryMixed && window.Category != hiking.CategoryUnfavorable {
		return nil
	}
	var limit *hiking.ConditionObservation
	for _, indicator := range window.Indicators {
		candidate := indicator.WorstObservation
		if candidate == nil || candidate.Category != window.Category {
			continue
		}
		// Indicators are in policy order; an equal instant keeps the first.
		if limit == nil || candidate.Instant.Before(limit.Instant) {
			copy := *candidate
			limit = &copy
		}
	}
	addWindDirection(limit, points)
	return limit
}

func addWindDirection(limit *hiking.ConditionObservation, points []hiking.PointForecast) {
	if limit == nil || limit.Indicator != hiking.IndicatorWind {
		return
	}
	if direction, ok := valueAt(points[limit.PointOrder].Values, hiking.VariableWindDirection, limit.Instant); ok {
		limit.WindDirection = &direction
	}
}

func daylightInstant(window hiking.Window, day hiking.SolarDay, category hiking.Category) time.Time {
	if category == hiking.CategoryFavorable {
		return window.End
	}
	if category == hiking.CategoryMixed {
		if window.Start.Before(day.Sunrise) {
			return window.Start
		}
		return window.End
	}
	if utcDate(window.End) != utcDate(window.Start) {
		return window.End
	}
	if window.Start.Before(day.Sunrise.Add(-daylightMargin)) || window.Start.After(day.Sunset.Add(daylightMargin)) {
		return window.Start
	}
	return window.End
}
