package app

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/DeJordev/saefora/internal/forecast/meteosix"
	"github.com/DeJordev/saefora/internal/platform/config"
)

const locationEvaluationsPath = "/api/v1/location-evaluations"

// countingMeteoSIX is a loopback provider fixture that records every request
// and answers none usefully; the tests below require it never to be reached.
func countingMeteoSIX(t *testing.T) (numericURL, solarURL string, calls *atomic.Int64) {
	t.Helper()
	calls = &atomic.Int64{}
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	t.Cleanup(provider.Close)
	return provider.URL + "/apiv5/getNumericForecastInfo", provider.URL + "/apiv5/getSolarInfo", calls
}

// closeRecordingTransport records whether its owner released idle connections.
type closeRecordingTransport struct {
	http.RoundTripper
	closed atomic.Bool
}

func (t *closeRecordingTransport) CloseIdleConnections() { t.closed.Store(true) }

func recordingClient() (*http.Client, *closeRecordingTransport) {
	transport := &closeRecordingTransport{RoundTripper: http.DefaultTransport}
	return &http.Client{Timeout: time.Second, Transport: transport}, transport
}

func postLocation(handler http.Handler) *httptest.ResponseRecorder {
	request := httptest.NewRequest(http.MethodPost, locationEvaluationsPath,
		strings.NewReader(`{"latitude":42.88,"longitude":-8.54,"durationHours":4}`))
	request.Header.Set("Content-Type", "application/json")
	request.RemoteAddr = "127.0.0.1:41000"
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	return recorder
}

func locationErrorCode(t *testing.T, body []byte) string {
	t.Helper()
	var payload struct {
		Code string `json:"code"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		t.Fatalf("decode location error %q: %v", body, err)
	}
	return payload.Code
}

func TestOfficialForecastProviderOwnsABoundedClient(t *testing.T) {
	provider := officialForecastProvider()

	if provider.numericURL != meteosix.OfficialNumericEndpoint || provider.solarURL != meteosix.OfficialSolarEndpoint {
		t.Fatalf("endpoints = %q, %q; want the official MeteoSIX operations", provider.numericURL, provider.solarURL)
	}
	if provider.client.Timeout != 6*time.Second {
		t.Fatalf("client timeout = %v, want 6s", provider.client.Timeout)
	}
	if provider.client.Transport == nil || provider.client.Transport == http.DefaultTransport {
		t.Fatal("the forecast client must own its transport, not share the process default")
	}
}

// TestProductionAssemblyMountsLocationEvaluation drives the real composition
// against an unreachable database: the location operation is mounted, decides
// eligibility through the shared pool and, like readiness, never reaches the
// forecast provider when eligibility cannot be decided.
func TestProductionAssemblyMountsLocationEvaluation(t *testing.T) {
	numericURL, solarURL, calls := countingMeteoSIX(t)
	client, transport := recordingClient()
	deps, err := openPostgresWithForecast(context.Background(), validConfigDatabaseURL(t), 1,
		forecastProvider{numericURL: numericURL, solarURL: solarURL, client: client})
	if err != nil {
		t.Fatalf("open dependencies: %v", err)
	}
	server, err := newAPIServer(assemblyConfig(), deps, discardLogger())
	if err != nil {
		t.Fatalf("assemble server: %v", err)
	}

	response := postLocation(server.Handler)
	ready := serveFromLoopback(t, server.Handler, "/api/v1/health/ready")

	if response.Code != http.StatusServiceUnavailable || locationErrorCode(t, response.Body.Bytes()) != "eligibility_unavailable" {
		t.Fatalf("location evaluation = %d %s; want 503 eligibility_unavailable", response.Code, response.Body)
	}
	if got := response.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("Cache-Control = %q, want no-store", got)
	}
	if ready.Code != http.StatusServiceUnavailable {
		t.Fatalf("readiness = %d, want 503 while PostgreSQL is unavailable", ready.Code)
	}
	if calls.Load() != 0 {
		t.Fatalf("forecast provider received %d requests; want none", calls.Load())
	}
	deps.Close()
	if !transport.closed.Load() {
		t.Fatal("closing the dependencies must release the forecast client's idle connections")
	}
}

func TestNewAPIServerRejectsAnInvalidForecastProvider(t *testing.T) {
	client, _ := recordingClient()
	deps, err := openPostgresWithForecast(context.Background(), validConfigDatabaseURL(t), 1,
		forecastProvider{numericURL: "http://example.com/apiv5/getNumericForecastInfo",
			solarURL: "http://example.com/apiv5/getSolarInfo", client: client})
	if err != nil {
		t.Fatalf("open dependencies: %v", err)
	}
	defer deps.Close()

	if _, err := newAPIServer(assemblyConfig(), deps, discardLogger()); err == nil {
		t.Fatal("expected a non-loopback HTTP forecast endpoint to fail assembly")
	}
}

// setProviderTestEnvironment configures RunWithProvider through the real
// process environment with an unreachable database and synthetic secrets.
func setProviderTestEnvironment(t *testing.T, address string) {
	t.Helper()
	t.Setenv("DATABASE_URL", validConfigDatabaseURL(t))
	t.Setenv("ROUTE_PUBLICATION_TOKEN_KEY", base64.StdEncoding.EncodeToString(make([]byte, config.SigningKeySize)))
	t.Setenv("METEOSIX_API_KEY", syntheticForecastKey)
	t.Setenv("HTTP_ADDR", address)
}

func reserveLoopbackAddress(t *testing.T) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("reserve HTTP address: %v", err)
	}
	address := listener.Addr().String()
	if err := listener.Close(); err != nil {
		t.Fatalf("release HTTP address: %v", err)
	}
	return address
}

// TestRunWithProviderServesUntilTheCallerCancels runs the fixture entry point
// over real HTTP: it serves the composed location operation without reaching
// the provider, stops cleanly when the caller's context ends and releases the
// injected client's idle connections.
func TestRunWithProviderServesUntilTheCallerCancels(t *testing.T) {
	address := reserveLoopbackAddress(t)
	setProviderTestEnvironment(t, address)
	numericURL, solarURL, calls := countingMeteoSIX(t)
	providerClient, transport := recordingClient()
	ctx, cancel := context.WithCancel(context.Background())
	status := make(chan int, 1)
	go func() { status <- RunWithProvider(ctx, numericURL, solarURL, providerClient) }()

	client := http.Client{Timeout: 2 * time.Second}
	t.Cleanup(client.CloseIdleConnections)
	waitForLiveness(t, &client, address)
	response, err := client.Post("http://"+address+locationEvaluationsPath, "application/json",
		bytes.NewBufferString(`{"latitude":42.88,"longitude":-8.54,"durationHours":2}`))
	if err != nil {
		t.Fatalf("request location evaluation: %v", err)
	}
	body, _ := io.ReadAll(response.Body)
	response.Body.Close()
	client.CloseIdleConnections()
	cancel()

	if response.StatusCode != http.StatusServiceUnavailable || locationErrorCode(t, body) != "eligibility_unavailable" {
		t.Fatalf("location evaluation = %d %s; want 503 eligibility_unavailable", response.StatusCode, body)
	}
	select {
	case got := <-status:
		if got != cleanExitStatus {
			t.Fatalf("exit status = %d, want %d", got, cleanExitStatus)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("RunWithProvider did not stop after its context was cancelled")
	}
	if calls.Load() != 0 {
		t.Fatalf("forecast provider received %d requests; want none", calls.Load())
	}
	if !transport.closed.Load() {
		t.Fatal("expected the injected client's idle connections to be released on shutdown")
	}
}

func TestRunWithProviderReleasesTheClientWhenAssemblyFails(t *testing.T) {
	setProviderTestEnvironment(t, reserveLoopbackAddress(t))
	providerClient, transport := recordingClient()

	status := RunWithProvider(context.Background(), "http://example.com/apiv5/getNumericForecastInfo",
		"http://example.com/apiv5/getSolarInfo", providerClient)

	if status != startupExitStatus {
		t.Fatalf("exit status = %d, want %d", status, startupExitStatus)
	}
	if !transport.closed.Load() {
		t.Fatal("expected the injected client's idle connections to be released after an assembly failure")
	}
}

func TestRunWithProviderRejectsANilClient(t *testing.T) {
	for _, databaseURL := range []string{validConfigDatabaseURL(t), "://invalid-database"} {
		t.Run(databaseURL, func(t *testing.T) {
			setProviderTestEnvironment(t, "127.0.0.1:0")
			t.Setenv("DATABASE_URL", databaseURL)
			status := RunWithProvider(context.Background(), meteosix.OfficialNumericEndpoint, meteosix.OfficialSolarEndpoint, nil)
			if status != startupExitStatus {
				t.Fatalf("exit status = %d, want %d", status, startupExitStatus)
			}
		})
	}
}

func TestRunWithProviderReleasesTheClientWhenPoolConfigurationFails(t *testing.T) {
	setProviderTestEnvironment(t, "127.0.0.1:0")
	t.Setenv("DATABASE_URL", "://invalid-database")
	client, transport := recordingClient()
	status := RunWithProvider(context.Background(), meteosix.OfficialNumericEndpoint, meteosix.OfficialSolarEndpoint, client)
	if status != startupExitStatus || !transport.closed.Load() {
		t.Fatalf("exit status = %d, client released = %t; want startup failure and release", status, transport.closed.Load())
	}
}
