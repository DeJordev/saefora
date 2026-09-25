package windows

import (
	"reflect"
	"testing"
	"time"
	_ "time/tzdata" // Europe/Madrid must resolve the same on every host.

	"github.com/DeJordev/saefora/internal/hiking"
)

var (
	modelRun = time.Date(2026, 9, 25, 0, 0, 0, 0, time.UTC)
	ten      = time.Date(2026, 9, 25, 10, 0, 0, 0, time.UTC)
)

func hour(n int) time.Time { return ten.Add(time.Duration(n) * time.Hour) }

// hourlyValues returns one temperature value per hour from the first to the
// last offset relative to 10:00 UTC, inclusive.
func hourlyValues(first, last int) []hiking.Value {
	var values []hiking.Value
	for n := first; n <= last; n++ {
		values = append(values, hiking.Value{Variable: hiking.VariableTemperature, Instant: hour(n), Value: 14})
	}
	return values
}

func forecastOf(points ...hiking.PointForecast) hiking.Forecast {
	return hiking.Forecast{Model: "WRF", Grid: "1km", ModelRun: modelRun, Points: points}
}

func revisionPoint(id hiking.TargetRevisionID, values []hiking.Value) hiking.PointForecast {
	return hiking.PointForecast{
		Reference: hiking.PointReference{Source: hiking.SourceTargetRevision, TargetRevision: id},
		Values:    values,
	}
}

func hourlyWindows(first, last int, duration hiking.Hours) []hiking.Window {
	windows := []hiking.Window{}
	for n := first; n <= last; n++ {
		windows = append(windows, hiking.Window{Start: hour(n), End: hour(n + int(duration))})
	}
	return windows
}

func TestEvaluateCandidates(t *testing.T) {
	madrid, err := time.LoadLocation("Europe/Madrid")
	if err != nil {
		t.Fatal(err)
	}
	onlySnowAtLastPoint := forecastOf(
		revisionPoint(1, hourlyValues(0, 3)),
		revisionPoint(2, append(hourlyValues(0, 3), hiking.Value{Variable: hiking.VariableSnowLevel, Instant: hour(5), Value: 1800})),
	)
	tests := []struct {
		name      string
		forecast  hiking.Forecast
		duration  hiking.Hours
		now       time.Time
		want      []hiking.Window
		wantEmpty hiking.EmptyReason
	}{
		{name: "now on the hour starts at now", forecast: forecastOf(revisionPoint(1, hourlyValues(0, 3))),
			duration: 2, now: ten, want: hourlyWindows(0, 1, 2)},
		{name: "one nanosecond past the hour starts at the next hour", forecast: forecastOf(revisionPoint(1, hourlyValues(0, 3))),
			duration: 2, now: ten.Add(time.Nanosecond), want: hourlyWindows(1, 1, 2)},
		{name: "twenty minutes past the hour starts at the next hour", forecast: forecastOf(revisionPoint(1, hourlyValues(0, 4))),
			duration: 2, now: ten.Add(20 * time.Minute), want: hourlyWindows(1, 2, 2)},
		{name: "now in Europe/Madrid yields UTC windows", forecast: forecastOf(revisionPoint(1, hourlyValues(0, 4))),
			duration: 2, now: time.Date(2026, 9, 25, 12, 20, 0, 0, madrid), want: hourlyWindows(1, 2, 2)},
		{name: "horizon exactly fits one window", forecast: forecastOf(revisionPoint(1, hourlyValues(0, 4))),
			duration: 4, now: ten, want: hourlyWindows(0, 0, 4)},
		{name: "horizon one hour short of the duration", forecast: forecastOf(revisionPoint(1, hourlyValues(0, 3))),
			duration: 4, now: ten, wantEmpty: hiking.EmptyHorizonShorterThanDuration},
		{name: "horizon end equals first start", forecast: forecastOf(revisionPoint(1, hourlyValues(-3, 1))),
			duration: 1, now: ten.Add(20 * time.Minute), wantEmpty: hiking.EmptyHorizonShorterThanDuration},
		{name: "no values at all", forecast: forecastOf(revisionPoint(1, nil), revisionPoint(2, nil)),
			duration: 1, now: ten, wantEmpty: hiking.EmptyNoHorizon},
		{name: "no points at all", forecast: forecastOf(),
			duration: 1, now: ten, wantEmpty: hiking.EmptyNoHorizon},
		{name: "every value before first start", forecast: forecastOf(revisionPoint(1, hourlyValues(-6, -1))),
			duration: 1, now: ten, wantEmpty: hiking.EmptyNoHorizon},
		{name: "duration 1 over a 96-instant horizon", forecast: forecastOf(revisionPoint(1, hourlyValues(0, 95))),
			duration: 1, now: ten, want: hourlyWindows(0, 94, 1)},
		{name: "duration 12 over a 96-instant horizon", forecast: forecastOf(revisionPoint(1, hourlyValues(0, 95))),
			duration: 12, now: ten, want: hourlyWindows(0, 83, 12)},
		{name: "past values do not shift the first start", forecast: forecastOf(revisionPoint(1, hourlyValues(-5, 3))),
			duration: 3, now: ten, want: hourlyWindows(0, 0, 3)},
		{name: "latest snow level at the last point sets the horizon end", forecast: onlySnowAtLastPoint,
			duration: 2, now: ten, want: hourlyWindows(0, 3, 2)},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			result := Evaluate(test.forecast, test.duration, test.now)
			if result.EmptyReason != test.wantEmpty {
				t.Fatalf("EmptyReason = %q, want %q", result.EmptyReason, test.wantEmpty)
			}
			want := test.want
			if want == nil {
				want = []hiking.Window{}
			}
			if result.Windows == nil {
				t.Fatal("Windows is nil, want a non-nil slice")
			}
			bounds := make([]hiking.Window, len(result.Windows))
			for i, window := range result.Windows {
				bounds[i] = hiking.Window{Start: window.Start, End: window.End}
			}
			if !reflect.DeepEqual(bounds, want) {
				t.Fatalf("window bounds = %v, want %v", bounds, want)
			}
			assertUTCWindows(t, result.Windows)
		})
	}
}

func assertUTCWindows(t *testing.T, windows []hiking.Window) {
	t.Helper()
	for _, window := range windows {
		if window.Start.Location() != time.UTC || window.End.Location() != time.UTC {
			t.Fatalf("window %v is not in UTC", window)
		}
	}
}

func TestEvaluateCopiesRunAndPoints(t *testing.T) {
	altitude := 1240.0
	effective := []hiking.EffectivePoint{{Variable: hiking.VariableTemperature, Coordinate: hiking.Coordinate{Latitude: 42.9, Longitude: -8.1}}}
	tests := []struct {
		name     string
		forecast hiking.Forecast
		want     []hiking.PointResult
	}{
		{
			name: "monitored points keep caller order",
			forecast: forecastOf(
				hiking.PointForecast{
					Reference:       hiking.PointReference{Source: hiking.SourceTargetRevision, TargetRevision: 9, Coordinate: hiking.Coordinate{Latitude: 42.91, Longitude: -8.12}},
					Altitude:        &altitude,
					EffectivePoints: effective,
					Values:          hourlyValues(0, 3),
				},
				revisionPoint(4, hourlyValues(0, 3)),
			),
			want: []hiking.PointResult{
				{Order: 0, Reference: hiking.PointReference{Source: hiking.SourceTargetRevision, TargetRevision: 9, Coordinate: hiking.Coordinate{Latitude: 42.91, Longitude: -8.12}}, Altitude: &altitude, EffectivePoints: effective},
				{Order: 1, Reference: hiking.PointReference{Source: hiking.SourceTargetRevision, TargetRevision: 4}},
			},
		},
		{
			name: "coordinate point reports only the cell centre",
			forecast: forecastOf(hiking.PointForecast{
				Reference: hiking.PointReference{Source: hiking.SourceCoordinate, Coordinate: hiking.Coordinate{Latitude: 42.8805, Longitude: -8.5445}},
			}),
			want: []hiking.PointResult{
				{Order: 0, Reference: hiking.PointReference{Source: hiking.SourceCoordinate, Coordinate: hiking.Coordinate{Latitude: 42.8805, Longitude: -8.5445}}},
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			result := Evaluate(test.forecast, 1, ten)
			if result.Model != "WRF" || result.Grid != "1km" || !result.ModelRun.Equal(modelRun) {
				t.Fatalf("run = %s %s %v, want WRF 1km %v", result.Model, result.Grid, result.ModelRun, modelRun)
			}
			if !reflect.DeepEqual(result.Points, test.want) {
				t.Fatalf("Points = %+v, want %+v", result.Points, test.want)
			}
		})
	}
}
