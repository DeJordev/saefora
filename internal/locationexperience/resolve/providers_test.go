package resolve_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/DeJordev/saefora/internal/hiking"
	"github.com/DeJordev/saefora/internal/locationexperience"
	"github.com/DeJordev/saefora/internal/locationexperience/cartociudad"
	"github.com/DeJordev/saefora/internal/locationexperience/ngbe"
	"github.com/DeJordev/saefora/internal/locationexperience/resolve"
	"github.com/DeJordev/saefora/internal/locationexperience/search"
	"github.com/DeJordev/saefora/internal/locationexperience/searchlimit"
)

const (
	candidatesPath = "/geocoder/api/geocoder/candidates"
	findPath       = "/geocoder/api/geocoder/find"
	itemsPath      = "/collections/namedplace/items"
)

// Replies follow the find sample for population 1200004099 recorded on
// 2026-11-03 and the NGBE item 55117 recorded on 2026-11-02, reduced to the
// fields the adapters read plus geometry and address they must ignore.
// Values marked synthetic are not recorded samples.
const (
	sanMartinoPopulation = `{"id":"1200004099","province":"Ourense","muni":"Baños de Molgas","type":"poblacion",
		"address":"San Martiño","poblacion":"San Martiño","geom":"MULTIPOLYGON(((-3.1 40.1,-3.2 40.2,-3.1 40.1)))",
		"lat":42.24463995634654,"lng":-7.714752575501429}`
	// placeholderPopulation answers the 0,0 placeholder point (synthetic).
	placeholderPopulation = `{"id":"1200004099","province":"Ourense","muni":"Baños de Molgas","type":"poblacion",
		"poblacion":"San Martiño","lat":0,"lng":0}`

	pindoItem = `{"type":"Feature","id":"55117",
		"properties":{"codigo_ngbe":"4.1.1","etiqueta":"Monte do Pindo","tipo":"Alineación montañosa"},
		"geometry":{"type":"Point","coordinates":[-9.11730965099991,42.8897094420001]}}`
	// reclassifiedPindoItem carries an excluded official class (synthetic).
	reclassifiedPindoItem = `{"type":"Feature","id":"55117",
		"properties":{"codigo_ngbe":"3.1.1","etiqueta":"Monte do Pindo"},
		"geometry":{"type":"Point","coordinates":[-9.11730965099991,42.8897094420001]}}`
	// placeholderPindoItem answers the 0,0 placeholder point (synthetic).
	placeholderPindoItem = `{"type":"Feature","id":"55117",
		"properties":{"codigo_ngbe":"4.1.1","etiqueta":"Monte do Pindo"},
		"geometry":{"type":"Point","coordinates":[0,0]}}`
)

var (
	sanMartino   = locationexperience.GeographicNameSelection{Source: locationexperience.SourceCartoCiudadPopulation, ID: "1200004099"}
	monteDoPindo = locationexperience.GeographicNameSelection{Source: locationexperience.SourceNGBE, ID: "55117"}
)

// reply is one canned provider answer.
type reply struct {
	status int
	body   string
}

func found(body string) reply { return reply{http.StatusOK, body} }

// providers serves CartoCiudad populations by the find identifier, NGBE items
// by path identifier and empty candidate lists from one local server. An
// unconfigured population or item answers 404.
type providers struct {
	server      *httptest.Server
	populations map[string]reply
	items       map[string]reply

	mu       sync.Mutex
	received []*http.Request
}

func serveProviders(t *testing.T, populations, items map[string]reply) *providers {
	t.Helper()
	p := &providers{populations: populations, items: items}
	p.server = httptest.NewServer(http.HandlerFunc(p.serve))
	t.Cleanup(p.server.Close)
	return p
}

func (p *providers) serve(w http.ResponseWriter, r *http.Request) {
	p.mu.Lock()
	p.received = append(p.received, r.Clone(context.Background()))
	p.mu.Unlock()

	answer := p.answer(r)
	if answer.status >= http.StatusMultipleChoices && answer.status < http.StatusBadRequest {
		w.Header().Set("Location", answer.body)
	}
	w.WriteHeader(answer.status)
	_, _ = w.Write([]byte(answer.body))
}

func (p *providers) answer(r *http.Request) reply {
	if r.URL.Path == candidatesPath {
		return found(`[]`)
	}
	if r.URL.Path == findPath {
		if configured, ok := p.populations[r.URL.Query().Get("id")]; ok {
			return configured
		}
	}
	if id, ok := strings.CutPrefix(r.URL.Path, itemsPath+"/"); ok {
		if configured, ok := p.items[id]; ok {
			return configured
		}
	}
	return reply{http.StatusNotFound, `{}`}
}

func (p *providers) requestsReceived() []*http.Request {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]*http.Request(nil), p.received...)
}

// newResolver composes the real adapters and use case, as the future deciding
// boundary will, sending every request through transport.
func newResolver(t *testing.T, p *providers, transport http.RoundTripper) *resolve.Resolver {
	t.Helper()
	populations, err := cartociudad.NewFindClient(p.server.URL+findPath, transport)
	if err != nil {
		t.Fatalf("cartociudad.NewFindClient() error = %v", err)
	}
	items, err := ngbe.NewClient(p.server.URL+itemsPath, transport)
	if err != nil {
		t.Fatalf("ngbe.NewClient() error = %v", err)
	}
	return resolve.New(populations, items)
}

// newSearcher composes the real search adapters and use case over the same
// providers and transport.
func newSearcher(t *testing.T, p *providers, transport http.RoundTripper) *search.Searcher {
	t.Helper()
	candidates, err := cartociudad.NewClient(p.server.URL+candidatesPath, transport)
	if err != nil {
		t.Fatalf("cartociudad.NewClient() error = %v", err)
	}
	items, err := ngbe.NewClient(p.server.URL+itemsPath, transport)
	if err != nil {
		t.Fatalf("ngbe.NewClient() error = %v", err)
	}
	return search.New(candidates, items)
}

// runResolve resolves selection through the composed use case under limit.
func runResolve(ctx context.Context, resolver *resolve.Resolver, limit searchlimit.Limit, selection locationexperience.GeographicNameSelection) (locationexperience.GeographicNameResolution, error) {
	var resolution locationexperience.GeographicNameResolution
	err := limit.Do(ctx, func(ctx context.Context) error {
		var resolveErr error
		resolution, resolveErr = resolver.Resolve(ctx, selection)
		return resolveErr
	})
	return resolution, err
}

func TestComposedResolutionOutcomes(t *testing.T) {
	tests := []struct {
		name        string
		populations map[string]reply
		items       map[string]reply
		selection   locationexperience.GeographicNameSelection
		want        locationexperience.GeographicNameResolution
		wantErr     error
		wantPath    string
	}{
		{
			name:        "a population at its representative point",
			populations: map[string]reply{"1200004099": found(sanMartinoPopulation)},
			selection:   sanMartino,
			want: locationexperience.GeographicNameResolution{
				Source: locationexperience.SourceCartoCiudadPopulation, ID: "1200004099", Name: "San Martiño",
				Municipality: "Baños de Molgas", Province: "Ourense",
				Coordinate: hiking.Coordinate{Latitude: 42.24463995634654, Longitude: -7.714752575501429},
			},
			wantPath: findPath,
		},
		{
			name:      "an official NGBE item without municipality or province",
			items:     map[string]reply{"55117": found(pindoItem)},
			selection: monteDoPindo,
			want: locationexperience.GeographicNameResolution{
				Source: locationexperience.SourceNGBE, ID: "55117", Name: "Monte do Pindo", NGBECode: "4.1.1",
				Coordinate: hiking.Coordinate{Latitude: 42.8897094420001, Longitude: -9.11730965099991},
			},
			wantPath: itemsPath + "/55117",
		},
		{
			name:        "an absent population",
			populations: map[string]reply{"1200004099": {http.StatusNoContent, ""}},
			selection:   sanMartino, wantErr: locationexperience.ErrResultUnavailable, wantPath: findPath,
		},
		{
			name:      "an unknown population",
			selection: sanMartino, wantErr: locationexperience.ErrResultUnavailable, wantPath: findPath,
		},
		{
			name:        "an unavailable population source",
			populations: map[string]reply{"1200004099": {http.StatusServiceUnavailable, `{}`}},
			selection:   sanMartino, wantErr: locationexperience.ErrResolutionUnavailable, wantPath: findPath,
		},
		{
			name:        "a population at the placeholder point",
			populations: map[string]reply{"1200004099": found(placeholderPopulation)},
			selection:   sanMartino, wantErr: locationexperience.ErrResultUnavailable, wantPath: findPath,
		},
		{
			name:      "an absent NGBE item",
			selection: monteDoPindo, wantErr: locationexperience.ErrResultUnavailable, wantPath: itemsPath + "/55117",
		},
		{
			name:      "an unavailable NGBE source",
			items:     map[string]reply{"55117": {http.StatusInternalServerError, `{}`}},
			selection: monteDoPindo, wantErr: locationexperience.ErrResolutionUnavailable, wantPath: itemsPath + "/55117",
		},
		{
			name:      "an NGBE item whose official class changed",
			items:     map[string]reply{"55117": found(reclassifiedPindoItem)},
			selection: monteDoPindo, wantErr: locationexperience.ErrResultUnavailable, wantPath: itemsPath + "/55117",
		},
		{
			name:      "an NGBE item at the placeholder point",
			items:     map[string]reply{"55117": found(placeholderPindoItem)},
			selection: monteDoPindo, wantErr: locationexperience.ErrResultUnavailable, wantPath: itemsPath + "/55117",
		},
		{
			name:      "an invalid NGBE item identifier",
			items:     map[string]reply{"55117": found(pindoItem)},
			selection: locationexperience.GeographicNameSelection{Source: locationexperience.SourceNGBE, ID: "ngbe_55117"},
			wantErr:   locationexperience.ErrInvalidResolution,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := serveProviders(t, tt.populations, tt.items)

			got, err := runResolve(context.Background(), newResolver(t, p, nil), searchlimit.New(), tt.selection)

			if !errors.Is(err, tt.wantErr) || (tt.wantErr == nil && err != nil) {
				t.Fatalf("Resolve() error = %v, want %v", err, tt.wantErr)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Resolve() = %+v, want %+v", got, tt.want)
			}
			assertOnlyRequest(t, p.requestsReceived(), tt.wantPath, tt.selection.ID)
		})
	}
}

// assertOnlyRequest checks that exactly one request reached path for id, or
// none when path is empty.
func assertOnlyRequest(t *testing.T, requests []*http.Request, path, id string) {
	t.Helper()
	if path == "" {
		if len(requests) != 0 {
			t.Fatalf("requests = %d, want 0", len(requests))
		}
		return
	}
	if len(requests) != 1 || requests[0].URL.Path != path {
		t.Fatalf("requests = %d, want one to %s", len(requests), path)
	}
	if path == findPath {
		query := requests[0].URL.Query()
		if len(query) != 2 || query.Get("id") != id || query.Get("type") != "poblacion" {
			t.Errorf("find query = %v, want the selected id and population type only", query)
		}
	}
}

// gatedTransport holds every request until release is closed, ignoring
// cancellation meanwhile, so delegated work outlives its caller's context.
type gatedTransport struct {
	entered chan struct{}
	release chan struct{}
}

func (g gatedTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	g.entered <- struct{}{}
	<-g.release
	return http.DefaultTransport.RoundTrip(request)
}

// runSearch searches text through the composed use case under limit.
func runSearch(ctx context.Context, searcher *search.Searcher, limit searchlimit.Limit, text locationexperience.SearchText) error {
	return limit.Do(ctx, func(ctx context.Context) error {
		_, searchErr := searcher.Search(ctx, text)
		return searchErr
	})
}

// slotHolders are two searches and two resolutions admitted through a limit
// and one of its copies, each held inside its provider requests by a gate.
type slotHolders struct {
	cancel  context.CancelFunc
	release chan struct{}
	wg      sync.WaitGroup
	errs    chan error
}

// holdEverySlot returns once every holder is admitted and every one of its
// provider requests waits at the gate.
func holdEverySlot(t *testing.T, p *providers, limit searchlimit.Limit, text locationexperience.SearchText) *slotHolders {
	t.Helper()
	// Each search requests four provinces; each resolution one item.
	const heldRequests = 2*4 + 2
	gate := gatedTransport{entered: make(chan struct{}, heldRequests), release: make(chan struct{})}
	searcher, resolver := newSearcher(t, p, gate), newResolver(t, p, gate)
	ctx, cancel := context.WithCancel(context.Background())
	h := &slotHolders{cancel: cancel, release: gate.release, errs: make(chan error, searchlimit.Capacity)}
	copied := limit
	for _, holderLimit := range []searchlimit.Limit{limit, copied} {
		h.wg.Go(func() { h.errs <- runSearch(ctx, searcher, holderLimit, text) })
		h.wg.Go(func() {
			_, resolveErr := runResolve(ctx, resolver, holderLimit, monteDoPindo)
			h.errs <- resolveErr
		})
	}
	for range heldRequests {
		<-gate.entered
	}
	return h
}

// finish lets the delegated requests return and waits for every holder,
// returning their errors.
func (h *slotHolders) finish() []error {
	close(h.release)
	h.wg.Wait()
	close(h.errs)
	var errs []error
	for err := range h.errs {
		errs = append(errs, err)
	}
	return errs
}

func TestSearchAndResolutionShareOneOperationLimit(t *testing.T) {
	p := serveProviders(t,
		map[string]reply{"1200004099": found(sanMartinoPopulation)},
		map[string]reply{"55117": found(pindoItem)})
	text, err := locationexperience.ParseSearchText("San Martiño")
	if err != nil {
		t.Fatalf("ParseSearchText() error = %v", err)
	}
	limit := searchlimit.New()
	copied := limit
	holders := holdEverySlot(t, p, limit, text)
	resolver := newResolver(t, p, nil)

	_, busyResolution := runResolve(context.Background(), resolver, limit, sanMartino)
	busySearch := runSearch(context.Background(), newSearcher(t, p, nil), copied, text)
	holders.cancel()
	_, busyDuringCleanup := runResolve(context.Background(), resolver, limit, sanMartino)
	holderErrors := holders.finish()
	resolution, afterRelease := runResolve(context.Background(), resolver, limit, sanMartino)

	for _, busy := range []error{busyResolution, busySearch, busyDuringCleanup} {
		if !errors.Is(busy, searchlimit.ErrBusy) {
			t.Fatalf("fifth operation error = %v, want ErrBusy", busy)
		}
	}
	for _, holderErr := range holderErrors {
		if !errors.Is(holderErr, context.Canceled) {
			t.Errorf("cancelled holder error = %v, want context.Canceled", holderErr)
		}
	}
	if afterRelease != nil || resolution.ID != sanMartino.ID {
		t.Fatalf("Resolve() after release = %+v, %v, want San Martiño", resolution, afterRelease)
	}
	// Requests released after cancellation never reach the server.
	requests := p.requestsReceived()
	if len(requests) != 1 || requests[0].URL.Path != findPath {
		t.Errorf("requests = %d, want only the find after release", len(requests))
	}
}
