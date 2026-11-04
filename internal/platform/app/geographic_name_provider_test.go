package app

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/DeJordev/saefora/internal/locationexperience"
	"github.com/DeJordev/saefora/internal/locationexperience/cartociudad"
	"github.com/DeJordev/saefora/internal/locationexperience/ngbe"
)

const (
	providerPopulationID = "1200004099"
	providerItemID       = "55117"

	// The replies follow the official shapes, reduced to the fields the
	// clients read. Trailing whitespace pads them without changing them.
	providerPopulationReply = `{"id":"1200004099","type":"poblacion","poblacion":"San Martiño","muni":"Baños de Molgas",` +
		`"province":"Ourense","lat":42.24463995634654,"lng":-7.714752575501429}`
	providerItemReply = `{"type":"Feature","properties":{"codigo_ngbe":"4.1.1","etiqueta":"Monte do Pindo"},` +
		`"id":"55117","geometry":{"type":"Point","coordinates":[-9.11730965099991,42.8897094420001]}}`
	providerCandidatesReply = `[]`
)

// providerOperation is one way a request leaves the bundle.
type providerOperation struct {
	name string
	// requests is how many source requests one failing invocation issues:
	// a search asks each of the four Galician provinces.
	requests    int
	unavailable error
	invoke      func(context.Context, geographicNames) error
}

func providerOperations(t *testing.T) []providerOperation {
	t.Helper()
	text, err := locationexperience.ParseSearchText("Monte Pindo")
	if err != nil {
		t.Fatalf("ParseSearchText: %v", err)
	}
	resolve := func(source locationexperience.GeographicNameSource, id string) func(context.Context, geographicNames) error {
		return func(ctx context.Context, names geographicNames) error {
			_, err := names.resolver.Resolve(ctx, locationexperience.GeographicNameSelection{Source: source, ID: id})
			return err
		}
	}
	return []providerOperation{
		{"population", 1, locationexperience.ErrResolutionUnavailable, resolve(locationexperience.SourceCartoCiudadPopulation, providerPopulationID)},
		{"ngbe", 1, locationexperience.ErrResolutionUnavailable, resolve(locationexperience.SourceNGBE, providerItemID)},
		{"search", 4, locationexperience.ErrSearchUnavailable, func(ctx context.Context, names geographicNames) error {
			_, err := names.searcher.Search(ctx, text)
			return err
		}},
	}
}

func endpointPath(t *testing.T, endpoint string) string {
	t.Helper()
	parsed, err := url.Parse(endpoint)
	if err != nil {
		t.Fatalf("parse %q: %v", endpoint, err)
	}
	return parsed.Path
}

// scriptedTransport answers every request from fixed replies without any
// network, recording what reached it and whether its owner released it.
type scriptedTransport struct {
	mu       sync.Mutex
	requests []string
	closes   atomic.Int32
}

func (s *scriptedTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	s.mu.Lock()
	s.requests = append(s.requests, request.URL.Scheme+"://"+request.URL.Host+request.URL.Path)
	s.mu.Unlock()

	body := providerCandidatesReply
	switch {
	case strings.Contains(request.URL.Path, "/find"):
		body = providerPopulationReply
	case strings.Contains(request.URL.Path, "/items/"):
		body = providerItemReply
	}
	return &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{},
		Body:       io.NopCloser(strings.NewReader(body)),
		Request:    request,
	}, nil
}

func (s *scriptedTransport) CloseIdleConnections() { s.closes.Add(1) }

func (s *scriptedTransport) recorded() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.requests...)
}

// loopbackNames builds the bundle against server through a privately owned
// transport, as production does against the official endpoints.
func loopbackNames(t *testing.T, server *httptest.Server) geographicNames {
	t.Helper()
	names, err := newGeographicNames(geographicNameProvider{
		candidatesURL: server.URL + endpointPath(t, cartociudad.OfficialCandidatesEndpoint),
		findURL:       server.URL + endpointPath(t, cartociudad.OfficialFindEndpoint),
		itemsURL:      server.URL + endpointPath(t, ngbe.OfficialItemsEndpoint),
		transport:     officialGeographicNameProvider().transport,
	})
	if err != nil {
		t.Fatalf("newGeographicNames: %v", err)
	}
	t.Cleanup(names.Close)
	return names
}

func TestOfficialGeographicNameProviderOwnsItsTransport(t *testing.T) {
	provider := officialGeographicNameProvider()

	if provider.candidatesURL != cartociudad.OfficialCandidatesEndpoint ||
		provider.findURL != cartociudad.OfficialFindEndpoint ||
		provider.itemsURL != ngbe.OfficialItemsEndpoint {
		t.Fatalf("endpoints = %q, %q, %q; want the official operations", provider.candidatesURL, provider.findURL, provider.itemsURL)
	}
	if provider.transport == nil || http.RoundTripper(provider.transport) == http.DefaultTransport {
		t.Fatal("the name providers must own their transport, not share the process default")
	}
	if other := officialGeographicNameProvider(); other.transport == provider.transport {
		t.Fatal("each provider must own a separate transport")
	}
}

// TestOfficialProviderBuildsWithoutRequestsAndReadsOfficialSources keeps the
// official endpoints and replaces only the transport, so it proves their
// composition without any network.
func TestOfficialProviderBuildsWithoutRequestsAndReadsOfficialSources(t *testing.T) {
	transport := &scriptedTransport{}
	provider := officialGeographicNameProvider()
	provider.transport = transport

	names, err := newGeographicNames(provider)
	if err != nil {
		t.Fatalf("newGeographicNames: %v", err)
	}
	if got := transport.recorded(); len(got) != 0 {
		t.Fatalf("construction issued requests: %v", got)
	}

	want := map[string]string{
		"population": cartociudad.OfficialFindEndpoint,
		"ngbe":       ngbe.OfficialItemsEndpoint + "/" + providerItemID,
		"search":     cartociudad.OfficialCandidatesEndpoint,
	}
	for _, operation := range providerOperations(t) {
		transport.mu.Lock()
		transport.requests = nil
		transport.mu.Unlock()

		if err := operation.invoke(context.Background(), names); err != nil {
			t.Fatalf("%s through the official sources: %v", operation.name, err)
		}
		got := transport.recorded()
		if len(got) != operation.requests {
			t.Fatalf("%s issued %d requests, want %d: %v", operation.name, len(got), operation.requests, got)
		}
		for _, request := range got {
			if request != want[operation.name] {
				t.Errorf("%s requested %q, want %q", operation.name, request, want[operation.name])
			}
		}
	}
}

func TestNewGeographicNamesRefusesInvalidConfigurationSafely(t *testing.T) {
	const sentinel = "sentinel-endpoint.test"
	unsafeEndpoints := map[string]string{
		"missing":    "",
		"unparsable": "https://" + sentinel + "/%zz",
		"plain HTTP": "http://" + sentinel + "/items",
		"other path": "https://" + sentinel + "/other",
	}
	fields := map[string]func(*geographicNameProvider, string){
		"candidates": func(p *geographicNameProvider, endpoint string) { p.candidatesURL = endpoint },
		"find":       func(p *geographicNameProvider, endpoint string) { p.findURL = endpoint },
		"items":      func(p *geographicNameProvider, endpoint string) { p.itemsURL = endpoint },
	}
	for field, set := range fields {
		for name, endpoint := range unsafeEndpoints {
			t.Run(field+"/"+name, func(t *testing.T) {
				transport := &scriptedTransport{}
				provider := officialGeographicNameProvider()
				provider.transport = transport
				set(&provider, endpoint)

				_, err := newGeographicNames(provider)

				if !errors.Is(err, errGeographicNameProviderConfiguration) {
					t.Fatalf("error = %v, want the fixed configuration failure", err)
				}
				if strings.Contains(err.Error(), sentinel) {
					t.Fatalf("error %q names the endpoint", err)
				}
				if got := transport.closes.Load(); got != 1 {
					t.Fatalf("a failed construction closed the transport %d times, want 1", got)
				}
				if got := transport.recorded(); len(got) != 0 {
					t.Fatalf("a failed construction issued requests: %v", got)
				}
			})
		}
	}

	t.Run("missing transport", func(t *testing.T) {
		provider := officialGeographicNameProvider()
		provider.transport = nil
		if _, err := newGeographicNames(provider); !errors.Is(err, errGeographicNameProviderConfiguration) {
			t.Fatalf("error = %v, want the fixed configuration failure", err)
		}
	})
}

func TestGeographicNamesCloseReleasesIdleConnections(t *testing.T) {
	closed := make(chan struct{}, 1)
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, providerPopulationReply)
	}))
	server.Config.ConnState = func(_ net.Conn, state http.ConnState) {
		if state == http.StateClosed {
			select {
			case closed <- struct{}{}:
			default:
			}
		}
	}
	server.Start()
	t.Cleanup(server.Close)
	names := loopbackNames(t, server)
	if err := providerOperations(t)[0].invoke(context.Background(), names); err != nil {
		t.Fatalf("resolve: %v", err)
	}

	names.Close()

	select {
	case <-closed:
	case <-time.After(5 * time.Second):
		t.Fatal("closing the bundle left its idle connection open")
	}
}

func TestGeographicNamesSendOnlyTheFixedIdentityWithoutRetries(t *testing.T) {
	for _, operation := range providerOperations(t) {
		t.Run(operation.name, func(t *testing.T) {
			var mu sync.Mutex
			var headers []http.Header
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				mu.Lock()
				headers = append(headers, r.Header.Clone())
				mu.Unlock()
				w.WriteHeader(http.StatusInternalServerError)
			}))
			t.Cleanup(server.Close)

			if err := operation.invoke(context.Background(), loopbackNames(t, server)); !errors.Is(err, operation.unavailable) {
				t.Fatalf("error = %v, want %v", err, operation.unavailable)
			}

			if len(headers) != operation.requests {
				t.Fatalf("requests = %d, want %d without retries", len(headers), operation.requests)
			}
			for _, header := range headers {
				assertFixedIdentity(t, header)
			}
		})
	}
}

func assertFixedIdentity(t *testing.T, header http.Header) {
	t.Helper()
	if got := header.Get("User-Agent"); got != "saefora" {
		t.Errorf("User-Agent = %q, want saefora", got)
	}
	for _, forbidden := range []string{"Authorization", "Cookie", "Referer", "X-Forwarded-For"} {
		if got := header.Get(forbidden); got != "" {
			t.Errorf("%s = %q, want absent", forbidden, got)
		}
	}
}

func TestGeographicNamesRefuseRedirects(t *testing.T) {
	for _, operation := range providerOperations(t) {
		t.Run(operation.name, func(t *testing.T) {
			var requests, followed atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/elsewhere" {
					followed.Add(1)
					return
				}
				requests.Add(1)
				http.Redirect(w, r, "/elsewhere", http.StatusFound)
			}))
			t.Cleanup(server.Close)

			if err := operation.invoke(context.Background(), loopbackNames(t, server)); !errors.Is(err, operation.unavailable) {
				t.Fatalf("error = %v, want %v", err, operation.unavailable)
			}
			if got := int(requests.Load()); got != operation.requests {
				t.Fatalf("requests = %d, want %d", got, operation.requests)
			}
			if got := followed.Load(); got != 0 {
				t.Fatalf("followed %d redirects", got)
			}
		})
	}
}

func TestGeographicNamesInheritResponseCaps(t *testing.T) {
	replies := map[string]struct {
		body     string
		maxBytes int
	}{
		"population": {providerPopulationReply, 1 << 20},
		"ngbe":       {providerItemReply, 64 << 10},
		"search":     {providerCandidatesReply, 256 << 10},
	}
	for _, operation := range providerOperations(t) {
		reply := replies[operation.name]
		pad := func(size int) string { return reply.body + strings.Repeat(" ", size-len(reply.body)) }
		cases := map[string]struct {
			body string
			want error
		}{
			"at the cap":    {pad(reply.maxBytes), nil},
			"above the cap": {pad(reply.maxBytes + 1), operation.unavailable},
		}
		for name, test := range cases {
			t.Run(operation.name+"/"+name, func(t *testing.T) {
				server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
					_, _ = io.WriteString(w, test.body)
				}))
				t.Cleanup(server.Close)

				err := operation.invoke(context.Background(), loopbackNames(t, server))

				if !errors.Is(err, test.want) {
					t.Fatalf("error = %v, want %v", err, test.want)
				}
			})
		}
	}
}
