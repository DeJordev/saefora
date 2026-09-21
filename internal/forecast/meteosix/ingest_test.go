package meteosix

import (
	"context"
	"testing"

	"github.com/DeJordev/saefora/internal/forecast"
)

// TestNumericProviderFetchNumericReturnsAbsencesInsteadOfFailing proves the
// FC-16 relaxation: a response that is entirely a documented per-point
// exception (target_error) no longer fails FetchNumeric. It succeeds with
// one absence, the fixed WRF/1 km request identity, and a zero (unknown)
// ModelRun, since no value or sky condition ever confirmed one.
func TestNumericProviderFetchNumericReturnsAbsencesInsteadOfFailing(t *testing.T) {
	body := `{"type":"FeatureCollection","features":[` +
		`{"type":"Feature","geometry":null,"properties":null,"exception":{"code":"216","message":"O punto indicado cae fora dos limites"}}` +
		`]}`
	client := newEnvelopeClient(t, body, "application/json")
	provider := NewNumericProvider(client)

	result, err := provider.FetchNumeric(context.Background(), forecast.Point{Longitude: -8, Latitude: 42})
	if err != nil {
		t.Fatalf("expected an entirely-absent response to succeed, got %v", err)
	}
	if result.Model != wrfModel || result.Grid != wrf1KmGrid {
		t.Fatalf("expected the fixed WRF/1km request identity, got %s/%s", result.Model, result.Grid)
	}
	if !result.ModelRun.IsZero() {
		t.Fatalf("expected a zero (unknown) model run, got %v", result.ModelRun)
	}
	if len(result.Values) != 0 || len(result.SkyConditions) != 0 {
		t.Fatalf("expected no values or sky conditions, got %d/%d", len(result.Values), len(result.SkyConditions))
	}
	if len(result.Absences) != 1 || result.Absences[0].Cause != forecast.CauseTargetError || result.Absences[0].Detail != "216" {
		t.Fatalf("expected one target_error absence with the provider's short code, got %+v", result.Absences)
	}
}
