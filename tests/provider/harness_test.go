package provider

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

const (
	sentinelKey = "sentinel-live-key-4f2a"
	// providerSentinel stands for provider-supplied text that the output must
	// never echo, such as an exception code or an unrecognized field name.
	providerSentinel = "provider-sentinel-text"
)

var fixedNow = time.Date(2026, time.September, 24, 9, 0, 0, 0, time.UTC)

func TestRun(t *testing.T) {
	tests := []struct {
		name        string
		key         string
		keySet      bool
		provider    providerFixture
		wantOutcome Outcome
		wantFailure string
		wantHits    int32
		wantSummary []string
	}{
		{name: "missing key skips", wantOutcome: OutcomeSkipped},
		{name: "blank key skips", key: "  ", keySet: true, wantOutcome: OutcomeSkipped},
		{
			name: "complete responses pass", key: sentinelKey, keySet: true,
			wantOutcome: OutcomePass, wantHits: 2,
			wantSummary: []string{
				"outcome=pass", "numeric_status=ok", "solar_status=ok", "model=WRF", "grid=1km",
				"model_run=2026-09-24T00:00:00Z", "first_valid=2026-09-24T01:00:00Z",
				"last_valid=2026-09-24T04:00:00Z", "horizon_hours=4", "step_hours=1",
				"values_by_variable=air_pressure_at_sea_level:4,cloud_area_fraction:4,precipitation_amount:4,relative_humidity:4,sky_state:4,snow_level:4,temperature:4,wind:8",
				"absences_by_cause=-", "effective_offset_m=0", "solar_days=2", "solar_absences=0", "retries=0", "duration_ms=0",
			},
		},
		{
			name: "authentication rejection fails safely", key: sentinelKey, keySet: true,
			provider:    providerFixture{numericStatus: http.StatusUnauthorized, solarStatus: http.StatusUnauthorized},
			wantOutcome: OutcomeFail, wantHits: 2, wantFailure: "numeric request failed",
			wantSummary: []string{"numeric_status=failed:http_status/401", "solar_status=failed:http_status/401"},
		},
		{
			name: "source absence is counted, not failed", key: sentinelKey, keySet: true,
			provider:    providerFixture{solar: solarFixture{sourceAbsentOn: "2026-09-25"}},
			wantOutcome: OutcomePass, wantHits: 2,
			wantSummary: []string{"solar_days=1", "solar_absences=1"},
		},
		{
			name: "missing core field fails", key: sentinelKey, keySet: true,
			provider:    providerFixture{numeric: numericFixture{omitField: "snow_level"}},
			wantOutcome: OutcomeFail, wantHits: 2, wantFailure: "source field snow_level missing",
		},
		{
			name: "non-WRF block fails as rejected", key: sentinelKey, keySet: true,
			provider:    providerFixture{numeric: numericFixture{model: "ARPEGE"}},
			wantOutcome: OutcomeFail, wantHits: 2, wantFailure: "normalization_rejected",
			wantSummary: []string{"absences_by_cause=normalization_rejected:8"},
		},
		{
			name: "rejected unrecognized field fails without its name", key: sentinelKey, keySet: true,
			provider:    providerFixture{numeric: numericFixture{model: "ARPEGE", extraField: providerSentinel}},
			wantOutcome: OutcomeFail, wantHits: 2, wantFailure: "numeric normalization_rejected unrecognized (invalid_model_grid)",
		},
		{
			name: "non-UTC instants fail", key: sentinelKey, keySet: true,
			provider:    providerFixture{numeric: numericFixture{offset: time.FixedZone("CEST", 2*60*60)}},
			wantOutcome: OutcomeFail, wantHits: 2, wantFailure: "not UTC",
		},
		{
			name: "divergent model runs fail", key: sentinelKey, keySet: true,
			provider:    providerFixture{numeric: numericFixture{divergentRun: true}},
			wantOutcome: OutcomeFail, wantHits: 2, wantFailure: "numeric request failed",
			wantSummary: []string{"numeric_status=failed:normalization"},
		},
		{
			name: "far effective point fails", key: sentinelKey, keySet: true,
			provider:    providerFixture{numeric: numericFixture{effectiveDLat: 0.02}},
			wantOutcome: OutcomeFail, wantHits: 2, wantFailure: "exceeds 1000 m",
			wantSummary: []string{"effective_offset_m=2220"},
		},
		{
			name: "near effective point passes", key: sentinelKey, keySet: true,
			provider:    providerFixture{numeric: numericFixture{effectiveDLat: 0.004}},
			wantOutcome: OutcomePass, wantHits: 2,
			wantSummary: []string{"effective_offset_m=440"},
		},
		{
			name: "numeric target error fails", key: sentinelKey, keySet: true,
			provider:    providerFixture{numeric: numericFixture{exceptionCode: providerSentinel}},
			wantOutcome: OutcomeFail, wantHits: 2, wantFailure: "target_error",
		},
		{
			name: "unexplained missing solar day fails", key: sentinelKey, keySet: true,
			provider:    providerFixture{solar: solarFixture{omitTomorrow: true}},
			wantOutcome: OutcomeFail, wantHits: 2, wantFailure: "solar day 2026-09-25 missing",
		},
		{
			name: "rejected solar day fails", key: sentinelKey, keySet: true,
			provider:    providerFixture{solar: solarFixture{badDuration: true}},
			wantOutcome: OutcomeFail, wantHits: 2, wantFailure: "solar normalization_rejected",
		},
		{
			name: "solar target error fails", key: sentinelKey, keySet: true,
			provider:    providerFixture{solar: solarFixture{exceptionCode: providerSentinel}},
			wantOutcome: OutcomeFail, wantHits: 2, wantFailure: "solar target_error",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			provider := &fakeProvider{providerFixture: tt.provider}
			server := httptest.NewServer(provider)
			t.Cleanup(server.Close)

			result := Run(context.Background(), Options{
				Lookup: func(name string) (string, bool) {
					if name != KeyVariable {
						return "", false
					}
					return tt.key, tt.keySet
				},
				Endpoints: Endpoints{
					Numeric: server.URL + "/apiv5/getNumericForecastInfo",
					Solar:   server.URL + "/apiv5/getSolarInfo",
				},
				HTTPClient: &http.Client{Timeout: 5 * time.Second},
				Now:        func() time.Time { return fixedNow },
			})

			if result.Outcome != tt.wantOutcome {
				t.Fatalf("Outcome = %q, want %q (failure %q)", result.Outcome, tt.wantOutcome, result.Failure)
			}
			if got := provider.hits.Load(); got != tt.wantHits {
				t.Fatalf("provider hits = %d, want %d", got, tt.wantHits)
			}
			if !strings.Contains(result.Failure, tt.wantFailure) {
				t.Fatalf("Failure = %q, want it to contain %q", result.Failure, tt.wantFailure)
			}
			if tt.wantFailure == "" && result.Failure != "" {
				t.Fatalf("Failure = %q, want none", result.Failure)
			}
			rendered := result.Summary.String()
			for _, want := range tt.wantSummary {
				if !strings.Contains(rendered, want) {
					t.Errorf("summary %q does not contain %q", rendered, want)
				}
			}
			assertRedacted(t, rendered+"\n"+result.Failure, server.URL)
		})
	}
}

func TestSummaryHasExactlyTheAllowlistedFields(t *testing.T) {
	want := []string{
		"outcome", "numeric_status", "solar_status", "model", "grid", "model_run",
		"first_valid", "last_valid", "horizon_hours", "step_hours", "values_by_variable",
		"absences_by_cause", "effective_offset_m", "solar_days", "solar_absences",
		"retries", "duration_ms",
	}
	fields := strings.Fields(Summary{}.String())
	if len(fields) != len(want) {
		t.Fatalf("summary fields = %q, want keys %q", fields, want)
	}
	for i, field := range fields {
		key, _, _ := strings.Cut(field, "=")
		if key != want[i] {
			t.Fatalf("field %d key = %q, want %q", i, key, want[i])
		}
	}
}

func TestStepReportsIrregularSpacing(t *testing.T) {
	instants := []time.Time{fixedNow, fixedNow.Add(time.Hour), fixedNow.Add(3 * time.Hour)}
	if got := stepHours(instants); got != "irregular" {
		t.Fatalf("stepHours = %q, want irregular", got)
	}
}

// TestGatesNeverRunTheLiveTag keeps the smoke out of every Make target and
// workflow: only a person with a local key invokes it.
func TestGatesNeverRunTheLiveTag(t *testing.T) {
	sources := []string{filepath.Join("..", "..", "Makefile")}
	workflows, err := filepath.Glob(filepath.Join("..", "..", ".github", "workflows", "*.yml"))
	if err != nil {
		t.Fatal(err)
	}
	if len(workflows) == 0 {
		t.Fatal("no workflow found; the guard would prove nothing")
	}
	sources = append(sources, workflows...)

	liveTag := regexp.MustCompile(`-tags[= ]+\S*\blive\b`)
	for _, source := range sources {
		content, err := os.ReadFile(source)
		if err != nil {
			t.Fatal(err)
		}
		if liveTag.Match(content) {
			t.Errorf("%s invokes the live build tag", source)
		}
	}
}

func assertRedacted(t *testing.T, output, serverURL string) {
	t.Helper()
	forbidden := []string{
		sentinelKey, providerSentinel, "API_KEY", "apiKey", serverURL, "127.0.0.1", "coords",
		"8.5446", "42.8806", "8.544", "42.880", "8.54", "42.88",
	}
	for _, value := range forbidden {
		if strings.Contains(output, value) {
			t.Errorf("output leaks %q: %q", value, output)
		}
	}
}
