package meteosix

import (
	"context"
	"errors"
	"math"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func assertSolarErrorKind(t *testing.T, err error, want ErrorKind) {
	t.Helper()

	var solarError *ProviderError
	if !errors.As(err, &solarError) {
		t.Fatalf("expected ProviderError, got %T", err)
	}
	if solarError.Kind != want {
		t.Errorf("expected kind %q, got %q", want, solarError.Kind)
	}
}

// validSolarRequestForTest is the smallest valid request, used where a case
// exercises response or transport handling rather than request construction.
func validSolarRequestForTest() SolarRequest {
	return SolarRequest{
		Points:    []Point{{Longitude: -8, Latitude: 42}},
		StartDate: CivilDate{Year: 2026, Month: 3, Day: 7},
		EndDate:   CivilDate{Year: 2026, Month: 3, Day: 9},
	}
}

func TestSolarClientRejectsInvalidInput(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		requests.Add(1)
	}))
	defer server.Close()

	validClient, err := NewClient(server.URL+numericPath, server.URL+solarPath, newTestHTTPClient(server.Client().Transport), apiKeyForTest())
	if err != nil {
		t.Fatalf("construct valid client: %v", err)
	}

	validRequest := validSolarRequestForTest()
	requestCases := []struct {
		name    string
		context context.Context
		request SolarRequest
	}{
		{"nil context", nil, validRequest},
		{"no points", context.Background(), SolarRequest{StartDate: validRequest.StartDate, EndDate: validRequest.EndDate}},
		{"not a number longitude", context.Background(), SolarRequest{Points: []Point{{Longitude: math.NaN(), Latitude: 42}}, StartDate: validRequest.StartDate, EndDate: validRequest.EndDate}},
		{"infinite latitude", context.Background(), SolarRequest{Points: []Point{{Longitude: -8, Latitude: math.Inf(1)}}, StartDate: validRequest.StartDate, EndDate: validRequest.EndDate}},
		{"longitude below WGS 84 range", context.Background(), SolarRequest{Points: []Point{{Longitude: -180.1, Latitude: 42}}, StartDate: validRequest.StartDate, EndDate: validRequest.EndDate}},
		{"latitude above WGS 84 range", context.Background(), SolarRequest{Points: []Point{{Longitude: -8, Latitude: 90.1}}, StartDate: validRequest.StartDate, EndDate: validRequest.EndDate}},
		{"zero-value start date", context.Background(), SolarRequest{Points: validRequest.Points, EndDate: validRequest.EndDate}},
		{"zero-value end date", context.Background(), SolarRequest{Points: validRequest.Points, StartDate: validRequest.StartDate}},
		{"non-existent start date", context.Background(), SolarRequest{Points: validRequest.Points, StartDate: CivilDate{Year: 2026, Month: 2, Day: 30}, EndDate: validRequest.EndDate}},
		{"non-existent end date", context.Background(), SolarRequest{Points: validRequest.Points, StartDate: validRequest.StartDate, EndDate: CivilDate{Year: 2026, Month: 13, Day: 1}}},
		{"end date before start date", context.Background(), SolarRequest{Points: validRequest.Points, StartDate: CivilDate{Year: 2026, Month: 3, Day: 9}, EndDate: CivilDate{Year: 2026, Month: 3, Day: 7}}},
	}

	for _, testCase := range requestCases {
		t.Run(testCase.name, func(t *testing.T) {
			_, err := validClient.FetchSolar(testCase.context, testCase.request)
			assertSolarErrorKind(t, err, ErrorInvalidInput)
		})
	}

	if got := requests.Load(); got != 0 {
		t.Errorf("expected invalid input to make no requests, got %d", got)
	}
}
