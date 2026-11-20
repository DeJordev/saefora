//go:build integration

package app

import (
	"math"
	"slices"
	"testing"
	"time"

	"github.com/DeJordev/saefora/internal/forecast"
)

// Reviewed inputs of the location browser smoke and the results they must
// produce. Expectations follow the published hiking-v1 thresholds as literals
// (rain >= 2 mm unfavourable; wind 20–35 km/h mixed; 5–25 °C favourable;
// daylight within sunrise–sunset favourable, within 30 minutes mixed, across
// a UTC date unfavourable) applied to this fixture's few events. They never
// call production evaluation, formatting or response data.

const (
	smokeSearchText = "Serra Proba"

	smokeTemperatureCelsius    = 14.0
	smokeRainMillimetres       = 3.0
	smokeCalmKilometresPerHour = 8.0
	smokeGustKilometresPerHour = 25.0
	smokeSnowLevelMetres       = 2500.0
)

var smokeMadrid = func() *time.Location {
	location, err := time.LoadLocation("Europe/Madrid")
	if err != nil {
		panic("Europe/Madrid time zone: " + err.Error())
	}
	return location
}()

// smokeCell is one owned cell of the 500 m EPSG:25829 cache grid. Indexes and
// centres were derived by a standalone Krüger-series UTM 29N projection and
// agree with PostGIS within 2e-9°; they are not computed by production here.
type smokeCell struct {
	easting, northing int64
	centre            forecast.Point
}

// smokeCase is one browser journey's point: the selected (off-grid) input and
// the cell it must normalize to.
type smokeCase struct {
	id       string
	selected forecast.Point
	cell     smokeCell
}

var (
	smokeCoordinateCase = smokeCase{id: "coordinate", selected: forecast.Point{Longitude: -8.04813, Latitude: 42.87734},
		cell: smokeCell{easting: 1155, northing: 9495, centre: forecast.Point{Longitude: -8.047988684, Latitude: 42.878390887}}}
	smokeNamedCase = smokeCase{id: "named", selected: forecast.Point{Longitude: -7.57717, Latitude: 42.61237},
		cell: smokeCell{easting: 1233, northing: 9437, centre: forecast.Point{Longitude: -7.57655971, Latitude: 42.612346736}}}

	// Effective-point offsets from the centre; precipitation stays at it.
	smokeTemperatureOffset = forecast.Point{Longitude: 0.0012, Latitude: 0.0004}
	smokeWindOffset        = forecast.Point{Longitude: -0.0015, Latitude: 0.0008}
	smokeSnowLevelOffset   = forecast.Point{Longitude: 0.0021, Latitude: -0.0011}
)

func (c smokeCell) effectivePoints() []forecast.Point {
	return []forecast.Point{c.centre, shift(c.centre, smokeTemperatureOffset), shift(c.centre, smokeWindOffset), shift(c.centre, smokeSnowLevelOffset)}
}

func (c smokeCell) effectiveByVariable() map[string]forecast.Point {
	return map[string]forecast.Point{
		"air_temperature":      shift(c.centre, smokeTemperatureOffset),
		"hourly_precipitation": c.centre,
		"wind_speed":           shift(c.centre, smokeWindOffset),
		"wind_direction":       shift(c.centre, smokeWindOffset),
		"snow_level":           shift(c.centre, smokeSnowLevelOffset),
	}
}

func (c smokeCell) hasEffectivePoint(point forecast.Point) bool {
	for _, anchor := range c.effectivePoints() {
		if nearPoint(anchor, point, 1e-9) {
			return true
		}
	}
	return false
}

func nearPoint(a, b forecast.Point, tolerance float64) bool {
	return math.Abs(a.Longitude-b.Longitude) <= tolerance && math.Abs(a.Latitude-b.Latitude) <= tolerance
}

// smokeSchedule anchors one owned run to the owner's baseline. The selected
// day is the second Madrid date after the baseline, so it stays complete for
// the whole bounded run; values cover it plus six hours for the last window.
type smokeSchedule struct {
	modelRun   time.Time
	day        time.Time // local midnight in smokeMadrid
	horizonEnd time.Time
}

func newSmokeSchedule(baseline time.Time) smokeSchedule {
	local := baseline.In(smokeMadrid)
	day := time.Date(local.Year(), local.Month(), local.Day()+2, 0, 0, 0, 0, smokeMadrid)
	next := time.Date(day.Year(), day.Month(), day.Day()+1, 0, 0, 0, 0, smokeMadrid)
	return smokeSchedule{modelRun: baseline.UTC().Truncate(time.Hour).Add(-time.Hour), day: day, horizonEnd: next.UTC().Add(6 * time.Hour)}
}

func (s smokeSchedule) dayDate() string { return s.day.Format(time.DateOnly) }

func (s smokeSchedule) localHour(hour int) time.Time {
	return time.Date(s.day.Year(), s.day.Month(), s.day.Day(), hour, 0, 0, 0, smokeMadrid).UTC()
}

// rainInstant is the only wet hour (13:00 local); windInstant the only gust (10:00 local).
func (s smokeSchedule) rainInstant() time.Time { return s.localHour(13) }
func (s smokeSchedule) windInstant() time.Time { return s.localHour(10) }

// Every UTC date has sunrise 07:30Z and sunset 17:30Z.
func smokeSunrise(date time.Time) time.Time { return date.Add(7*time.Hour + 30*time.Minute) }
func smokeSunset(date time.Time) time.Time  { return date.Add(17*time.Hour + 30*time.Minute) }

// smokePolicy, model and grid are the provenance every answer must show.
const (
	smokePolicy = "hiking-v1"
	smokeModel  = "WRF"
	smokeGrid   = "1km"
)

// smokeExpectedSearchResults are the admitted results in source order:
// the excluded NGBE class and the population's placeholder point never show.
var smokeExpectedSearchResults = []string{
	"cartociudad_population:150000123:Serra de Proba",
	"ngbe:910001:Monte Proba Norte",
	"ngbe:910002:Pena Proba Sur",
}

// smokeWindow is one expected candidate of the selected day.
type smokeWindow struct {
	start, end time.Time
	category   string
}

// expectedWindows lists the windows of hours starting on the selected Madrid
// day, hourly in UTC, so a daylight-saving day has 23 or 25.
func (s smokeSchedule) expectedWindows(hours int) []smokeWindow {
	length := time.Duration(hours) * time.Hour
	next := time.Date(s.day.Year(), s.day.Month(), s.day.Day()+1, 0, 0, 0, 0, smokeMadrid)
	var windows []smokeWindow
	for start := s.day.UTC(); start.Before(next); start = start.Add(time.Hour) {
		end := start.Add(length)
		windows = append(windows, smokeWindow{start: start, end: end, category: s.expectedCategory(start, end)})
	}
	return windows
}

// expectedCategory is the worst of the fixture's only varying conditions;
// temperature (14 °C) is always favourable and snow level never warns.
func (s smokeSchedule) expectedCategory(start, end time.Time) string {
	category := smokeDaylight(start, end)
	rain := s.rainInstant()
	if rain.After(start) && !rain.After(end) {
		category = "unfavorable"
	}
	wind := s.windInstant()
	if category == "favorable" && !wind.Before(start) && !wind.After(end) {
		category = "mixed"
	}
	return category
}

func smokeDaylight(start, end time.Time) string {
	date := start.UTC().Truncate(24 * time.Hour)
	switch {
	case !end.UTC().Truncate(24 * time.Hour).Equal(date):
		return "unfavorable"
	case !start.Before(smokeSunrise(date)) && !end.After(smokeSunset(date)):
		return "favorable"
	case !start.Before(smokeSunrise(date).Add(-30*time.Minute)) && !end.After(smokeSunset(date).Add(30*time.Minute)):
		return "mixed"
	}
	return "unfavorable"
}

// madridHours lists the local start hours of windows with category.
func madridHours(windows []smokeWindow, category string) []int {
	var hours []int
	for _, window := range windows {
		if window.category == category {
			hours = append(hours, window.start.In(smokeMadrid).Hour())
		}
	}
	return hours
}

func TestLocationExperienceBrowserExpectationsAnchorTheRunAndDay(t *testing.T) {
	schedule := newSmokeSchedule(smokeContractBaseline)
	if want := time.Date(2026, time.November, 15, 9, 0, 0, 0, time.UTC); !schedule.modelRun.Equal(want) {
		t.Errorf("model run = %s, want %s", schedule.modelRun, want)
	}
	if got := schedule.dayDate(); got != "2026-11-17" {
		t.Errorf("selected day = %s, want 2026-11-17", got)
	}
	// Six hours after the local midnight that ends the selected day.
	if want := time.Date(2026, time.November, 18, 5, 0, 0, 0, time.UTC); !schedule.horizonEnd.Equal(want) {
		t.Errorf("horizon end = %s, want %s", schedule.horizonEnd, want)
	}
	if want := time.Date(2026, time.November, 17, 12, 0, 0, 0, time.UTC); !schedule.rainInstant().Equal(want) {
		t.Errorf("rain instant = %s, want %s (13:00 CET)", schedule.rainInstant(), want)
	}
	if want := time.Date(2026, time.November, 17, 9, 0, 0, 0, time.UTC); !schedule.windInstant().Equal(want) {
		t.Errorf("wind instant = %s, want %s (10:00 CET)", schedule.windInstant(), want)
	}
}

// The tables were checked by hand against hiking-v1 with sunrise 07:30Z,
// sunset 17:30Z, 3 mm at 12:00Z and 25 km/h at 09:00Z (CET = UTC+1).
func TestLocationExperienceBrowserExpectationsMatchReviewedTables(t *testing.T) {
	schedule := newSmokeSchedule(smokeContractBaseline)
	cases := []struct {
		hours                         int
		favorable, mixed, unfavorable []int
	}{
		{2, []int{13, 14, 15, 16}, []int{8, 9, 10, 17},
			[]int{0, 1, 2, 3, 4, 5, 6, 7, 11, 12, 18, 19, 20, 21, 22, 23}},
		{4, []int{13, 14}, []int{8, 15},
			[]int{0, 1, 2, 3, 4, 5, 6, 7, 9, 10, 11, 12, 16, 17, 18, 19, 20, 21, 22, 23}},
		{6, nil, []int{13},
			[]int{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 14, 15, 16, 17, 18, 19, 20, 21, 22, 23}},
	}
	for _, test := range cases {
		windows := schedule.expectedWindows(test.hours)
		if len(windows) != 24 {
			t.Fatalf("%d h: %d windows, want one per local hour", test.hours, len(windows))
		}
		for index, window := range windows {
			if window.end.Sub(window.start) != time.Duration(test.hours)*time.Hour ||
				(index > 0 && !window.start.Equal(windows[index-1].start.Add(time.Hour))) {
				t.Fatalf("%d h: window %d is %s..%s, want hourly chronological windows", test.hours, index, window.start, window.end)
			}
			if window.end.After(schedule.horizonEnd) {
				t.Errorf("%d h: window ending %s exceeds the horizon", test.hours, window.end)
			}
		}
		for category, want := range map[string][]int{"favorable": test.favorable, "mixed": test.mixed, "unfavorable": test.unfavorable} {
			if got := madridHours(windows, category); !slices.Equal(got, want) {
				t.Errorf("%d h %s local starts = %v, want %v", test.hours, category, got, want)
			}
		}
	}
}

func TestLocationExperienceBrowserExpectationsFollowSpringDaylightSaving(t *testing.T) {
	// Selected day 2026-03-29 loses 02:00–03:00; events stay at local 10:00/13:00.
	schedule := newSmokeSchedule(time.Date(2026, time.March, 27, 10, 0, 0, 0, time.UTC))
	windows := schedule.expectedWindows(2)
	if len(windows) != 23 {
		t.Fatalf("windows = %d, want 23 on the short day", len(windows))
	}
	if first, last := windows[0].start, windows[22].start; !first.Equal(time.Date(2026, time.March, 28, 23, 0, 0, 0, time.UTC)) ||
		!last.Equal(time.Date(2026, time.March, 29, 21, 0, 0, 0, time.UTC)) {
		t.Errorf("starts %s..%s, want the local day's 23 UTC hours", first, last)
	}
	if got := madridHours(windows, "favorable"); !slices.Equal(got, []int{13, 14, 15, 16, 17}) {
		t.Errorf("favourable local starts = %v, want [13 14 15 16 17] under CEST", got)
	}
}

func TestLocationExperienceBrowserExpectationsFollowAutumnDaylightSaving(t *testing.T) {
	// Selected day 2026-10-25 repeats 02:00–03:00.
	schedule := newSmokeSchedule(time.Date(2026, time.October, 23, 10, 0, 0, 0, time.UTC))
	for _, hours := range []int{2, 4, 6} {
		windows := schedule.expectedWindows(hours)
		if len(windows) != 25 {
			t.Fatalf("%d h: windows = %d, want 25 on the long day", hours, len(windows))
		}
		local := make([]int, len(windows))
		for index, window := range windows {
			local[index] = window.start.In(smokeMadrid).Hour()
		}
		if got := local[:5]; !slices.Equal(got, []int{0, 1, 2, 2, 3}) {
			t.Errorf("%d h: first local starts = %v, want the repeated 02:00", hours, got)
		}
		if last := windows[24].end; last.After(schedule.horizonEnd) {
			t.Errorf("%d h: last window ends %s after horizon %s", hours, last, schedule.horizonEnd)
		}
	}
	if got := madridHours(schedule.expectedWindows(2), "favorable"); !slices.Equal(got, []int{13, 14, 15, 16}) {
		t.Errorf("favourable local starts = %v, want [13 14 15 16] under CET", got)
	}
}

func TestLocationExperienceBrowserExpectationsUseDistinctInteriorCells(t *testing.T) {
	coordinate, named := smokeCoordinateCase, smokeNamedCase
	if coordinate.cell.easting == named.cell.easting && coordinate.cell.northing == named.cell.northing {
		t.Fatal("coordinate and named cases share a cell")
	}
	for _, test := range []smokeCase{coordinate, named} {
		if test.selected == test.cell.centre {
			t.Errorf("%s: selected point is the cell centre; it must be off-grid", test.id)
		}
		if !test.cell.hasEffectivePoint(test.cell.centre) || len(test.cell.effectivePoints()) != 4 {
			t.Errorf("%s: anchors must be the centre and three distinct effective points", test.id)
		}
	}
}
