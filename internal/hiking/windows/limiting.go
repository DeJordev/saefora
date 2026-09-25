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
		if limit == nil || precedesLimit(*candidate, *limit) {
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

func precedesLimit(next, current hiking.ConditionObservation) bool {
	if !next.Instant.Equal(current.Instant) {
		return next.Instant.Before(current.Instant)
	}
	if next.Indicator != current.Indicator {
		return indicatorOrder(next.Indicator) < indicatorOrder(current.Indicator)
	}
	return next.PointOrder < current.PointOrder
}

func indicatorOrder(indicator hiking.Indicator) int {
	switch indicator {
	case hiking.IndicatorPrecipitation:
		return 0
	case hiking.IndicatorWind:
		return 1
	case hiking.IndicatorTemperature:
		return 2
	default:
		return 3
	}
}

func daylightInstant(window hiking.Window, day hiking.SolarDay, category hiking.Category) time.Time {
	if category == hiking.CategoryFavorable {
		return window.Start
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
