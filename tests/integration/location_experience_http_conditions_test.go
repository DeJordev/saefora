//go:build integration

package integration_test

import (
	"reflect"
	"testing"
	"time"
)

// assertCandidates checks the complete hourly horizon, not only a prefix.
func assertCandidates(t *testing.T, candidates []servedWindow, hours int, earliest, latest, horizon time.Time) {
	t.Helper()
	if len(candidates) == 0 || candidates[0].Start.Before(earliest) || candidates[0].Start.After(latest) {
		t.Fatalf("candidates = %+v, want a first start between %s and %s", candidates, earliest, latest)
	}
	wantCount := int(horizon.Sub(candidates[0].Start)/time.Hour) - hours + 1
	if len(candidates) != wantCount || !candidates[len(candidates)-1].End.Equal(horizon) {
		t.Fatalf("candidate horizon: got %d windows ending %s, want %d ending %s", len(candidates), candidates[len(candidates)-1].End, wantCount, horizon)
	}
	for i, window := range candidates {
		if window.End.Sub(window.Start) != time.Duration(hours)*time.Hour || !window.Start.Equal(candidates[0].Start.Add(time.Duration(i)*time.Hour)) {
			t.Fatalf("candidate %d = %+v, want consecutive %d-hour windows", i, window, hours)
		}
	}
}

// assertFixtureConditions derives expected conditions from the mild fixture
// values and its 07:00–20:00 UTC daylight, independently of the evaluator.
func assertFixtureConditions(t *testing.T, candidates []servedWindow, solar solarMode) {
	t.Helper()
	for _, window := range candidates {
		if len(window.Indicators) != 4 {
			t.Fatalf("indicators = %+v, want precipitation/wind/temperature/daylight", window.Indicators)
		}
		assertNumericConditions(t, window.Indicators[:3], window.Start)
		assertDaylightConditions(t, window, solar)
	}
}

func assertNumericConditions(t *testing.T, indicators []servedIndicator, start time.Time) {
	t.Helper()
	want := []struct {
		name    string
		value   float64
		instant time.Time
	}{{"precipitation", 0, start.Add(time.Hour)}, {"wind", 5, start}, {"temperature", 14, start}}
	favorable := "favorable"
	for i, expected := range want {
		indicator := servedIndicator{Indicator: expected.name, Category: favorable, WorstKnown: &favorable,
			WorstObservation: &servedObservation{Indicator: expected.name, Category: favorable, PointOrder: 1,
				Instant: expected.instant, Value: &expected.value}, Absences: []servedAbsence{}}
		if !reflect.DeepEqual(indicators[i], indicator) {
			t.Fatalf("%s indicator = %+v, want favorable with value %g at %s and no absences", expected.name, indicators[i], expected.value, expected.instant)
		}
	}
}

func assertDaylightConditions(t *testing.T, window servedWindow, solar solarMode) {
	t.Helper()
	day := window.Start.UTC().Truncate(24 * time.Hour)
	sunrise, sunset := day.Add(7*time.Hour), day.Add(20*time.Hour)
	want := fixtureDaylightCategory(window, solar, day, sunrise, sunset)
	got := window.Indicators[3]
	if got.Indicator != "daylight" || got.Category != want || window.Category != want {
		t.Fatalf("daylight/window at %s = %s/%s, want %s", window.Start, got.Category, window.Category, want)
	}
	assertSolarEvidence(t, got, solar, day, sunrise, sunset)
	if want == "unfavorable" {
		if window.LimitingCondition == nil || window.LimitingCondition.Indicator != "daylight" || window.LimitingCondition.Category != want {
			t.Fatalf("limiting condition = %+v, want unfavorable daylight", window.LimitingCondition)
		}
	} else if window.LimitingCondition != nil {
		t.Fatalf("%s window has an invented limiting condition", want)
	}
}

// fixtureDaylightCategory uses only fixture instants and the agreed daylight policy.
func fixtureDaylightCategory(window servedWindow, solar solarMode, day, sunrise, sunset time.Time) string {
	want := "favorable"
	if window.Start.Before(sunrise) || window.End.After(sunset) {
		want = "unfavorable" // Fixture windows have whole-hour endpoints, outside the 30-minute margin.
	}
	if solar == solarFailing {
		want = "incomplete"
		if !window.End.Before(day.Add(24 * time.Hour)) {
			want = "unfavorable" // Crossing UTC midnight is known even without solar information.
		}
	}
	return want
}

func assertSolarEvidence(t *testing.T, got servedIndicator, solar solarMode, day, sunrise, sunset time.Time) {
	t.Helper()
	if solar == solarFailing {
		if len(got.Absences) != 1 || got.Absences[0] != (servedAbsence{Indicator: "daylight", PointOrder: 1, SolarDate: day.Format("2006-01-02"), Cause: "unprocessed"}) {
			t.Fatalf("solar failure absences = %+v, want unprocessed at pointOrder 1 on %s", got.Absences, day)
		}
		return
	}
	if len(got.Absences) != 0 || got.WorstKnown == nil || *got.WorstKnown != got.Category {
		t.Fatalf("daylight evidence = %+v, want complete fixture evidence", got)
	}
	assertSolarObservation(t, got.WorstObservation, got.Category, sunrise, sunset)
}

func assertSolarObservation(t *testing.T, observation *servedObservation, category string, sunrise, sunset time.Time) {
	t.Helper()
	if observation == nil || observation.Indicator != "daylight" || observation.Category != category || observation.PointOrder != 1 {
		t.Fatalf("daylight observation = %+v, want %s at pointOrder 1", observation, category)
	}
	if observation.Sunrise == nil || observation.Sunset == nil || !observation.Sunrise.Equal(sunrise) || !observation.Sunset.Equal(sunset) {
		t.Fatalf("solar instants = %+v, want %s/%s", observation, sunrise, sunset)
	}
}
