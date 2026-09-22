package meteosix

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/DeJordev/saefora/internal/forecast"
)

// TestSolarProviderFetchesAndNormalizes proves SolarProvider forwards the
// caller's point/date range to the client unchanged and returns
// NormalizeSolar's own output for the response.
func TestSolarProviderFetchesAndNormalizes(t *testing.T) {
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
						}
					]
				}
			}
		]
	}`

	var gotQuery url.Values
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		gotQuery = request.URL.Query()
		writer.Header().Set("Content-Type", "application/json")
		if _, err := writer.Write([]byte(body)); err != nil {
			t.Errorf("write body: %v", err)
		}
	}))
	defer server.Close()

	client, err := NewClient(server.URL+numericPath, server.URL+solarPath, newTestHTTPClient(server.Client().Transport), apiKeyForTest())
	if err != nil {
		t.Fatalf("construct client: %v", err)
	}
	provider := NewSolarProvider(client)

	point := forecast.Point{Longitude: -8, Latitude: 42}
	startDate := forecast.CivilDate{Year: 2026, Month: 3, Day: 7}
	endDate := forecast.CivilDate{Year: 2026, Month: 3, Day: 9}

	days, absences, err := provider.FetchSolar(context.Background(), point, startDate, endDate)
	if err != nil {
		t.Fatalf("fetch solar: %v", err)
	}
	if len(absences) != 0 {
		t.Fatalf("expected no absences, got %v", absences)
	}
	if len(days) != 1 {
		t.Fatalf("expected 1 solar day, got %d", len(days))
	}
	want := forecast.SolarDay{
		Point:      point,
		Date:       forecast.CivilDate{Year: 2026, Month: 3, Day: 7},
		Sunrise:    mustParseUTC(t, "2026-03-07T07:28:18+00:00"),
		SolarNoon:  mustParseUTC(t, "2026-03-07T14:29:32+00:00"),
		Sunset:     mustParseUTC(t, "2026-03-07T21:30:46+00:00"),
		Duration:   14*time.Hour + 2*time.Minute,
		Provenance: forecast.Provenance{SourceField: "solar", SourceVersion: sourceContractVersion},
	}
	if days[0] != want {
		t.Fatalf("got day %+v, want %+v", days[0], want)
	}

	if got := gotQuery.Get("coords"); got != "-8,42" {
		t.Errorf("expected coords -8,42, got %q", got)
	}
	if got := gotQuery.Get("startTime"); got != "2026-03-07T00:00:00" {
		t.Errorf("expected startTime 2026-03-07T00:00:00, got %q", got)
	}
	if got := gotQuery.Get("endTime"); got != "2026-03-09T00:00:00" {
		t.Errorf("expected endTime 2026-03-09T00:00:00, got %q", got)
	}
}

func TestSolarProviderRejectsUnconfiguredProvider(t *testing.T) {
	var provider *SolarProvider
	if _, _, err := provider.FetchSolar(context.Background(), forecast.Point{Longitude: -8, Latitude: 42}, forecast.CivilDate{Year: 2026, Month: 3, Day: 7}, forecast.CivilDate{Year: 2026, Month: 3, Day: 7}); err == nil {
		t.Fatal("expected an unconfigured provider to fail")
	}
}
