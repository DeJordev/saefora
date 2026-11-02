package search_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/DeJordev/saefora/internal/hiking"
	"github.com/DeJordev/saefora/internal/locationexperience"
	"github.com/DeJordev/saefora/internal/locationexperience/cartociudad"
	"github.com/DeJordev/saefora/internal/locationexperience/ngbe"
	"github.com/DeJordev/saefora/internal/locationexperience/search"
	"github.com/DeJordev/saefora/internal/locationexperience/searchlimit"
)

const (
	candidatesPath = "/geocoder/api/geocoder/candidates"
	itemsPath      = "/collections/namedplace/items"
)

// Replies follow the samples recorded on 2026-11-02: CartoCiudad candidates
// for "Monte Pindo" (A Coruña) and "San Martiño" (Ourense), and NGBE items
// 55117 and 57145, reduced to the fields the adapters read plus misleading
// ones they must ignore. The 57145 label comes from its candidate address,
// as the recorded item was checked only for code and point. Values marked
// synthetic are not recorded samples.
const (
	pindasEntry = `{"id":"ngbe_57145","type":"ngbe","address":"Monte Pindas (Paraje) (O Pino)","poblacion":null,
		"muni":"O Pino","province":"A Coruña","lat":42.996093638,"lng":-8.27709960299995,"tip_via":null}`
	pindoEntry = `{"id":"ngbe_55117","type":"ngbe","address":"Monte do Pindo (Alineación montañosa) (Carnota)",
		"poblacion":null,"muni":"Carnota","province":"A Coruña","lat":42.8897094420001,"lng":-9.11730965099991,"tip_via":null}`
	sanMartinoEntry = `{"id":"1200004099","type":"poblacion","address":"San Martiño, San Martiño (Baños de Molgas)",
		"poblacion":"San Martiño","muni":"Baños de Molgas","province":"Ourense","lat":0.0,"lng":0.0,"tip_via":null}`
	// sanMartinoParajeEntry is recorded; its item code below is synthetic.
	sanMartinoParajeEntry = `{"id":"ngbe_131857","type":"ngbe","address":"San Martiño (Paraje) (Boborás)","poblacion":null,
		"muni":"Boborás","province":"Ourense","lat":42.4498907980001,"lng":-8.22082496699994,"tip_via":null}`
	streetEntry = `{"id":"320590000001","type":"callejero","address":"RÚA SAN MARTIÑO","poblacion":"Ourense",
		"muni":"Ourense","province":"Ourense","lat":42.3,"lng":-7.8,"tip_via":"RÚA"}`

	pindoItem = `{"type":"Feature","id":"55117",
		"properties":{"codigo_ngbe":"4.1.1","etiqueta":"Monte do Pindo","tipo":"Alineación montañosa"},
		"geometry":{"type":"Point","coordinates":[-9.11730965099991,42.8897094420001]}}`
	pindasItem = `{"type":"Feature","id":"57145",
		"properties":{"codigo_ngbe":"4.2.2","etiqueta":"Monte Pindas","tipo":"Paraje"},
		"geometry":{"type":"Point","coordinates":[-8.27709960299995,42.996093638]}}`
	// excludedParajeItem carries a synthetic excluded class code (3.x).
	excludedParajeItem = `{"type":"Feature","id":"131857",
		"properties":{"codigo_ngbe":"3.1.1","etiqueta":"San Martiño"},
		"geometry":{"type":"Point","coordinates":[-8.22082496699994,42.4498907980001]}}`
	// distantPindoItem moves the point about 11 m north (synthetic).
	distantPindoItem = `{"type":"Feature","id":"55117",
		"properties":{"codigo_ngbe":"4.1.1","etiqueta":"Monte do Pindo"},
		"geometry":{"type":"Point","coordinates":[-9.11730965099991,42.8898094420001]}}`
	// renumberedPindoItem answers with another identifier (synthetic).
	renumberedPindoItem = `{"type":"Feature","id":"55118",
		"properties":{"codigo_ngbe":"4.1.1","etiqueta":"Monte do Pindo"},
		"geometry":{"type":"Point","coordinates":[-9.11730965099991,42.8897094420001]}}`
)

var (
	montePindas = locationexperience.GeographicNameCandidate{
		Source: locationexperience.SourceNGBE, ID: "57145", Name: "Monte Pindas", NGBECode: "4.2.2",
		Municipality: "O Pino", Province: "A Coruña",
		Coordinate: &hiking.Coordinate{Latitude: 42.996093638, Longitude: -8.27709960299995},
	}
	monteDoPindo = locationexperience.GeographicNameCandidate{
		Source: locationexperience.SourceNGBE, ID: "55117", Name: "Monte do Pindo", NGBECode: "4.1.1",
		Municipality: "Carnota", Province: "A Coruña",
		Coordinate: &hiking.Coordinate{Latitude: 42.8897094420001, Longitude: -9.11730965099991},
	}
	sanMartino = locationexperience.GeographicNameCandidate{
		Source: locationexperience.SourceCartoCiudadPopulation, ID: "1200004099", Name: "San Martiño",
		Municipality: "Baños de Molgas", Province: "Ourense",
	}
)

// reply is one canned provider answer.
type reply struct {
	status int
	body   string
}

// providers serves CartoCiudad candidates by province label and NGBE items
// by identifier from one local server. A province without a reply answers an
// empty list and an item without one answers 404.
type providers struct {
	server     *httptest.Server
	candidates map[string]reply
	items      map[string]reply

	mu       sync.Mutex
	received []*http.Request
}

func serveProviders(t *testing.T, candidates, items map[string]reply) *providers {
	t.Helper()
	p := &providers{candidates: candidates, items: items}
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
		if configured, ok := p.candidates[r.URL.Query().Get("provincia_filter")]; ok {
			return configured
		}
		return list()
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

// runSearch composes the real adapters, use case and operation limit, as the
// future deciding boundary will, and runs one search for raw.
func runSearch(t *testing.T, p *providers, limit searchlimit.Limit, raw string) (locationexperience.GeographicNameSearchResult, error) {
	t.Helper()
	candidates, err := cartociudad.NewClient(p.server.URL+candidatesPath, nil)
	if err != nil {
		t.Fatalf("cartociudad.NewClient() error = %v", err)
	}
	items, err := ngbe.NewClient(p.server.URL+itemsPath, nil)
	if err != nil {
		t.Fatalf("ngbe.NewClient() error = %v", err)
	}
	text, err := locationexperience.ParseSearchText(raw)
	if err != nil {
		t.Fatalf("ParseSearchText() error = %v", err)
	}
	searcher := search.New(candidates, items)
	var result locationexperience.GeographicNameSearchResult
	err = limit.Do(context.Background(), func(ctx context.Context) error {
		var searchErr error
		result, searchErr = searcher.Search(ctx, text)
		return searchErr
	})
	return result, err
}

func list(entries ...string) reply {
	return reply{http.StatusOK, "[" + strings.Join(entries, ",") + "]"}
}

func item(body string) reply { return reply{http.StatusOK, body} }

func TestComposedSearchOutcomes(t *testing.T) {
	type diagnostics = locationexperience.SearchDiagnostics
	tests := []struct {
		name            string
		candidates      map[string]reply
		items           map[string]reply
		want            []locationexperience.GeographicNameCandidate
		wantIncomplete  bool
		wantDiagnostics diagnostics
		wantUnavailable bool
	}{
		{
			name:            "permitted names keep the source order",
			candidates:      map[string]reply{"A Coruña": list(pindasEntry, pindoEntry)},
			items:           map[string]reply{"57145": item(pindasItem), "55117": item(pindoItem)},
			want:            []locationexperience.GeographicNameCandidate{montePindas, monteDoPindo},
			wantDiagnostics: diagnostics{Lookups: 2},
		},
		{
			name:            "mixed types keep only permitted results",
			candidates:      map[string]reply{"Ourense": list(streetEntry, sanMartinoEntry, sanMartinoParajeEntry)},
			items:           map[string]reply{"131857": item(excludedParajeItem)},
			want:            []locationexperience.GeographicNameCandidate{sanMartino},
			wantDiagnostics: diagnostics{Lookups: 1},
		},
		{
			name:            "provinces merge in fixed order",
			candidates:      map[string]reply{"Ourense": list(sanMartinoEntry), "A Coruña": list(pindoEntry)},
			items:           map[string]reply{"55117": item(pindoItem)},
			want:            []locationexperience.GeographicNameCandidate{monteDoPindo, sanMartino},
			wantDiagnostics: diagnostics{Lookups: 1},
		},
		{
			// The recorded ngbe_1849158 carried poblacion "Camposancos"; the
			// result must still show only the official item name.
			name: "an ngbe candidate with a population label shows the official name",
			candidates: map[string]reply{"A Coruña": list(strings.Replace(pindoEntry,
				`"poblacion":null`, `"poblacion":"Camposancos"`, 1))},
			items:           map[string]reply{"55117": item(pindoItem)},
			want:            []locationexperience.GeographicNameCandidate{monteDoPindo},
			wantDiagnostics: diagnostics{Lookups: 1},
		},
		{
			name: "no candidates is an empty complete list",
			want: []locationexperience.GeographicNameCandidate{},
		},
		{
			name:           "excess candidate entries propagate incompleteness without admitting the tail",
			candidates:     map[string]reply{"Ourense": {http.StatusOK, "[" + strings.Repeat(streetEntry+",", 35) + sanMartinoEntry + "]"}},
			want:           []locationexperience.GeographicNameCandidate{},
			wantIncomplete: true,
		},
		{
			name:           "malformed candidate entries leave an incomplete empty list",
			candidates:     map[string]reply{"Lugo": list("null", "{}")},
			want:           []locationexperience.GeographicNameCandidate{},
			wantIncomplete: true,
		},
		{
			name:           "a malformed entry preserves valid results as incomplete",
			candidates:     map[string]reply{"Ourense": list(sanMartinoEntry, "null")},
			want:           []locationexperience.GeographicNameCandidate{sanMartino},
			wantIncomplete: true,
		},
		{
			name:            "a distant item point is an incomplete empty list",
			candidates:      map[string]reply{"A Coruña": list(pindoEntry)},
			items:           map[string]reply{"55117": item(distantPindoItem)},
			want:            []locationexperience.GeographicNameCandidate{},
			wantIncomplete:  true,
			wantDiagnostics: diagnostics{Lookups: 1, JoinMismatches: 1},
		},
		{
			name: "a failed province keeps admitted results as incomplete",
			candidates: map[string]reply{
				"A Coruña": list(pindoEntry), "Lugo": {http.StatusInternalServerError, `{}`},
			},
			items:           map[string]reply{"55117": item(pindoItem)},
			want:            []locationexperience.GeographicNameCandidate{monteDoPindo},
			wantIncomplete:  true,
			wantDiagnostics: diagnostics{Lookups: 1},
		},
		{
			name:            "a failed province with nothing admitted is unavailable",
			candidates:      map[string]reply{"Lugo": {http.StatusInternalServerError, `{}`}},
			wantUnavailable: true,
		},
		{
			name:            "a missing item is a failed lookup",
			candidates:      map[string]reply{"A Coruña": list(pindoEntry)},
			wantDiagnostics: diagnostics{Lookups: 1, LookupFailures: 1},
			wantUnavailable: true,
		},
		{
			name:            "an item with another identifier is a failed lookup, not a mismatch",
			candidates:      map[string]reply{"A Coruña": list(pindoEntry)},
			items:           map[string]reply{"55117": item(renumberedPindoItem)},
			wantDiagnostics: diagnostics{Lookups: 1, LookupFailures: 1},
			wantUnavailable: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := serveProviders(t, tt.candidates, tt.items)

			result, err := runSearch(t, p, searchlimit.New(), "Monte Pindo")

			if tt.wantUnavailable {
				if !errors.Is(err, locationexperience.ErrSearchUnavailable) {
					t.Fatalf("Search() error = %v, want ErrSearchUnavailable", err)
				}
			} else if err != nil {
				t.Fatalf("Search() error = %v", err)
			}
			if !reflect.DeepEqual(result.Candidates, tt.want) {
				t.Fatalf("Candidates = %+v, want %+v", result.Candidates, tt.want)
			}
			if result.MayBeIncomplete != tt.wantIncomplete {
				t.Fatalf("MayBeIncomplete = %t, want %t", result.MayBeIncomplete, tt.wantIncomplete)
			}
			if result.Diagnostics != tt.wantDiagnostics {
				t.Fatalf("Diagnostics = %+v, want %+v", result.Diagnostics, tt.wantDiagnostics)
			}
		})
	}
}

func TestComposedSearchRequestsOnlyTheFixedOperations(t *testing.T) {
	p := serveProviders(t,
		map[string]reply{"A Coruña": list(pindasEntry, pindoEntry)},
		map[string]reply{"57145": item(pindasItem), "55117": item(pindoItem)})

	if _, err := runSearch(t, p, searchlimit.New(), "Monte Pindo"); err != nil {
		t.Fatalf("Search() error = %v", err)
	}

	var provinces, items []string
	for _, request := range p.requestsReceived() {
		switch {
		case request.URL.Path == candidatesPath:
			provinces = append(provinces, request.URL.Query().Get("provincia_filter"))
		case strings.HasPrefix(request.URL.Path, itemsPath+"/"):
			items = append(items, strings.TrimPrefix(request.URL.Path, itemsPath+"/"))
		default:
			t.Errorf("unexpected request path %q", request.URL.Path)
		}
	}
	slices.Sort(provinces)
	slices.Sort(items)
	if want := []string{"A Coruña", "Lugo", "Ourense", "Pontevedra"}; !slices.Equal(provinces, want) {
		t.Errorf("provinces = %q, want %q", provinces, want)
	}
	if want := []string{"55117", "57145"}; !slices.Equal(items, want) {
		t.Errorf("items = %q, want %q", items, want)
	}
}

func TestComposedSearchIsRefusedWhenEveryOperationSlotIsBusy(t *testing.T) {
	p := serveProviders(t, map[string]reply{"A Coruña": list(pindoEntry)}, map[string]reply{"55117": item(pindoItem)})
	limit := searchlimit.New()
	release := make(chan struct{})
	admitted := make(chan struct{}, searchlimit.Capacity)
	var holders sync.WaitGroup
	for range searchlimit.Capacity {
		holders.Go(func() {
			_ = limit.Do(context.Background(), func(context.Context) error {
				admitted <- struct{}{}
				<-release
				return nil
			})
		})
	}
	for range searchlimit.Capacity {
		<-admitted
	}

	_, err := runSearch(t, p, limit, "Monte Pindo")
	close(release)
	holders.Wait()

	if !errors.Is(err, searchlimit.ErrBusy) {
		t.Fatalf("Search() error = %v, want ErrBusy", err)
	}
	if got := len(p.requestsReceived()); got != 0 {
		t.Fatalf("provider requests = %d, want 0", got)
	}
	if _, err := runSearch(t, p, limit, "Monte Pindo"); err != nil {
		t.Fatalf("Search() after release error = %v", err)
	}
}
