package meteosix

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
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

// solarQueryExpectation is the exact positional wire content one solar
// request must carry for its caller-ordered points and civil-date range.
type solarQueryExpectation struct {
	coords    string
	startTime string
	endTime   string
}

func assertSolarRequest(t *testing.T, request *http.Request, want solarQueryExpectation) {
	t.Helper()

	if request.Method != http.MethodGet {
		t.Errorf("expected GET, got %s", request.Method)
	}
	if request.URL.Path != solarPath {
		t.Errorf("expected path %q, got %q", solarPath, request.URL.Path)
	}
	if got := request.Header.Get("Accept"); got != "application/json" {
		t.Errorf("expected Accept application/json, got %q", got)
	}
	if got := request.Header.Get("User-Agent"); got != "saefora" {
		t.Errorf("expected User-Agent saefora, got %q", got)
	}

	query := request.URL.Query()
	for key, wantValue := range map[string]string{
		"coords":           want.coords,
		"startTime":        want.startTime,
		"endTime":          want.endTime,
		"tz":               "UTC",
		"CRS":              "EPSG:4326",
		"format":           "application/json",
		"exceptionsFormat": "application/json",
	} {
		if got := query.Get(key); got != wantValue {
			t.Errorf("query parameter %s: expected %q, got %q", key, wantValue, got)
		}
	}
	if query.Get("API_KEY") != apiKeyForTest().Reveal() {
		t.Error("expected an API key query parameter carrying the configured value")
	}

	for _, forbidden := range []string{"variables", "models", "grids", "autoAdjustPosition", "autoAdjustPostion", "locationIds", "units", "lang"} {
		if query.Has(forbidden) {
			t.Errorf("unexpected query parameter %q", forbidden)
		}
	}
	assertAuthenticationStaysOutOfHeaders(t, request)
}

func TestSolarClientFetchesOneBatch(t *testing.T) {
	fixture, err := os.ReadFile("testdata/solar.json")
	if err != nil {
		t.Fatalf("read solar fixture: %v", err)
	}

	testCases := []struct {
		name    string
		request SolarRequest
		want    solarQueryExpectation
	}{
		{
			name: "one point and a single-day range",
			request: SolarRequest{
				Points:    []Point{{Longitude: -8, Latitude: 42}},
				StartDate: CivilDate{Year: 2026, Month: 3, Day: 7},
				EndDate:   CivilDate{Year: 2026, Month: 3, Day: 7},
			},
			want: solarQueryExpectation{coords: "-8,42", startTime: "2026-03-07T00:00:00", endTime: "2026-03-07T00:00:00"},
		},
		{
			name: "ordered points and a multi-day range",
			request: SolarRequest{
				Points:    []Point{{Longitude: -8, Latitude: 42}, {Longitude: -8.25, Latitude: 42.5}},
				StartDate: CivilDate{Year: 2026, Month: 3, Day: 7},
				EndDate:   CivilDate{Year: 2026, Month: 3, Day: 9},
			},
			want: solarQueryExpectation{coords: "-8,42;-8.25,42.5", startTime: "2026-03-07T00:00:00", endTime: "2026-03-09T00:00:00"},
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			var requests atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
				requests.Add(1)
				assertSolarRequest(t, request, testCase.want)

				writer.Header().Set("Content-Type", "application/json")
				if _, err := writer.Write(fixture); err != nil {
					t.Errorf("write fixture: %v", err)
				}
			}))
			defer server.Close()

			client, err := NewClient(server.URL+numericPath, server.URL+solarPath, newTestHTTPClient(server.Client().Transport), apiKeyForTest())
			if err != nil {
				t.Fatalf("construct client: %v", err)
			}
			pointsBefore := append([]Point(nil), testCase.request.Points...)

			batches, err := client.FetchSolar(context.Background(), testCase.request)
			if err != nil {
				t.Fatalf("fetch solar information: %v", err)
			}
			if got := requests.Load(); got != 1 {
				t.Errorf("expected exactly one request, got %d", got)
			}
			if !reflect.DeepEqual(testCase.request.Points, pointsBefore) {
				t.Error("FetchSolar mutated caller-owned points slice")
			}
			assertSingleSolarBatch(t, batches, len(testCase.request.Points), fixture)
		})
	}
}

// assertSingleSolarBatch checks one solar batch covers all pointCount points
// and holds fixture verbatim.
func assertSingleSolarBatch(t *testing.T, batches []SolarBatch, pointCount int, fixture []byte) {
	t.Helper()
	if len(batches) != 1 {
		t.Fatalf("expected one batch, got %d", len(batches))
	}
	if batches[0].FirstPointIndex != 0 || batches[0].PointCount != pointCount {
		t.Errorf("unexpected batch range: first=%d count=%d", batches[0].FirstPointIndex, batches[0].PointCount)
	}
	if !bytes.Equal(batches[0].RawResponse, fixture) {
		t.Error("raw response did not match the fixture exactly")
	}
}

func TestSolarClientKeepsCredentialOutOfTransportError(t *testing.T) {
	endpoint := "https://provider.example" + solarPath
	client, err := NewClient(testEndpoint, endpoint, newTestHTTPClient(roundTripFunc(func(request *http.Request) (*http.Response, error) {
		return nil, fmt.Errorf("connection failed for %s", request.URL.String())
	})), apiKeyForTest())
	if err != nil {
		t.Fatalf("construct client: %v", err)
	}
	client.sleep = noWaitSleep

	_, err = client.FetchSolar(context.Background(), validSolarRequestForTest())
	assertSolarErrorKind(t, err, ErrorTransport)

	for current := err; current != nil; current = errors.Unwrap(current) {
		rendered := current.Error()
		for _, sensitive := range []string{apiKeyForTest().Reveal(), endpoint, "API_KEY"} {
			if strings.Contains(rendered, sensitive) {
				t.Error("transport error disclosed sensitive request information")
			}
		}
	}
}
