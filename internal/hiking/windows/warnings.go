package windows

import (
	"time"

	"github.com/DeJordev/saefora/internal/hiking"
)

func evaluateSnow(window *hiking.Window, point hiking.PointForecast, order int) {
	for instant := window.Start; !instant.After(window.End); instant = instant.Add(time.Hour) {
		level, found := valueAt(point.Values, hiking.VariableSnowLevel, instant)
		if !found {
			window.SnowAbsences = append(window.SnowAbsences, hiking.ConditionAbsence{
				Indicator: hiking.IndicatorSnowLevel, PointOrder: order,
				Instant: instant, Cause: numericAbsenceCause(point.Absences, hiking.VariableSnowLevel, instant),
			})
			continue
		}
		window.SnowReadings = append(window.SnowReadings, hiking.SnowReading{
			PointOrder: order, Instant: instant, Level: level,
		})
		if point.Altitude == nil || level >= *point.Altitude+snowMargin {
			continue
		}
		if len(window.Warnings) == 0 {
			window.Warnings = []hiking.WindowWarning{{
				Code: hiking.WarningSnowLevelNearPoint, PointOrder: order,
				Instant: instant, LowestLevel: level,
			}}
		} else if level < window.Warnings[0].LowestLevel {
			window.Warnings[0].LowestLevel = level
		}
	}
}
