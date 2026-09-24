package ingestion

import (
	"strings"
	"testing"
	"time"
)

// completeNumericForecast has one valid value, sky condition and absence,
// all for boundaryPoint.
func completeNumericForecast() NumericForecast {
	response := validNumericForecast()
	response.SkyConditions = []SkyCondition{{
		Model: response.Model, Grid: response.Grid, ModelRun: response.ModelRun,
		ValidInstant: response.ModelRun.Add(time.Hour), Code: "SUNNY",
		RequestedPoint: boundaryPoint, EffectivePoint: boundaryPoint,
		Provenance: Provenance{SourceField: "sky_state", SourceVersion: "meteosix_v5"},
	}}
	response.Absences = []NumericAbsence{{Cause: CauseSourceAbsent, SourceField: "wind", RequestedPoint: boundaryPoint, ValidInstant: response.ModelRun.Add(time.Hour)}}
	return response
}

// TestValidateNumericForecastChecksEveryField rejects each inconsistent
// response field with its own reason and accepts a complete response and a
// wholly absent one.
func TestValidateNumericForecastChecksEveryField(t *testing.T) {
	other := Point{Longitude: -8.6, Latitude: 43.3}
	cases := []struct {
		name   string
		mutate func(*NumericForecast)
		want   string
	}{
		{"blank model", func(r *NumericForecast) { r.Model = "" }, "incomplete run identity"},
		{"blank grid", func(r *NumericForecast) { r.Grid = "" }, "incomplete run identity"},
		{"empty raw body", func(r *NumericForecast) { r.RawResponse = nil }, "empty raw body"},
		{"nothing to archive", func(r *NumericForecast) { r.Values, r.SkyConditions, r.Absences = nil, nil, nil }, "has no values"},
		{"values without run", func(r *NumericForecast) { r.SkyConditions = nil; r.ModelRun = time.Time{} }, "incomplete run identity"},
		{"sky conditions without run", func(r *NumericForecast) { r.Values = nil; r.ModelRun = time.Time{} }, "incomplete run identity"},
		{"value model", func(r *NumericForecast) { r.Values[0].Model = "other" }, "numeric value has inconsistent run identity"},
		{"value grid", func(r *NumericForecast) { r.Values[0].Grid = "other" }, "numeric value has inconsistent run identity"},
		{"value run", func(r *NumericForecast) { r.Values[0].ModelRun = r.ModelRun.Add(time.Hour) }, "numeric value has inconsistent run identity"},
		{"value point", func(r *NumericForecast) { r.Values[0].RequestedPoint = other }, "numeric value has inconsistent requested point"},
		{"invalid value", func(r *NumericForecast) { r.Values[0].Unit = "" }, "unit must not be blank"},
		{"sky model", func(r *NumericForecast) { r.SkyConditions[0].Model = "other" }, "sky condition has inconsistent run identity"},
		{"sky grid", func(r *NumericForecast) { r.SkyConditions[0].Grid = "other" }, "sky condition has inconsistent run identity"},
		{"sky run", func(r *NumericForecast) { r.SkyConditions[0].ModelRun = r.ModelRun.Add(time.Hour) }, "sky condition has inconsistent run identity"},
		{"sky point", func(r *NumericForecast) { r.SkyConditions[0].RequestedPoint = other }, "sky condition has inconsistent requested point"},
		{"invalid sky condition", func(r *NumericForecast) { r.SkyConditions[0].Code = "" }, "code must not be blank"},
		{"absence point", func(r *NumericForecast) { r.Absences[0].RequestedPoint = other }, "absence has inconsistent requested point"},
		{"invalid absence", func(r *NumericForecast) { r.Absences[0].Cause = "secret" }, "absence cause is not recognized"},
		{"complete", func(*NumericForecast) {}, ""},
		{"wholly absent", func(r *NumericForecast) { r.Values, r.SkyConditions, r.ModelRun = nil, nil, time.Time{} }, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			response := completeNumericForecast()
			tc.mutate(&response)
			err := validateNumericForecast(response, boundaryPoint)
			if tc.want == "" {
				if err != nil {
					t.Fatalf("expected a valid response, got %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("expected error containing %q, got %v", tc.want, err)
			}
		})
	}
}
