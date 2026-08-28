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
	"time"

	forecastconfig "github.com/DeJordev/saefora/internal/forecast/config"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(request *http.Request) (*http.Response, error) {
	return f(request)
}

func apiKeyForTest() forecastconfig.APIKey {
	return forecastconfig.APIKey(strings.Join([]string{"example", "meteosix", "key"}, "-"))
}

func newTestHTTPClient(transport http.RoundTripper) *http.Client {
	return &http.Client{Transport: transport, Timeout: time.Second}
}

// pointsForTest returns count identical valid Galician points, so a case can
// exercise a count boundary without describing distinct coordinates.
func pointsForTest(count int) []Point {
	points := make([]Point, count)
	for index := range points {
		points[index] = Point{Longitude: -8, Latitude: 42}
	}

	return points
}

func assertNumericErrorKind(t *testing.T, err error, want NumericErrorKind) {
	t.Helper()

	var numericError *NumericError
	if !errors.As(err, &numericError) {
		t.Fatalf("expected NumericError, got %T", err)
	}
	if numericError.Kind != want {
		t.Errorf("expected kind %q, got %q", want, numericError.Kind)
	}
}

func TestNumericClientRejectsInvalidInput(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		requests.Add(1)
	}))
	defer server.Close()

	validClient, err := NewClient(server.URL+numericPath, newTestHTTPClient(server.Client().Transport), apiKeyForTest())
	if err != nil {
		t.Fatalf("construct valid client: %v", err)
	}

	constructorCases := []struct {
		name       string
		endpoint   string
		httpClient *http.Client
		apiKey     forecastconfig.APIKey
	}{
		{"empty endpoint", "", newTestHTTPClient(nil), apiKeyForTest()},
		{"relative endpoint", numericPath, newTestHTTPClient(nil), apiKeyForTest()},
		{"unparsable endpoint", "https://%zz.example" + numericPath, newTestHTTPClient(nil), apiKeyForTest()},
		{"endpoint with an unsupported scheme", "ftp://example.com" + numericPath, newTestHTTPClient(nil), apiKeyForTest()},
		{"public HTTP endpoint", "http://example.com" + numericPath, newTestHTTPClient(nil), apiKeyForTest()},
		{"endpoint with user info", "https://user@example.com" + numericPath, newTestHTTPClient(nil), apiKeyForTest()},
		{"endpoint with query", "https://example.com" + numericPath + "?format=application/json", newTestHTTPClient(nil), apiKeyForTest()},
		{"endpoint with fragment", "https://example.com" + numericPath + "#fragment", newTestHTTPClient(nil), apiKeyForTest()},
		{"wrong endpoint path", "https://example.com/apiv5/getSolarInfo", newTestHTTPClient(nil), apiKeyForTest()},
		{"nil HTTP client", "https://example.com" + numericPath, nil, apiKeyForTest()},
		{"HTTP client without timeout", "https://example.com" + numericPath, &http.Client{}, apiKeyForTest()},
		{"blank API key", "https://example.com" + numericPath, newTestHTTPClient(nil), forecastconfig.APIKey(" \t\n")},
	}

	for _, testCase := range constructorCases {
		t.Run(testCase.name, func(t *testing.T) {
			_, err := NewClient(testCase.endpoint, testCase.httpClient, testCase.apiKey)
			assertNumericErrorKind(t, err, NumericErrorInvalidInput)
		})
	}

	validRequest := NumericRequest{
		Points:    []Point{{Longitude: -8.0, Latitude: 42.0}},
		Variables: []Variable{"temperature"},
	}
	requestCases := []struct {
		name    string
		context context.Context
		request NumericRequest
	}{
		{"nil context", nil, validRequest},
		{"no points", context.Background(), NumericRequest{Variables: validRequest.Variables}},
		{"not a number longitude", context.Background(), NumericRequest{Points: []Point{{Longitude: math.NaN(), Latitude: 42}}, Variables: validRequest.Variables}},
		{"infinite latitude", context.Background(), NumericRequest{Points: []Point{{Longitude: -8, Latitude: math.Inf(1)}}, Variables: validRequest.Variables}},
		{"longitude below WGS 84 range", context.Background(), NumericRequest{Points: []Point{{Longitude: -180.1, Latitude: 42}}, Variables: validRequest.Variables}},
		{"latitude above WGS 84 range", context.Background(), NumericRequest{Points: []Point{{Longitude: -8, Latitude: 90.1}}, Variables: validRequest.Variables}},
		{"no variables", context.Background(), NumericRequest{Points: validRequest.Points}},
		{"unknown variable", context.Background(), NumericRequest{Points: validRequest.Points, Variables: []Variable{"unknown"}}},
		{"duplicate variable", context.Background(), NumericRequest{Points: validRequest.Points, Variables: []Variable{"temperature", "temperature"}}},
		{"more points than one batch", context.Background(), NumericRequest{Points: pointsForTest(maximumBatchSize + 1), Variables: validRequest.Variables}},
	}

	for _, testCase := range requestCases {
		t.Run(testCase.name, func(t *testing.T) {
			_, err := validClient.FetchNumeric(testCase.context, testCase.request)
			assertNumericErrorKind(t, err, NumericErrorInvalidInput)
		})
	}

	if got := requests.Load(); got != 0 {
		t.Errorf("expected invalid input to make no requests, got %d", got)
	}
}

// numericQueryExpectation is the exact positional wire content one request
// must carry for its caller-ordered points and variables.
type numericQueryExpectation struct {
	coords    string
	variables string
	models    string
	grids     string
}

func assertNumericRequest(t *testing.T, request *http.Request, want numericQueryExpectation) {
	t.Helper()

	if request.Method != http.MethodGet {
		t.Errorf("expected GET, got %s", request.Method)
	}
	if request.URL.Path != numericPath {
		t.Errorf("expected path %q, got %q", numericPath, request.URL.Path)
	}
	if got := request.Header.Get("Accept"); got != "application/json" {
		t.Errorf("expected Accept application/json, got %q", got)
	}

	query := request.URL.Query()
	for key, wantValue := range map[string]string{
		"coords":             want.coords,
		"variables":          want.variables,
		"models":             want.models,
		"grids":              want.grids,
		"tz":                 "UTC",
		"CRS":                "EPSG:4326",
		"format":             "application/json",
		"exceptionsFormat":   "application/json",
		"autoAdjustPosition": "true",
	} {
		if got := query.Get(key); got != wantValue {
			t.Errorf("query parameter %s: expected %q, got %q", key, wantValue, got)
		}
	}
	if query.Get("API_KEY") != apiKeyForTest().Reveal() {
		t.Error("expected an API key query parameter carrying the configured value")
	}

	// The provider manual misspells spatial adjustment as autoAdjustPostion;
	// the remaining names are provider defaults this boundary never invokes.
	for _, forbidden := range []string{"autoAdjustPostion", "locationIds", "units", "lang", "startTime", "endTime"} {
		if query.Has(forbidden) {
			t.Errorf("unexpected query parameter %q", forbidden)
		}
	}
	assertAuthenticationStaysOutOfHeaders(t, request)
}

func assertAuthenticationStaysOutOfHeaders(t *testing.T, request *http.Request) {
	t.Helper()

	for name, values := range request.Header {
		for _, value := range values {
			if strings.Contains(value, apiKeyForTest().Reveal()) {
				t.Errorf("header %s carried authentication material", name)
			}
		}
	}
}

func TestNumericClientFetchesOneBatch(t *testing.T) {
	fixture, err := os.ReadFile("testdata/numeric.json")
	if err != nil {
		t.Fatalf("read numeric fixture: %v", err)
	}

	testCases := []struct {
		name    string
		request NumericRequest
		want    numericQueryExpectation
	}{
		{
			name:    "one point and one variable",
			request: NumericRequest{Points: []Point{{Longitude: -8, Latitude: 42}}, Variables: []Variable{"temperature"}},
			want:    numericQueryExpectation{coords: "-8,42", variables: "temperature", models: "WRF", grids: "1km"},
		},
		{
			name: "ordered points and a caller-selected subset",
			request: NumericRequest{
				Points:    []Point{{Longitude: -8, Latitude: 42}, {Longitude: -8.25, Latitude: 42.5}},
				Variables: []Variable{"temperature", "wind"},
			},
			want: numericQueryExpectation{
				coords:    "-8,42;-8.25,42.5",
				variables: "temperature,wind",
				models:    "WRF,WRF",
				grids:     "1km,1km",
			},
		},
		{
			name: "all eight approved variables",
			request: NumericRequest{
				Points:    []Point{{Longitude: -8, Latitude: 42}},
				Variables: []Variable{"temperature", "precipitation_amount", "wind", "relative_humidity", "cloud_area_fraction", "air_pressure_at_sea_level", "snow_level", "sky_state"},
			},
			want: numericQueryExpectation{
				coords:    "-8,42",
				variables: "temperature,precipitation_amount,wind,relative_humidity,cloud_area_fraction,air_pressure_at_sea_level,snow_level,sky_state",
				models:    "WRF,WRF,WRF,WRF,WRF,WRF,WRF,WRF",
				grids:     "1km,1km,1km,1km,1km,1km,1km,1km",
			},
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			var requests atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
				requests.Add(1)
				assertNumericRequest(t, request, testCase.want)

				writer.Header().Set("Content-Type", "application/json")
				if _, err := writer.Write(fixture); err != nil {
					t.Errorf("write fixture: %v", err)
				}
			}))
			defer server.Close()

			client, err := NewClient(server.URL+numericPath, newTestHTTPClient(server.Client().Transport), apiKeyForTest())
			if err != nil {
				t.Fatalf("construct client: %v", err)
			}
			pointsBefore := append([]Point(nil), testCase.request.Points...)
			variablesBefore := append([]Variable(nil), testCase.request.Variables...)

			batches, err := client.FetchNumeric(context.Background(), testCase.request)
			if err != nil {
				t.Fatalf("fetch numeric forecast: %v", err)
			}
			if got := requests.Load(); got != 1 {
				t.Errorf("expected exactly one request, got %d", got)
			}
			if !reflect.DeepEqual(testCase.request.Points, pointsBefore) || !reflect.DeepEqual(testCase.request.Variables, variablesBefore) {
				t.Error("FetchNumeric mutated caller-owned request slices")
			}
			if len(batches) != 1 {
				t.Fatalf("expected one batch, got %d", len(batches))
			}
			if batches[0].FirstPointIndex != 0 || batches[0].PointCount != len(testCase.request.Points) {
				t.Errorf("unexpected batch range: first=%d count=%d", batches[0].FirstPointIndex, batches[0].PointCount)
			}
			if !bytes.Equal(batches[0].RawResponse, fixture) {
				t.Error("raw response did not match the fixture exactly")
			}
		})
	}
}

func TestNumericClientKeepsCredentialOutOfTransportError(t *testing.T) {
	endpoint := "https://provider.example" + numericPath
	client, err := NewClient(endpoint, newTestHTTPClient(roundTripFunc(func(request *http.Request) (*http.Response, error) {
		return nil, fmt.Errorf("connection failed for %s", request.URL.String())
	})), apiKeyForTest())
	if err != nil {
		t.Fatalf("construct client: %v", err)
	}

	_, err = client.FetchNumeric(context.Background(), NumericRequest{
		Points:    []Point{{Longitude: -8, Latitude: 42}},
		Variables: []Variable{"temperature"},
	})
	assertNumericErrorKind(t, err, NumericErrorTransport)

	for current := err; current != nil; current = errors.Unwrap(current) {
		rendered := current.Error()
		for _, sensitive := range []string{apiKeyForTest().Reveal(), endpoint, "API_KEY"} {
			if strings.Contains(rendered, sensitive) {
				t.Error("transport error disclosed sensitive request information")
			}
		}
	}
}
