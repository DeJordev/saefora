package meteosix

import (
	"testing"
	"time"

	"github.com/DeJordev/saefora/internal/forecast"
)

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
