package app

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/DeJordev/saefora/internal/locationexperience/cartociudad"
	"github.com/DeJordev/saefora/internal/locationexperience/ngbe"
	"github.com/DeJordev/saefora/internal/locationexperience/searchlimit"
	"github.com/DeJordev/saefora/internal/platform/config"
	"github.com/DeJordev/saefora/internal/routeexperience/publicationtoken"
)

const (
	nameSearchBody     = `{"text":"Monte Pindo"}`
	populationSelected = `{"source":"cartociudad_population","id":"` + providerPopulationID + `"}`
	itemSelected       = `{"source":"ngbe","id":"` + providerItemID + `"}`
)

// fixtureNames keeps the official endpoints and replaces only the transport,
// so production's real clients run without any network.
func fixtureNames(transport geographicNameTransport) geographicNameProvider {
	provider := officialGeographicNameProvider()
	provider.transport = transport
	return provider
}

// unusedForecast is a valid forecast provider whose requests are counted.
func unusedForecast(t *testing.T) (forecastProvider, *closeRecordingTransport, func() int64) {
	t.Helper()
	numericURL, solarURL, calls := countingMeteoSIX(t)
	client, transport := recordingClient()
	return forecastProvider{numericURL: numericURL, solarURL: solarURL, client: client}, transport, calls.Load
}

// assembledNames is the production server over transport, an unreachable
// database and a weather provider whose requests the returned function counts.
func assembledNames(t *testing.T, transport geographicNameTransport) (http.Handler, func() int64) {
	t.Helper()
	forecast, _, forecastCalls := unusedForecast(t)
	deps, err := openPostgresWithProviders(context.Background(), validConfigDatabaseURL(t), 1, forecast, fixtureNames(transport))
	if err != nil {
		t.Fatalf("open dependencies: %v", err)
	}
	t.Cleanup(deps.Close)
	server, err := newAPIServer(assemblyConfig(), deps, discardLogger())
	if err != nil {
		t.Fatalf("assemble server: %v", err)
	}
	return server.Handler, forecastCalls
}

func assertAnswered(t *testing.T, recorder *httptest.ResponseRecorder, wantBody string) {
	t.Helper()
	if recorder.Code != http.StatusOK || !strings.Contains(recorder.Body.String(), wantBody) {
		t.Fatalf("got %d %s, want 200 containing %s", recorder.Code, recorder.Body, wantBody)
	}
	if got := recorder.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("Cache-Control = %q, want no-store", got)
	}
}

func assertRequestedOnly(t *testing.T, requests []string, want string) {
	t.Helper()
	if len(requests) == 0 {
		t.Fatal("the operation reached no name provider")
	}
	for _, request := range requests {
		if request != want {
			t.Errorf("requested %q, want %q", request, want)
		}
	}
}

// TestProductionAssemblyMountsBothNameOperations drives the default assembly
// against an unreachable database and a weather provider that is never called:
// both operations answer through the real clients without either of them.
func TestProductionAssemblyMountsBothNameOperations(t *testing.T) {
	transport := &scriptedTransport{}
	handler, forecastCalls := assembledNames(t, transport)

	cases := []struct {
		name, path, body, wantBody, wantRequest string
	}{
		{"search", geographicNameSearchesPath, nameSearchBody, `"results":[]`, cartociudad.OfficialCandidatesEndpoint},
		{"population", geographicNameResolutionsPath, populationSelected, `"name":"San Martiño"`, cartociudad.OfficialFindEndpoint},
		{"ngbe", geographicNameResolutionsPath, itemSelected, `"name":"Monte do Pindo"`, ngbe.OfficialItemsEndpoint + "/" + providerItemID},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			transport.mu.Lock()
			transport.requests = nil
			transport.mu.Unlock()

			assertAnswered(t, postSearchBody(handler, test.path, test.body), test.wantBody)
			assertRequestedOnly(t, transport.recorded(), test.wantRequest)
		})
	}
	if got := forecastCalls(); got != 0 {
		t.Fatalf("name operations issued %d forecast requests, want none", got)
	}
}

// gatedTransport holds every name-provider request until released or
// cancelled, and reports each one that arrives.
type gatedTransport struct {
	scriptedTransport
	entered chan struct{}
	release chan struct{}
}

func (g *gatedTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	g.entered <- struct{}{}
	select {
	case <-g.release:
		return g.scriptedTransport.RoundTrip(request)
	case <-request.Context().Done():
		return nil, request.Context().Err()
	}
}

// awaitEntered waits until count requests have reached the provider.
func (g *gatedTransport) awaitEntered(t *testing.T, count int) {
	t.Helper()
	for range count {
		select {
		case <-g.entered:
		case <-time.After(5 * time.Second):
			t.Fatal("the admitted operations did not reach the provider")
		}
	}
}

// TestProductionAssemblySharesOneAdmissionLimit fills every slot with
// resolutions, and proves search and a further resolution are both refused
// without reaching a provider: the assembly built only one limit.
func TestProductionAssemblySharesOneAdmissionLimit(t *testing.T) {
	transport := &gatedTransport{entered: make(chan struct{}, searchlimit.Capacity+1), release: make(chan struct{})}
	handler, _ := assembledNames(t, transport)

	held := make(chan *httptest.ResponseRecorder, searchlimit.Capacity)
	for range searchlimit.Capacity {
		go func() { held <- postSearchBody(handler, geographicNameResolutionsPath, populationSelected) }()
	}
	transport.awaitEntered(t, searchlimit.Capacity)

	refused := map[string]*httptest.ResponseRecorder{
		"search":     postSearchBody(handler, geographicNameSearchesPath, nameSearchBody),
		"resolution": postSearchBody(handler, geographicNameResolutionsPath, itemSelected),
	}
	close(transport.release)
	for range searchlimit.Capacity {
		if recorder := <-held; recorder.Code != http.StatusOK {
			t.Errorf("admitted resolution = %d %s, want 200", recorder.Code, recorder.Body)
		}
	}
	for name, recorder := range refused {
		if recorder.Code != http.StatusServiceUnavailable || locationErrorCode(t, recorder.Body.Bytes()) != "busy" {
			t.Errorf("fifth operation (%s) = %d %s, want 503 busy", name, recorder.Code, recorder.Body)
		}
	}
	if got := len(transport.recorded()); got != searchlimit.Capacity {
		t.Fatalf("provider completed %d requests, want only the %d admitted", got, searchlimit.Capacity)
	}
}

// startFixtureAPI runs the real lifecycle at address until signals end, with
// real assembly over transport, and returns where its exit status arrives.
func startFixtureAPI(t *testing.T, address string, transport geographicNameTransport, signals context.Context) <-chan int {
	t.Helper()
	forecast, _, _ := unusedForecast(t)
	status := make(chan int, 1)
	go func() {
		status <- run(runtime{
			loadConfig: func() (config.Config, error) {
				configuration := assemblyConfig()
				configuration.HTTPAddr = address
				return configuration, nil
			},
			expectedVersion: func() (int64, error) { return 1, nil },
			newDependencies: func(ctx context.Context, databaseURL string, version int64) (dependencies, error) {
				return openPostgresWithProviders(ctx, databaseURL, version, forecast, fixtureNames(transport))
			},
			newServer: func(configuration config.Config, deps dependencies) (server, error) {
				return newAPIServer(configuration, deps, discardLogger())
			},
			signalContext: func() (context.Context, context.CancelFunc) { return signals, func() {} },
			logger:        discardLogger(),
		})
	}()
	return status
}

// assertStatus checks the status of a response whose body nothing reads.
func assertStatus(t *testing.T, response *http.Response, err error, want int) {
	t.Helper()
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	response.Body.Close()
	if response.StatusCode != want {
		t.Fatalf("status = %d, want %d", response.StatusCode, want)
	}
}

// TestRunOwnsNameProvidersForItsWholeLifetime runs the real lifecycle over real
// HTTP: starting and readiness never probe the providers, the operation is
// served, and the transport is released once, only after serving stops.
func TestRunOwnsNameProvidersForItsWholeLifetime(t *testing.T) {
	address := reserveLoopbackAddress(t)
	transport := &scriptedTransport{}
	signals, stop := context.WithCancel(context.Background())
	defer stop()
	status := startFixtureAPI(t, address, transport, signals)

	client := http.Client{Timeout: 2 * time.Second}
	t.Cleanup(client.CloseIdleConnections)
	waitForLiveness(t, &client, address)
	ready, err := client.Get("http://" + address + "/api/v1/health/ready")
	assertStatus(t, ready, err, http.StatusServiceUnavailable)
	if got := transport.recorded(); len(got) != 0 {
		t.Fatalf("startup or readiness probed the name providers: %v", got)
	}

	resolved, err := client.Post("http://"+address+geographicNameResolutionsPath, "application/json", bytes.NewBufferString(itemSelected))
	assertStatus(t, resolved, err, http.StatusOK)
	if got := transport.closes.Load(); got != 0 {
		t.Fatalf("the transport was released %d times while serving", got)
	}

	client.CloseIdleConnections()
	stop()
	select {
	case got := <-status:
		if got != cleanExitStatus {
			t.Fatalf("exit status = %d, want %d", got, cleanExitStatus)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the API did not stop")
	}
	if got := transport.closes.Load(); got != 1 {
		t.Fatalf("the transport was released %d times after stopping, want once", got)
	}
}

func TestRunReleasesNameProvidersWhenItFailsAfterCreatingThem(t *testing.T) {
	listening := func(config.Config, dependencies) (server, error) {
		return fakeServer{listenAndServe: func() error { return errors.New("listen failed") }}, nil
	}
	shuttingDown := func(config.Config, dependencies) (server, error) {
		stopped := make(chan struct{})
		return fakeServer{
			listenAndServe: func() error {
				<-stopped
				return http.ErrServerClosed
			},
			shutdown: func(context.Context) error {
				close(stopped)
				return errors.New("shutdown failed")
			},
		}, nil
	}
	assembling := func(configuration config.Config, deps dependencies) (server, error) {
		return newAPIServer(configuration, deps, discardLogger())
	}
	invalidForecast := func(provider forecastProvider) forecastProvider {
		provider.numericURL, provider.solarURL = "http://example.com/apiv5/getNumericForecastInfo", "http://example.com/apiv5/getSolarInfo"
		return provider
	}
	unchanged := func(provider forecastProvider) forecastProvider { return provider }

	cases := []struct {
		name      string
		forecast  func(forecastProvider) forecastProvider
		newServer func(config.Config, dependencies) (server, error)
		signalled bool
	}{
		{name: "server assembly", forecast: invalidForecast, newServer: assembling},
		{name: "listening", forecast: unchanged, newServer: listening},
		{name: "shutdown", forecast: unchanged, newServer: shuttingDown, signalled: true},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			transport := &scriptedTransport{}
			forecast, _, _ := unusedForecast(t)
			signals, stop := context.WithCancel(context.Background())
			defer stop()
			if test.signalled {
				stop()
			}

			status := run(runtime{
				loadConfig:      func() (config.Config, error) { return assemblyConfig(), nil },
				expectedVersion: func() (int64, error) { return 1, nil },
				newDependencies: func(ctx context.Context, databaseURL string, version int64) (dependencies, error) {
					return openPostgresWithProviders(ctx, databaseURL, version, test.forecast(forecast), fixtureNames(transport))
				},
				newServer:     test.newServer,
				signalContext: func() (context.Context, context.CancelFunc) { return signals, func() {} },
				logger:        discardLogger(),
			})

			if status != startupExitStatus {
				t.Fatalf("exit status = %d, want %d", status, startupExitStatus)
			}
			if got := transport.closes.Load(); got != 1 {
				t.Fatalf("the transport was released %d times, want once", got)
			}
			if got := transport.recorded(); len(got) != 0 {
				t.Fatalf("a failed start issued name requests: %v", got)
			}
		})
	}
}

func TestOpenPostgresReleasesEveryProviderWhenItFails(t *testing.T) {
	t.Run("pool configuration", func(t *testing.T) {
		names := &scriptedTransport{}
		forecast, forecastTransport, _ := unusedForecast(t)

		_, err := openPostgresWithProviders(context.Background(), "://invalid-database", 1, forecast, fixtureNames(names))

		if err == nil {
			t.Fatal("expected an invalid database URL to fail")
		}
		if got := names.closes.Load(); got != 1 {
			t.Fatalf("the name transport was released %d times, want once", got)
		}
		if !forecastTransport.closed.Load() {
			t.Fatal("expected the forecast client's idle connections to be released")
		}
	})

	t.Run("name provider configuration", func(t *testing.T) {
		names := &scriptedTransport{}
		provider := fixtureNames(names)
		provider.findURL = "http://sentinel-endpoint.test/find"
		forecast, forecastTransport, _ := unusedForecast(t)

		_, err := openPostgresWithProviders(context.Background(), validConfigDatabaseURL(t), 1, forecast, provider)

		if !errors.Is(err, errGeographicNameProviderConfiguration) {
			t.Fatalf("error = %v, want the fixed configuration failure", err)
		}
		if got := names.closes.Load(); got != 1 {
			t.Fatalf("the name transport was released %d times, want once", got)
		}
		if !forecastTransport.closed.Load() {
			t.Fatal("expected the forecast client's idle connections to be released")
		}
	})

	t.Run("missing forecast client", func(t *testing.T) {
		names := &scriptedTransport{}

		_, err := openPostgresWithProviders(context.Background(), validConfigDatabaseURL(t), 1, forecastProvider{}, fixtureNames(names))

		if err == nil {
			t.Fatal("expected a missing forecast client to fail")
		}
		if got := names.closes.Load(); got != 1 {
			t.Fatalf("the name transport was released %d times, want once", got)
		}
	})
}

// TestDefaultOpenersComposeOfficialNameProviders covers both entry points that
// never receive a name provider: production's and the forecast fixture's. Each
// owns a real transport and mounts both operations, with no name request made.
func TestDefaultOpenersComposeOfficialNameProviders(t *testing.T) {
	openers := map[string]func(*testing.T) (dependencies, error){
		"production runtime": func(t *testing.T) (dependencies, error) {
			return productionRuntime(neverSignalContext).newDependencies(context.Background(), validConfigDatabaseURL(t), 1)
		},
		"forecast fixture": func(t *testing.T) (dependencies, error) {
			forecast, _, _ := unusedForecast(t)
			return openPostgresWithForecast(context.Background(), validConfigDatabaseURL(t), 1, forecast)
		},
	}
	for name, open := range openers {
		t.Run(name, func(t *testing.T) {
			deps, err := open(t)
			if err != nil {
				t.Fatalf("open dependencies: %v", err)
			}
			defer deps.Close()

			names := deps.GeographicNames()
			owned, ok := names.transport.(*http.Transport)
			if !ok || http.RoundTripper(owned) == http.DefaultTransport {
				t.Fatalf("name transport = %T, want one the process owns privately", names.transport)
			}
			signer := publicationtoken.NewSigner(assemblyConfig().RoutePublicationTokenKey)
			handler, ok := assembleHandler(deps, signer, nil, discardLogger()).(apiHandler)
			if !ok || handler.searches == nil || handler.resolutions == nil {
				t.Fatal("the default assembly did not mount both name operations")
			}
		})
	}
}
