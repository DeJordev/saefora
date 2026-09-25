package windows

import (
	"time"

	"github.com/DeJordev/saefora/internal/hiking"
)

// Evaluate returns every candidate window of duration in forecast's horizon
// at now. forecast must come from a validated Request. Windows start at now
// rounded up to the whole UTC hour, advance hourly and never end after the
// horizon end, the latest instant carrying any value for any point.
func Evaluate(forecast hiking.Forecast, duration hiking.Hours, now time.Time) hiking.Result {
	result := hiking.Result{
		PolicyVersion: PolicyVersion,
		Model:         forecast.Model,
		Grid:          forecast.Grid,
		ModelRun:      forecast.ModelRun,
		RunAge:        now.Sub(forecast.ModelRun),
		Points:        pointResults(forecast.Points),
		Windows:       []hiking.Window{},
	}
	if result.RunAge > staleRunThreshold {
		result.Warnings = []hiking.ResultWarning{{Code: hiking.WarningStaleRun, Age: result.RunAge}}
	}
	start := firstStart(now)
	end, ok := horizonEnd(forecast)
	if !ok || end.Before(start) {
		result.EmptyReason = hiking.EmptyNoHorizon
		return result
	}
	result.Windows = candidateWindows(start, end, duration)
	for i := range result.Windows {
		result.Windows[i] = evaluateWindow(result.Windows[i], forecast.Points)
	}
	if len(result.Windows) == 0 {
		result.EmptyReason = hiking.EmptyHorizonShorterThanDuration
	}
	return result
}

// firstStart rounds now up to the whole UTC hour; an exact hour is kept.
func firstStart(now time.Time) time.Time {
	now = now.UTC()
	start := now.Truncate(time.Hour)
	if start.Equal(now) {
		return start
	}
	return start.Add(time.Hour)
}

// horizonEnd is the latest instant of any value of any variable at any
// point, reported false when the forecast holds no value.
func horizonEnd(forecast hiking.Forecast) (time.Time, bool) {
	var end time.Time
	found := false
	for _, point := range forecast.Points {
		for _, value := range point.Values {
			if !found || value.Instant.After(end) {
				end, found = value.Instant, true
			}
		}
	}
	return end, found
}

// candidateWindows lists [S, S+duration] for hourly S from first while the
// window ends no later than horizonEnd.
func candidateWindows(first, horizonEnd time.Time, duration hiking.Hours) []hiking.Window {
	length := time.Duration(duration) * time.Hour
	windows := []hiking.Window{}
	for start := first; !start.Add(length).After(horizonEnd); start = start.Add(time.Hour) {
		windows = append(windows, hiking.Window{Start: start, End: start.Add(length)})
	}
	return windows
}

func pointResults(points []hiking.PointForecast) []hiking.PointResult {
	results := make([]hiking.PointResult, len(points))
	for order, point := range points {
		results[order] = hiking.PointResult{
			Order:           order,
			Reference:       point.Reference,
			Altitude:        point.Altitude,
			EffectivePoints: point.EffectivePoints,
		}
	}
	return results
}
