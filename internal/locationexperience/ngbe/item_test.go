package ngbe

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/DeJordev/saefora/internal/hiking"
	"github.com/DeJordev/saefora/internal/locationexperience"
)

// monteDoPindo follows the item reply recorded on 2026-11-02 for NGBE 55117,
// reduced to the fields the adapter reads plus the links it must ignore.
const monteDoPindo = `{"type":"Feature",
	"properties":{"tipo":"Alineación montañosa","tiponombre":"identificador_geografico",
		"codigo_ngbe":"4.1.1","fecha":"2023-07-25","etiqueta":"Monte do Pindo","fuente":"MITMA.IGN.BTN25"},
	"id":"55117",
	"geometry":{"type":"Point","coordinates":[-9.11730965099991,42.8897094420001]},
	"links":[{"rel":"next","href":"https://elsewhere.test/collections/namedplace/items/551170?f=json"}]}`

var _ locationexperience.NGBEItemSource = (*Client)(nil)

var wantMonteDoPindo = locationexperience.NGBEItem{
	ID: "55117", Code: "4.1.1", Name: "Monte do Pindo",
	Point: hiking.Coordinate{Latitude: 42.8897094420001, Longitude: -9.11730965099991},
}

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
			w.Header().Set("Location", itemsPath+"/1")
		}
		w.WriteHeader(status)
		_, _ = io.WriteString(w, body)
	}))
	t.Cleanup(reply.server.Close)
	return reply
}

func newTestClient(t *testing.T, endpoint string, transport http.RoundTripper) *Client {
	t.Helper()
	client, err := NewClient(endpoint+itemsPath, transport)
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	return client
}

func TestItemReadsTheOfficialItem(t *testing.T) {
	reply := serveReply(t, http.StatusOK, monteDoPindo)
	client := newTestClient(t, reply.server.URL, nil)

	item, err := client.Item(context.Background(), "55117")
	if err != nil {
		t.Fatalf("Item: %v", err)
	}
	if item != wantMonteDoPindo {
		t.Fatalf("item = %+v, want %+v", item, wantMonteDoPindo)
	}
}

func TestItemTrimsTheOfficialName(t *testing.T) {
	body := strings.Replace(monteDoPindo, `"Monte do Pindo"`, `" Monte do Pindo "`, 1)
	reply := serveReply(t, http.StatusOK, body)
	client := newTestClient(t, reply.server.URL, nil)

	item, err := client.Item(context.Background(), "55117")
	if err != nil || item.Name != "Monte do Pindo" {
		t.Fatalf("item = %+v, error %v", item, err)
	}
}

func TestItemRejectsAnUnusableItem(t *testing.T) {
	replace := func(old, replacement string) string {
		return strings.Replace(monteDoPindo, old, replacement, 1)
	}
	tests := []struct{ name, body string }{
		{"missing id", replace(`"id":"55117",`, ``)},
		{"another id", replace(`"id":"55117"`, `"id":"55118"`)},
		{"missing code", replace(`"codigo_ngbe":"4.1.1",`, ``)},
		{"blank code", replace(`"codigo_ngbe":"4.1.1"`, `"codigo_ngbe":" "`)},
		{"missing name", replace(`"etiqueta":"Monte do Pindo",`, ``)},
		{"blank name", replace(`"etiqueta":"Monte do Pindo"`, `"etiqueta":""`)},
		{"missing properties", `{"type":"Feature","id":"55117","geometry":{"type":"Point","coordinates":[-9.1,42.8]}}`},
		{"missing geometry", replace(`"geometry":{"type":"Point","coordinates":[-9.11730965099991,42.8897094420001]},`, ``)},
		{"null geometry", replace(`{"type":"Point","coordinates":[-9.11730965099991,42.8897094420001]}`, `null`)},
		{"polygon geometry", replace(`"type":"Point"`, `"type":"Polygon"`)},
		{"one coordinate", replace(`[-9.11730965099991,42.8897094420001]`, `[-9.1]`)},
		{"three coordinates", replace(`[-9.11730965099991,42.8897094420001]`, `[-9.1,42.8,10]`)},
		{"null coordinates", replace(`[-9.11730965099991,42.8897094420001]`, `[null,null]`)},
		{"latitude out of range", replace(`[-9.11730965099991,42.8897094420001]`, `[-9.1,90.5]`)},
		{"longitude out of range", replace(`[-9.11730965099991,42.8897094420001]`, `[-180.5,42.8]`)},
		{"not a feature", replace(`"type":"Feature"`, `"type":"FeatureCollection"`)},
		{"null body", `null`},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			reply := serveReply(t, http.StatusOK, test.body)
			client := newTestClient(t, reply.server.URL, nil)

			_, err := client.Item(context.Background(), "55117")
			if !errors.Is(err, ErrInvalidItem) || !errors.Is(err, locationexperience.ErrInvalidSourceItem) {
				t.Fatalf("error = %v, want %v as the port's invalid source item", err, ErrInvalidItem)
			}
			if errors.Is(err, locationexperience.ErrSourceItemNotFound) || errors.Is(err, ErrUnavailable) {
				t.Fatalf("error = %v, want only an invalid item", err)
			}
			if err.Error() != "invalid ngbe item" {
				t.Fatalf("message = %q, want the unchanged ngbe message", err)
			}
		})
	}
}

func TestItemReportsAnAbsentItem(t *testing.T) {
	// The reply recorded on 2026-11-02 for NGBE 0.
	reply := serveReply(t, http.StatusNotFound, `{"code":"NotFound","type":"NotFound","description":"identifier not found"}`)
	client := newTestClient(t, reply.server.URL, nil)

	_, err := client.Item(context.Background(), "0")
	if !errors.Is(err, ErrItemNotFound) || !errors.Is(err, locationexperience.ErrSourceItemNotFound) {
		t.Fatalf("error = %v, want %v as the port's missing source item", err, ErrItemNotFound)
	}
	if errors.Is(err, locationexperience.ErrInvalidSourceItem) || errors.Is(err, ErrUnavailable) {
		t.Fatalf("error = %v, want only a missing item", err)
	}
	if err.Error() != "ngbe item not found" {
		t.Fatalf("message = %q, want the unchanged ngbe message", err)
	}
}

func TestItemRequestsOnlyTheFixedItemPath(t *testing.T) {
	reply := serveReply(t, http.StatusOK, monteDoPindo)
	client := newTestClient(t, reply.server.URL, nil)

	if _, err := client.Item(context.Background(), "55117"); err != nil {
		t.Fatalf("Item: %v", err)
	}
	request := reply.last.Load()
	if request.Method != http.MethodGet || request.URL.Path != itemsPath+"/55117" || request.URL.RawQuery != "f=json" {
		t.Fatalf("request = %s %s?%s", request.Method, request.URL.Path, request.URL.RawQuery)
	}
	wantHeaders := map[string]string{"User-Agent": "saefora", "Accept": "application/geo+json", "Accept-Encoding": "gzip"}
	if len(request.Header) != len(wantHeaders) {
		t.Errorf("headers = %v, want only %v", request.Header, wantHeaders)
	}
	for key, value := range wantHeaders {
		if got := request.Header.Get(key); got != value {
			t.Errorf("header %s = %q, want %q", key, got, value)
		}
	}
}

func TestItemRejectsAnUnsafeIdentifierBeforeAnyRequest(t *testing.T) {
	reply := serveReply(t, http.StatusOK, monteDoPindo)
	client := newTestClient(t, reply.server.URL, nil)

	for _, id := range []string{
		"", "abc", "55117/../1", "../55117", "55117?f=html", "55117#x", "%35", " 55117", "-1", "1.5",
		"https://elsewhere.test/1", strings.Repeat("1", 21),
	} {
		if _, err := client.Item(context.Background(), id); !errors.Is(err, ErrInvalidIdentifier) {
			t.Errorf("Item(%q) error = %v", id, err)
		}
	}
	if reply.requests.Load() != 0 {
		t.Fatal("an unsafe identifier reached the source")
	}
}

func TestItemFailsSafely(t *testing.T) {
	exactlyMaximum := monteDoPindo + strings.Repeat(" ", maximumResponseBytes-len(monteDoPindo))
	tests := []struct {
		name   string
		status int
		body   string
		want   error
	}{
		{name: "server error", status: http.StatusInternalServerError, body: `Sentinel 55117`, want: ErrUnavailable},
		{name: "bad request", status: http.StatusBadRequest, body: `{}`, want: ErrUnavailable},
		{name: "redirect", status: http.StatusFound, body: ``, want: ErrUnavailable},
		{name: "malformed json", status: http.StatusOK, body: `{"id":`, want: ErrUnavailable},
		{name: "trailing json", status: http.StatusOK, body: monteDoPindo + ` {}`, want: ErrUnavailable},
		{name: "list instead of feature", status: http.StatusOK, body: `[]`, want: ErrUnavailable},
		{name: "numeric id", status: http.StatusOK, body: strings.Replace(monteDoPindo, `"id":"55117"`, `"id":55117`, 1), want: ErrUnavailable},
		{name: "empty body", status: http.StatusOK, body: ``, want: ErrUnavailable},
		{name: "one byte over the maximum", status: http.StatusOK, body: exactlyMaximum + " ", want: ErrUnavailable},
		{name: "exactly the maximum", status: http.StatusOK, body: exactlyMaximum},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			reply := serveReply(t, test.status, test.body)
			client := newTestClient(t, reply.server.URL, nil)

			_, err := client.Item(context.Background(), "55117")
			if !errors.Is(err, test.want) {
				t.Fatalf("error = %v, want %v", err, test.want)
			}
			if isSourceItemOutcome(err) {
				t.Fatalf("error = %v, want an operational failure, not a semantic one", err)
			}
			if err != nil && (strings.Contains(err.Error(), "55117") || strings.Contains(err.Error(), "127.0.0.1")) {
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

func TestItemBoundsTheRequestDuration(t *testing.T) {
	server := blockingServer(t)
	client := newTestClient(t, server.URL, nil)
	client.requestTimeout = time.Millisecond

	_, err := client.Item(context.Background(), "55117")
	if !errors.Is(err, ErrUnavailable) || errors.Is(err, context.DeadlineExceeded) || isSourceItemOutcome(err) {
		t.Fatalf("error = %v, want an unavailable request distinct from the caller's deadline", err)
	}
}

// isSourceItemOutcome reports whether err is one of the port's semantic
// source-item outcomes, which no operational failure may be.
func isSourceItemOutcome(err error) bool {
	return errors.Is(err, locationexperience.ErrSourceItemNotFound) ||
		errors.Is(err, locationexperience.ErrInvalidSourceItem)
}

func TestItemReturnsTheCallerContextError(t *testing.T) {
	server := blockingServer(t)
	client := newTestClient(t, server.URL, nil)

	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := client.Item(cancelled, "55117"); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled error = %v", err)
	}
	expiring, cancelExpiring := context.WithTimeout(context.Background(), time.Millisecond)
	defer cancelExpiring()
	if _, err := client.Item(expiring, "55117"); !errors.Is(err, context.DeadlineExceeded) {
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

func TestItemClosesEveryResponseBody(t *testing.T) {
	for _, test := range []struct {
		status int
		body   string
	}{
		{http.StatusOK, monteDoPindo},
		{http.StatusOK, strings.Repeat(" ", maximumResponseBytes+1)},
		{http.StatusOK, `not json`},
		{http.StatusNotFound, `{}`},
		{http.StatusBadGateway, `bad`},
	} {
		t.Run(fmt.Sprint(test.status, " ", len(test.body)), func(t *testing.T) {
			reply := serveReply(t, test.status, test.body)
			transport := &closeCountingTransport{}
			client := newTestClient(t, reply.server.URL, transport)

			_, _ = client.Item(context.Background(), "55117")
			if opened, closed := transport.opened.Load(), transport.closed.Load(); opened != 1 || closed != 1 {
				t.Fatalf("opened %d, closed %d bodies", opened, closed)
			}
		})
	}
}

func TestNewClientAcceptsOnlyBareItemEndpoints(t *testing.T) {
	if _, err := NewClient(OfficialItemsEndpoint, nil); err != nil {
		t.Fatalf("official endpoint: %v", err)
	}
	for _, endpoint := range []string{
		"", "http://api-features.ign.es" + itemsPath, "https://example.test/other",
		"https://example.test" + itemsPath + "?f=json", "https://user@example.test" + itemsPath,
		"https://example.test" + itemsPath + "#f", itemsPath, "https://example.test" + itemsPath + "/1",
	} {
		if _, err := NewClient(endpoint, nil); !errors.Is(err, ErrInvalidEndpoint) {
			t.Errorf("NewClient(%q) error = %v", endpoint, err)
		}
	}
}
