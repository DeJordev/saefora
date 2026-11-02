package cartociudad

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/DeJordev/saefora/internal/hiking"
	"github.com/DeJordev/saefora/internal/locationexperience"
)

// Entries follow the candidates replies recorded on 2026-11-02 for
// "San Martiño" (Ourense) and "Monte Pindo" (A Coruña), reduced to the
// fields the adapter reads plus the misleading ones it must ignore.
const (
	populationEntry = `{"id":"1200004099","type":"poblacion","address":"San Martiño, San Martiño (Baños de Molgas)",
		"poblacion":"San Martiño","muni":"Baños de Molgas","province":"Ourense","lat":0.0,"lng":0.0,"tip_via":null}`
	ngbeEntry = `{"id":"ngbe_131857","type":"ngbe","address":"San Martiño (Paraje) (Boborás)","poblacion":null,
		"muni":"Boborás","province":"Ourense","lat":42.4498907980001,"lng":-8.22082496699994,"tip_via":null}`
	streetEntry = `{"id":"320590000001","type":"callejero","address":"RÚA SAN MARTIÑO","poblacion":"Ourense",
		"muni":"Ourense","province":"Ourense","lat":42.3,"lng":-7.8,"tip_via":"RÚA"}`
)

var (
	wantPopulation = locationexperience.SourceCandidate{
		Source: locationexperience.SourceCartoCiudadPopulation, ID: "1200004099",
		Name: "San Martiño", Municipality: "Baños de Molgas", Province: "Ourense",
	}
	wantNGBE = locationexperience.SourceCandidate{
		Source: locationexperience.SourceNGBE, ID: "131857", Municipality: "Boborás", Province: "Ourense",
		Point: &hiking.Coordinate{Latitude: 42.4498907980001, Longitude: -8.22082496699994},
	}
)

type replyServer struct {
	server   *httptest.Server
	requests atomic.Int32
	last     atomic.Pointer[http.Request]
}

func serveReply(t *testing.T, status int, body string) *replyServer {
	t.Helper()
	reply := &replyServer{}
	reply.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reply.requests.Add(1)
		reply.last.Store(r.Clone(context.Background()))
		if status >= http.StatusMultipleChoices && status < http.StatusBadRequest {
			w.Header().Set("Location", candidatesPath+"?q=elsewhere")
		}
		w.WriteHeader(status)
		_, _ = io.WriteString(w, body)
	}))
	t.Cleanup(reply.server.Close)
	return reply
}

func newTestClient(t *testing.T, endpoint string, transport http.RoundTripper) *Client {
	t.Helper()
	client, err := NewClient(endpoint+candidatesPath, transport)
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	return client
}

func searchText(t *testing.T, raw string) locationexperience.SearchText {
	t.Helper()
	text, err := locationexperience.ParseSearchText(raw)
	if err != nil {
		t.Fatalf("ParseSearchText: %v", err)
	}
	return text
}

func TestCandidatesReadsPermittedEntriesInSourceOrder(t *testing.T) {
	tests := []struct {
		name           string
		body           string
		want           []locationexperience.SourceCandidate
		wantIncomplete bool
	}{
		{name: "empty list", body: `[]`, want: []locationexperience.SourceCandidate{}},
		{name: "null entry is an omission", body: `[null]`, want: []locationexperience.SourceCandidate{}, wantIncomplete: true},
		{name: "empty entry is an omission", body: `[{}]`, want: []locationexperience.SourceCandidate{}, wantIncomplete: true},
		{name: "missing type is an omission", body: `[{"id":"7","poblacion":"Lugo"}]`, want: []locationexperience.SourceCandidate{}, wantIncomplete: true},
		{name: "unknown type is an omission", body: `[{"id":"7","type":"new_source_type"}]`, want: []locationexperience.SourceCandidate{}, wantIncomplete: true},
		{name: "null alongside a population keeps it as incomplete", body: "[" + populationEntry + ",null]",
			want: []locationexperience.SourceCandidate{wantPopulation}, wantIncomplete: true},
		{name: "known excluded type alone is complete", body: "[" + streetEntry + "]", want: []locationexperience.SourceCandidate{}},
		{name: "mixed types keep order and drop excluded types",
			body: "[" + ngbeEntry + "," + streetEntry + "," + populationEntry + "]",
			want: []locationexperience.SourceCandidate{wantNGBE, wantPopulation}},
		{name: "missing municipality and province stay empty",
			body: `[{"id":"ngbe_1","type":"ngbe","muni":null,"lat":42.5,"lng":-8.1}]`,
			want: []locationexperience.SourceCandidate{{Source: locationexperience.SourceNGBE, ID: "1",
				Point: &hiking.Coordinate{Latitude: 42.5, Longitude: -8.1}}}},
		{name: "ngbe-looking text in another type is not ngbe",
			body: `[{"id":"ngbe_5","type":"toponimo","address":"x (ngbe)","lat":42,"lng":-8}]`,
			want: []locationexperience.SourceCandidate{}},
		{name: "two populations reach the documented maximum",
			body: "[" + populationEntry + "," + populationEntry + "]",
			want: []locationexperience.SourceCandidate{wantPopulation, wantPopulation}, wantIncomplete: true},
		{name: "three ngbe reach the documented maximum",
			body: "[" + ngbeEntry + "," + ngbeEntry + "," + ngbeEntry + "]",
			want: []locationexperience.SourceCandidate{wantNGBE, wantNGBE, wantNGBE}, wantIncomplete: true},
		{name: "entries beyond a maximum are left out",
			body: "[" + populationEntry + "," + populationEntry + "," + populationEntry + "]",
			want: []locationexperience.SourceCandidate{wantPopulation, wantPopulation}, wantIncomplete: true},
		{name: "unusable ngbe entries are left out",
			body: `[{"id":"ngbe_x1","type":"ngbe","lat":42,"lng":-8},{"id":"55117","type":"ngbe","lat":42,"lng":-8},
				{"id":"ngbe_2","type":"ngbe","lat":91,"lng":-8}]`,
			want: []locationexperience.SourceCandidate{}, wantIncomplete: true},
		{name: "an ngbe entry without a point is left out",
			body:           `[{"id":"ngbe_3","type":"ngbe","lat":42},` + ngbeEntry + `]`,
			want:           []locationexperience.SourceCandidate{wantNGBE},
			wantIncomplete: true},
		{name: "unusable population entries are left out",
			body:           `[{"id":"","type":"poblacion","poblacion":"A"},{"id":"12a","type":"poblacion","poblacion":"A"}]`,
			want:           []locationexperience.SourceCandidate{},
			wantIncomplete: true},
		{name: "a population without a name is left out",
			body:           `[{"id":"7","type":"poblacion","poblacion":" "},` + populationEntry + `]`,
			want:           []locationexperience.SourceCandidate{wantPopulation},
			wantIncomplete: true},
		{name: "unusable entries still count towards the maximum",
			body:           `[{"id":"ngbe_x","type":"ngbe"},{"id":"ngbe_y","type":"ngbe"},{"id":"ngbe_z","type":"ngbe"},` + ngbeEntry + `]`,
			want:           []locationexperience.SourceCandidate{},
			wantIncomplete: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			reply := serveReply(t, http.StatusOK, test.body)
			client := newTestClient(t, reply.server.URL, nil)

			batch, err := client.Candidates(context.Background(), searchText(t, "San Martiño"), locationexperience.ProvinceOurense)
			if err != nil {
				t.Fatalf("Candidates: %v", err)
			}
			if !reflect.DeepEqual(batch.Candidates, test.want) || batch.MayBeIncomplete != test.wantIncomplete {
				t.Fatalf("batch = %+v, want %+v incomplete=%t", batch, test.want, test.wantIncomplete)
			}
		})
	}
}

func TestCandidatesSendsOnlyTheFixedProvinceQuery(t *testing.T) {
	reply := serveReply(t, http.StatusOK, `[]`)
	client := newTestClient(t, reply.server.URL, nil)

	if _, err := client.Candidates(context.Background(), searchText(t, "  A Coruña & Pena=1 "), locationexperience.ProvinceACoruna); err != nil {
		t.Fatalf("Candidates: %v", err)
	}
	request := reply.last.Load()
	query := request.URL.Query()
	want := map[string]string{
		"q": "A Coruña & Pena=1", "limit": "35", "provincia_filter": "A Coruña",
		"no_process": "municipio,callejero,carretera,portal,toponimo,expendeduria," +
			"punto_recarga_electrica,provincia,comunidad autonoma,codpost,refcatastral",
	}
	if len(query) != len(want) {
		t.Fatalf("query = %v, want only %v", query, want)
	}
	for key, value := range want {
		if got := query[key]; len(got) != 1 || got[0] != value {
			t.Errorf("query %s = %q, want %q", key, got, value)
		}
	}
	if request.Method != http.MethodGet || request.URL.Path != candidatesPath {
		t.Errorf("request = %s %s", request.Method, request.URL.Path)
	}
}

func TestCandidatesBoundsDecodedEntries(t *testing.T) {
	excluded := strings.Repeat(streetEntry+",", 35)
	tests := []struct {
		name        string
		body        string
		want        []locationexperience.SourceCandidate
		incomplete  bool
		unavailable bool
	}{
		{name: "exact maximum stays complete", body: "[" + strings.TrimSuffix(excluded, ",") + "]", want: []locationexperience.SourceCandidate{}},
		{name: "last allowed entry is retained", body: "[" + strings.Repeat(streetEntry+",", 34) + populationEntry + "]", want: []locationexperience.SourceCandidate{wantPopulation}},
		{name: "entry beyond the maximum is not decoded", body: "[" + excluded + populationEntry + "]", want: []locationexperience.SourceCandidate{}, incomplete: true},
		{name: "excess keeps the admitted prefix", body: "[" + populationEntry + "," + strings.TrimSuffix(excluded, ",") + "]", want: []locationexperience.SourceCandidate{wantPopulation}, incomplete: true},
		{name: "large array below byte cap is bounded", body: "[" + strings.Repeat("{},", 79999) + populationEntry + "]", want: []locationexperience.SourceCandidate{}, incomplete: true},
		{name: "malformed suffix still fails", body: "[" + excluded + "{]", unavailable: true},
		{name: "trailing JSON after excess still fails", body: "[" + excluded + streetEntry + "] []", unavailable: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			reply := serveReply(t, http.StatusOK, tt.body)
			client := newTestClient(t, reply.server.URL, nil)
			batch, err := client.Candidates(context.Background(), searchText(t, "Lugo"), locationexperience.ProvinceLugo)
			if tt.unavailable {
				if !errors.Is(err, ErrUnavailable) {
					t.Fatalf("error = %v, want ErrUnavailable", err)
				}
				return
			}
			if err != nil || !reflect.DeepEqual(batch.Candidates, tt.want) || batch.MayBeIncomplete != tt.incomplete {
				t.Fatalf("batch = %+v, %v; want %+v, incomplete %v", batch, err, tt.want, tt.incomplete)
			}
		})
	}
}

func TestCandidatesSendsOnlyTheFixedIdentity(t *testing.T) {
	reply := serveReply(t, http.StatusOK, `[]`)
	client := newTestClient(t, reply.server.URL, nil)

	if _, err := client.Candidates(context.Background(), searchText(t, "Lugo"), locationexperience.ProvinceLugo); err != nil {
		t.Fatalf("Candidates: %v", err)
	}
	request := reply.last.Load()
	wantHeaders := map[string]string{"User-Agent": "saefora", "Accept": "application/json", "Accept-Encoding": "gzip"}
	if len(request.Header) != len(wantHeaders) {
		t.Errorf("headers = %v, want only %v", request.Header, wantHeaders)
	}
	for key, value := range wantHeaders {
		if got := request.Header.Get(key); got != value {
			t.Errorf("header %s = %q, want %q", key, got, value)
		}
	}
}

func TestCandidatesFailsSafely(t *testing.T) {
	const secret = "Sentinel Text"
	exactlyMaximum := "[" + strings.Repeat(" ", maximumResponseBytes-2) + "]"
	tests := []struct {
		name   string
		status int
		body   string
		want   error
	}{
		{name: "server error", status: http.StatusInternalServerError, body: secret, want: ErrUnavailable},
		{name: "not found", status: http.StatusNotFound, body: `[]`, want: ErrUnavailable},
		{name: "redirect", status: http.StatusFound, body: ``, want: ErrUnavailable},
		{name: "malformed json", status: http.StatusOK, body: `[{"id":`, want: ErrUnavailable},
		{name: "trailing json", status: http.StatusOK, body: `[] []`, want: ErrUnavailable},
		{name: "object instead of list", status: http.StatusOK, body: `{"id":"1"}`, want: ErrUnavailable},
		{name: "null list", status: http.StatusOK, body: `null`, want: ErrUnavailable},
		{name: "empty body", status: http.StatusOK, body: ``, want: ErrUnavailable},
		{name: "one byte over the maximum", status: http.StatusOK, body: exactlyMaximum + " ", want: ErrUnavailable},
		{name: "exactly the maximum", status: http.StatusOK, body: exactlyMaximum},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			reply := serveReply(t, test.status, test.body)
			client := newTestClient(t, reply.server.URL, nil)

			_, err := client.Candidates(context.Background(), searchText(t, secret), locationexperience.ProvinceLugo)
			if !errors.Is(err, test.want) {
				t.Fatalf("error = %v, want %v", err, test.want)
			}
			if err != nil && (strings.Contains(err.Error(), "Sentinel") || strings.Contains(err.Error(), "127.0.0.1")) {
				t.Fatalf("error %q discloses the request", err)
			}
			if got := reply.requests.Load(); got != 1 {
				t.Fatalf("requests = %d, want exactly one and no redirect follow-up", got)
			}
		})
	}
}

// blockingServer holds every request until the request's own context ends.
func blockingServer(t *testing.T) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
	}))
	t.Cleanup(server.Close)
	return server
}

func TestCandidatesBoundsTheRequestDuration(t *testing.T) {
	server := blockingServer(t)
	client := newTestClient(t, server.URL, nil)
	client.requestTimeout = time.Millisecond

	_, err := client.Candidates(context.Background(), searchText(t, "Lugo"), locationexperience.ProvinceLugo)
	if !errors.Is(err, ErrUnavailable) || errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("error = %v, want an unavailable request distinct from the caller's deadline", err)
	}
}

func TestCandidatesReturnsTheCallerContextError(t *testing.T) {
	server := blockingServer(t)
	client := newTestClient(t, server.URL, nil)

	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := client.Candidates(cancelled, searchText(t, "Lugo"), locationexperience.ProvinceLugo); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled error = %v", err)
	}
	expiring, cancelExpiring := context.WithTimeout(context.Background(), time.Millisecond)
	defer cancelExpiring()
	if _, err := client.Candidates(expiring, searchText(t, "Lugo"), locationexperience.ProvinceLugo); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("deadline error = %v", err)
	}
}

// closeCountingTransport counts bodies closed after the client returned.
type closeCountingTransport struct {
	opened, closed atomic.Int32
}

func (c *closeCountingTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	response, err := http.DefaultTransport.RoundTrip(request)
	if err != nil {
		return nil, err
	}
	c.opened.Add(1)
	response.Body = &countedBody{ReadCloser: response.Body, closed: &c.closed}
	return response, nil
}

type countedBody struct {
	io.ReadCloser
	closed *atomic.Int32
}

func (b *countedBody) Close() error {
	b.closed.Add(1)
	return b.ReadCloser.Close()
}

func TestCandidatesClosesEveryResponseBody(t *testing.T) {
	for _, test := range []struct {
		status int
		body   string
	}{
		{http.StatusOK, "[" + populationEntry + "]"},
		{http.StatusOK, "[" + strings.Repeat(" ", maximumResponseBytes) + "]"},
		{http.StatusOK, `not json`},
		{http.StatusBadGateway, `bad`},
	} {
		t.Run(fmt.Sprint(test.status, " ", len(test.body)), func(t *testing.T) {
			reply := serveReply(t, test.status, test.body)
			transport := &closeCountingTransport{}
			client := newTestClient(t, reply.server.URL, transport)

			_, _ = client.Candidates(context.Background(), searchText(t, "Lugo"), locationexperience.ProvinceLugo)
			if opened, closed := transport.opened.Load(), transport.closed.Load(); opened != 1 || closed != 1 {
				t.Fatalf("opened %d, closed %d bodies", opened, closed)
			}
		})
	}
}

func TestNewClientAcceptsOnlyBareCandidateEndpoints(t *testing.T) {
	if _, err := NewClient(OfficialCandidatesEndpoint, nil); err != nil {
		t.Fatalf("official endpoint: %v", err)
	}
	for _, endpoint := range []string{
		"", "http://www.cartociudad.es" + candidatesPath, "https://example.test/other",
		"https://example.test" + candidatesPath + "?q=x", "https://user@example.test" + candidatesPath,
		"https://example.test" + candidatesPath + "#f", candidatesPath,
	} {
		if _, err := NewClient(endpoint, nil); !errors.Is(err, ErrInvalidEndpoint) {
			t.Errorf("NewClient(%q) error = %v", endpoint, err)
		}
	}
}

func TestCandidatesRejectsAnUnknownProvince(t *testing.T) {
	reply := serveReply(t, http.StatusOK, `[]`)
	client := newTestClient(t, reply.server.URL, nil)

	if _, err := client.Candidates(context.Background(), searchText(t, "Lugo"), "madrid"); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("error = %v", err)
	}
	if reply.requests.Load() != 0 {
		t.Fatal("an unknown province reached the source")
	}
}
