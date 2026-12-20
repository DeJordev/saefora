package meteosix

import (
	"os"
	"testing"
	"time"

	"github.com/DeJordev/saefora/internal/forecast"
)

func assertSingleSolarAbsence(t *testing.T, absences []forecast.SolarAbsence, wantCause forecast.AbsenceCause, wantDetail string) forecast.SolarAbsence {
	t.Helper()

	if len(absences) != 1 {
		t.Fatalf("expected exactly one absence, got %+v", absences)
	}
	got := absences[0]
	if got.Cause != wantCause {
		t.Errorf("absence cause = %q, want %q", got.Cause, wantCause)
	}
	if got.Detail != wantDetail {
		t.Errorf("absence detail = %q, want %q", got.Detail, wantDetail)
	}
	return got
}

func mustParseUTC(t *testing.T, value string) time.Time {
	t.Helper()

	parsed, err := time.Parse(time.RFC3339, value)
	if err != nil {
		t.Fatalf("parse fixture instant %q: %v", value, err)
	}
	return parsed.UTC()
}

func TestNormalizeSolarValid(t *testing.T) {
	body := `{
		"type": "FeatureCollection",
		"features": [
			{
				"type": "Feature",
				"properties": {
					"days": [
						{
							"timePeriod": {"begin": {"timeInstant": "2026-03-07T00:00:00+00:00"}, "end": {"timeInstant": "2026-03-07T23:59:59+00:00"}},
							"variables": [
								{"name": "solar", "sunrise": "2026-03-07T07:28:18+00:00", "midday": "2026-03-07T14:29:32+00:00", "sunset": "2026-03-07T21:30:46+00:00", "duration": "14h 2m"}
							]
						},
						{
							"timePeriod": {"begin": {"timeInstant": "2026-03-08T00:00:00+00:00"}, "end": {"timeInstant": "2026-03-08T23:59:59+00:00"}},
							"variables": [
								{"name": "solar", "sunrise": "2026-03-08T07:26:48+00:00", "midday": "2026-03-08T14:29:23+00:00", "sunset": "2026-03-08T21:31:58+00:00", "duration": "14h 5m"}
							]
						}
					]
				}
			}
		]
	}`

	batch := SolarBatch{FirstPointIndex: 0, PointCount: 1, RawResponse: []byte(body)}
	points := []Point{{Longitude: -8, Latitude: 42}}

	days, absences, err := NormalizeSolar(batch, points)
	if err != nil {
		t.Fatalf("normalize solar: %v", err)
	}
	if len(absences) != 0 {
		t.Fatalf("expected no absences, got %v", absences)
	}
	if len(days) != 2 {
		t.Fatalf("expected 2 solar days, got %d", len(days))
	}

	want := []forecast.SolarDay{
		{
			Point:      forecast.Point{Longitude: -8, Latitude: 42},
			Date:       forecast.CivilDate{Year: 2026, Month: 3, Day: 7},
			Sunrise:    mustParseUTC(t, "2026-03-07T07:28:18+00:00"),
			SolarNoon:  mustParseUTC(t, "2026-03-07T14:29:32+00:00"),
			Sunset:     mustParseUTC(t, "2026-03-07T21:30:46+00:00"),
			Duration:   14*time.Hour + 2*time.Minute,
			Provenance: forecast.Provenance{SourceField: "solar", SourceVersion: sourceContractVersion},
		},
		{
			Point:      forecast.Point{Longitude: -8, Latitude: 42},
			Date:       forecast.CivilDate{Year: 2026, Month: 3, Day: 8},
			Sunrise:    mustParseUTC(t, "2026-03-08T07:26:48+00:00"),
			SolarNoon:  mustParseUTC(t, "2026-03-08T14:29:23+00:00"),
			Sunset:     mustParseUTC(t, "2026-03-08T21:31:58+00:00"),
			Duration:   14*time.Hour + 5*time.Minute,
			Provenance: forecast.Provenance{SourceField: "solar", SourceVersion: sourceContractVersion},
		},
	}

	for index, day := range days {
		if day != want[index] {
			t.Errorf("day %d: got %+v, want %+v", index, day, want[index])
		}
	}
}

func TestNormalizeSolarRejectsPointCountMismatch(t *testing.T) {
	batch := SolarBatch{PointCount: 2, RawResponse: []byte(`{"type":"FeatureCollection","features":[]}`)}

	_, _, err := NormalizeSolar(batch, []Point{{Longitude: -8, Latitude: 42}})
	if err == nil {
		t.Fatal("expected an error when points does not match batch.PointCount")
	}
}

// A day with no "solar"-named variable is the documented "no data for this
// day" shape (manual §4.5): it excludes only that day, not the sibling day.
func TestNormalizeSolarIsolatesMissingVariableAsSourceAbsent(t *testing.T) {
	raw := []byte(`{"type":"FeatureCollection","features":[{"type":"Feature","properties":{"days":[` +
		`{"timePeriod":{"begin":{"timeInstant":"2026-03-07T00:00:00+00:00"}},"variables":[]},` +
		`{"timePeriod":{"begin":{"timeInstant":"2026-03-08T00:00:00+00:00"}},"variables":[{"name":"solar","sunrise":"2026-03-08T07:26:48+00:00","midday":"2026-03-08T14:29:23+00:00","sunset":"2026-03-08T21:31:58+00:00","duration":"14h 5m"}]}` +
		`]}}]}`)
	batch := SolarBatch{FirstPointIndex: 0, PointCount: 1, RawResponse: raw}

	days, absences, err := NormalizeSolar(batch, []Point{{Longitude: -8, Latitude: 42}})
	if err != nil {
		t.Fatalf("NormalizeSolar: %v", err)
	}
	if len(days) != 1 || days[0].Date != (forecast.CivilDate{Year: 2026, Month: 3, Day: 8}) {
		t.Fatalf("expected the sibling day to survive, got %+v", days)
	}
	absence := assertSingleSolarAbsence(t, absences, forecast.CauseSourceAbsent, "")
	if absence.Date != (forecast.CivilDate{Year: 2026, Month: 3, Day: 7}) {
		t.Errorf("absence date = %+v, want 2026-03-07", absence.Date)
	}
}

// A day with a malformed timePeriod.begin is a defect in the day's own
// identity, not "no data for this day" — it must be normalization_rejected
// even when the day also happens to carry no "solar" variable. Reporting it
// as source_absent would hide a genuinely malformed response behind the
// same signal used for an ordinary missing day.
func TestNormalizeSolarRejectsMalformedDayTimestampEvenWithoutVariable(t *testing.T) {
	raw := []byte(`{"type":"FeatureCollection","features":[{"type":"Feature","properties":{"days":[` +
		`{"timePeriod":{"begin":{"timeInstant":"not-a-time"}},"variables":[]}` +
		`]}}]}`)
	batch := SolarBatch{FirstPointIndex: 0, PointCount: 1, RawResponse: raw}

	days, absences, err := NormalizeSolar(batch, []Point{{Longitude: -8, Latitude: 42}})
	if err != nil {
		t.Fatalf("NormalizeSolar: %v", err)
	}
	if len(days) != 0 {
		t.Fatalf("expected no surviving day, got %+v", days)
	}
	assertSingleSolarAbsence(t, absences, forecast.CauseNormalizationRejected, detailInvalidTimestamp)
}

// A Feature-level exception is MeteoSIX's per-location error shape (§4.6.2),
// shared with the numeric operation. It affects the whole requested point;
// a sibling point in the same batch is unaffected.
func TestNormalizeSolarIsolatesFeatureExceptionAsTargetError(t *testing.T) {
	raw := []byte(`{"type":"FeatureCollection","features":[` +
		`{"type":"Feature","properties":null,"exception":{"code":"216","message":"O punto indicado cae fora dos limites"}},` +
		`{"type":"Feature","properties":{"days":[{"timePeriod":{"begin":{"timeInstant":"2026-03-07T00:00:00+00:00"}},"variables":[{"name":"solar","sunrise":"2026-03-07T07:28:18+00:00","midday":"2026-03-07T14:29:32+00:00","sunset":"2026-03-07T21:30:46+00:00","duration":"14h 2m"}]}]}}]}`)
	batch := SolarBatch{FirstPointIndex: 0, PointCount: 2, RawResponse: raw}
	points := []Point{{Longitude: -8.29504, Latitude: 43.47569}, {Longitude: -8, Latitude: 42}}

	days, absences, err := NormalizeSolar(batch, points)
	if err != nil {
		t.Fatalf("NormalizeSolar: %v", err)
	}
	if len(days) != 1 || days[0].Point != (forecast.Point{Longitude: points[1].Longitude, Latitude: points[1].Latitude}) {
		t.Fatalf("expected the sibling point's day to survive, got %+v", days)
	}
	absence := assertSingleSolarAbsence(t, absences, forecast.CauseTargetError, "216")
	if absence.Point != (forecast.Point{Longitude: points[0].Longitude, Latitude: points[0].Latitude}) {
		t.Errorf("absence point = %v, want the erroring point", absence.Point)
	}
	if absence.Date != (forecast.CivilDate{}) {
		t.Errorf("target_error absence date = %+v, want zero (affects every day)", absence.Date)
	}
}

func TestNormalizeSolarRejectsMalformedTimestamp(t *testing.T) {
	testCases := []struct {
		name string
		body string
	}{
		{name: "malformed sunrise", body: `{"name":"solar","sunrise":"not-a-time","midday":"2026-03-07T14:29:32+00:00","sunset":"2026-03-07T21:30:46+00:00","duration":"14h 2m"}`},
		{name: "malformed midday", body: `{"name":"solar","sunrise":"2026-03-07T07:28:18+00:00","midday":"not-a-time","sunset":"2026-03-07T21:30:46+00:00","duration":"14h 2m"}`},
		{name: "malformed sunset", body: `{"name":"solar","sunrise":"2026-03-07T07:28:18+00:00","midday":"2026-03-07T14:29:32+00:00","sunset":"not-a-time","duration":"14h 2m"}`},
		{name: "missing offset sunrise", body: `{"name":"solar","sunrise":"2026-03-07T07:28:18","midday":"2026-03-07T14:29:32+00:00","sunset":"2026-03-07T21:30:46+00:00","duration":"14h 2m"}`},
		{name: "incomplete offset sunset", body: `{"name":"solar","sunrise":"2026-03-07T07:28:18+00:00","midday":"2026-03-07T14:29:32+00:00","sunset":"2026-03-07T21:30:46+01:","duration":"14h 2m"}`},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			raw := []byte(`{"type":"FeatureCollection","features":[{"type":"Feature","properties":{"days":[{"timePeriod":{"begin":{"timeInstant":"2026-03-07T00:00:00+00:00"}},"variables":[` + testCase.body + `]}]}}]}`)
			batch := SolarBatch{FirstPointIndex: 0, PointCount: 1, RawResponse: raw}

			days, absences, err := NormalizeSolar(batch, []Point{{Longitude: -8, Latitude: 42}})
			if err != nil {
				t.Fatalf("NormalizeSolar: %v", err)
			}
			if len(days) != 0 {
				t.Fatalf("expected no surviving day, got %+v", days)
			}
			assertSingleSolarAbsence(t, absences, forecast.CauseNormalizationRejected, detailInvalidTimestamp)
		})
	}
}

func TestNormalizeSolarRejectsMalformedDuration(t *testing.T) {
	testCases := []struct {
		name     string
		duration string
	}{
		{name: "not a duration at all", duration: "not-a-duration"},
		{name: "negative hours", duration: "-1h 2m"},
		{name: "negative minutes", duration: "14h -2m"},
		// fmt.Sscanf stops once the format is satisfied; it does not require
		// the whole string to be consumed, so a naive %dh %dm scan alone
		// would silently accept trailing or leading garbage around an
		// otherwise well-formed value.
		{name: "trailing content after a valid value", duration: "14h 2m and then some"},
		{name: "leading content before a valid value", duration: "prefix 14h 2m"},
		{name: "double space between components", duration: "14h  2m"},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			raw := []byte(`{"type":"FeatureCollection","features":[{"type":"Feature","properties":{"days":[{"timePeriod":{"begin":{"timeInstant":"2026-03-07T00:00:00+00:00"}},"variables":[{"name":"solar","sunrise":"2026-03-07T07:28:18+00:00","midday":"2026-03-07T14:29:32+00:00","sunset":"2026-03-07T21:30:46+00:00","duration":"` + testCase.duration + `"}]}]}}]}`)
			batch := SolarBatch{FirstPointIndex: 0, PointCount: 1, RawResponse: raw}

			days, absences, err := NormalizeSolar(batch, []Point{{Longitude: -8, Latitude: 42}})
			if err != nil {
				t.Fatalf("NormalizeSolar: %v", err)
			}
			if len(days) != 0 {
				t.Fatalf("expected no surviving day, got %+v", days)
			}
			assertSingleSolarAbsence(t, absences, forecast.CauseNormalizationRejected, detailInvalidDuration)
		})
	}
}

// TestNormalizeSolarMixedFixturePreservesValidSiblings is the cross-cutting
// proof, matching TestNormalizeNumericMixedFixturePreservesValidSiblings's
// pattern: one response combining a whole-point provider error, a
// missing-variable absence and a malformed-timestamp rejection must still
// normalize every unaffected sibling day, each absence tagged with the right
// cause.
func TestNormalizeSolarMixedFixturePreservesValidSiblings(t *testing.T) {
	raw, err := os.ReadFile("testdata/solar-mixed.json")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	batch := SolarBatch{FirstPointIndex: 0, PointCount: 2, RawResponse: raw}
	points := []Point{{Longitude: -8.5, Latitude: 43.2}, {Longitude: -8.6, Latitude: 43.3}}

	days, absences, err := NormalizeSolar(batch, points)
	if err != nil {
		t.Fatalf("NormalizeSolar: %v", err)
	}

	if len(days) != 1 || days[0].Date != (forecast.CivilDate{Year: 2026, Month: 3, Day: 7}) {
		t.Fatalf("expected exactly the valid day to survive, got %+v", days)
	}

	byCause := map[forecast.AbsenceCause]int{}
	for _, absence := range absences {
		byCause[absence.Cause]++
	}
	wantCauses := map[forecast.AbsenceCause]int{
		forecast.CauseSourceAbsent:          1, // point[0]'s day with no solar variable
		forecast.CauseNormalizationRejected: 1, // point[0]'s day with a malformed sunset
		forecast.CauseTargetError:           1, // point[1]'s provider exception
	}
	if len(absences) != 3 {
		t.Fatalf("expected 3 absences total, got %d: %+v", len(absences), absences)
	}
	for cause, want := range wantCauses {
		if byCause[cause] != want {
			t.Errorf("absences with cause %q = %d, want %d", cause, byCause[cause], want)
		}
	}
}

func TestNormalizeSolarAcceptsHourOnlyTimezoneOffsets(t *testing.T) {
	raw := []byte(`{"type":"FeatureCollection","features":[{"type":"Feature","properties":{"days":[{"timePeriod":{"begin":{"timeInstant":"2026-12-19T01:00:00+01"}},"variables":[{"name":"solar","sunrise":"2026-12-19T08:55:00+01","midday":"2026-12-19T13:20:00+01","sunset":"2026-12-19T17:50:00+01","duration":"8h 55m"}]}]}}]}`)
	batch := SolarBatch{FirstPointIndex: 0, PointCount: 1, RawResponse: raw}

	days, absences, err := NormalizeSolar(batch, []Point{{Longitude: -8, Latitude: 42}})
	if err != nil {
		t.Fatalf("NormalizeSolar: %v", err)
	}
	if len(absences) != 0 {
		t.Fatalf("expected no absences, got %+v", absences)
	}
	if len(days) != 1 {
		t.Fatalf("expected 1 solar day, got %+v", days)
	}
	day := days[0]
	wantDate := forecast.CivilDate{Year: 2026, Month: 12, Day: 19}
	if day.Date != wantDate {
		t.Fatalf("day.Date = %+v, want %+v", day.Date, wantDate)
	}
	if want := time.Date(2026, 12, 19, 7, 55, 0, 0, time.UTC); !day.Sunrise.Equal(want) {
		t.Errorf("Sunrise = %s, want %s", day.Sunrise, want)
	}
	if want := time.Date(2026, 12, 19, 12, 20, 0, 0, time.UTC); !day.SolarNoon.Equal(want) {
		t.Errorf("SolarNoon = %s, want %s", day.SolarNoon, want)
	}
	if want := time.Date(2026, 12, 19, 16, 50, 0, 0, time.UTC); !day.Sunset.Equal(want) {
		t.Errorf("Sunset = %s, want %s", day.Sunset, want)
	}
}
