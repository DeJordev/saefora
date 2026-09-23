package meteosix

import (
	"context"
	"net/http"
	"net/http/httptest"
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

func TestNumericProviderFetchPointNumericRequestsOnlyPointVariables(t *testing.T) {
	var gotVariables string
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		gotVariables = request.URL.Query().Get("variables")
		writer.Header().Set("Content-Type", "application/json")
		_, _ = writer.Write([]byte(`{"type":"FeatureCollection","features":[{"type":"Feature","geometry":null,"properties":null,"exception":{"code":"216","message":"unavailable"}}]}`))
	}))
	t.Cleanup(server.Close)
	client, err := NewClient(server.URL+numericPath, server.URL+solarPath, newTestHTTPClient(server.Client().Transport), apiKeyForTest())
	if err != nil {
		t.Fatalf("construct client: %v", err)
	}

	_, err = NewNumericProvider(client).FetchPointNumeric(context.Background(), forecast.Point{Longitude: -8, Latitude: 42})
	if err != nil {
		t.Fatalf("fetch point numeric forecast: %v", err)
	}
	if gotVariables != "temperature,precipitation_amount,wind,snow_level" {
		t.Fatalf("expected the point variable set, got %q", gotVariables)
	}
}
