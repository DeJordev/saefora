package windows

import (
	"time"

	"github.com/DeJordev/saefora/internal/hiking"
)

func collectSnow(window *hiking.Window, point hiking.PointForecast, order int) {
	for instant := window.Start; !instant.After(window.End); instant = instant.Add(time.Hour) {
		level, found := valueAt(point.Values, hiking.VariableSnowLevel, instant)
		if !found {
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
