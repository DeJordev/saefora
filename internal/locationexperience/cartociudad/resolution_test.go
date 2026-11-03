package cartociudad

import (
	"context"
	"errors"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/DeJordev/saefora/internal/hiking"
	"github.com/DeJordev/saefora/internal/locationexperience"
)

// selectedPopulationID is the population of the find reply recorded on
// 2026-11-03 for id=1200004099&type=poblacion.
const selectedPopulationID = "1200004099"

// findReply follows that reply, reduced to the fields the adapter reads plus
// the address and geometry it must ignore. geom is substituted per case.
func findReply(geom string) string {
	return `{"id":"1200004099","province":"Ourense","provinceCode":"32","comunidadAutonoma":"Galicia",
		"muni":"Baños de Molgas","muniCode":"32007","type":"poblacion","address":"San Martiño",
		"postalCode":null,"poblacion":"San Martiño","geom":"` + geom + `","tip_via":null,
		"lat":42.24463995634654,"lng":-7.714752575501429,"state":0,"countryCode":"011"}`
}

var wantFoundPopulation = locationexperience.Population{
	ID: selectedPopulationID, Name: "San Martiño", Municipality: "Baños de Molgas", Province: "Ourense",
	Point: hiking.Coordinate{Latitude: 42.24463995634654, Longitude: -7.714752575501429},
}

// largeMultiPolygon is an area geometry far from the representative point.
func largeMultiPolygon(rings int) string {
	return "MULTIPOLYGON(" + strings.TrimSuffix(strings.Repeat("((-3.1 40.1,-3.2 40.2,-3.1 40.1)),", rings), ",") + ")"
}

// exactlyMaximumFindReply pads findReply's geometry to the byte cap.
func exactlyMaximumFindReply() string {
	return findReply(strings.Repeat(" ", maximumFindBytes-len(findReply(""))))
}

func newFindTestClient(t *testing.T, server string, transport http.RoundTripper) *FindClient {
	t.Helper()
	client, err := NewFindClient(server+findPath, transport)
	if err != nil {
		t.Fatalf("NewFindClient: %v", err)
	}
	return client
}

func TestPopulationUsesTheRepresentativePoint(t *testing.T) {
	for name, geom := range map[string]string{
		"point":              "POINT(-3.7 40.4)",
		"large multipolygon": largeMultiPolygon(20000),
		"empty geometry":     "",
	} {
		t.Run(name, func(t *testing.T) {
			reply := serveReply(t, http.StatusOK, findReply(geom))

			population, err := newFindTestClient(t, reply.server.URL, nil).Population(context.Background(), selectedPopulationID)
			if err != nil || !reflect.DeepEqual(population, wantFoundPopulation) {
				t.Fatalf("Population = %+v, %v; want %+v", population, err, wantFoundPopulation)
			}
		})
	}
}

func TestPopulationKeepsOptionalMetadataAbsent(t *testing.T) {
	reply := serveReply(t, http.StatusOK,
		`{"id":"1200004099","type":"poblacion","poblacion":" San Martiño ","muni":null,"lat":42.5,"lng":-8.1}`)

	population, err := newFindTestClient(t, reply.server.URL, nil).Population(context.Background(), selectedPopulationID)
	want := locationexperience.Population{ID: selectedPopulationID, Name: "San Martiño",
		Point: hiking.Coordinate{Latitude: 42.5, Longitude: -8.1}}
	if err != nil || !reflect.DeepEqual(population, want) {
		t.Fatalf("Population = %+v, %v; want %+v", population, err, want)
	}
}

func TestPopulationAcceptsAPointWithOneZeroAxis(t *testing.T) {
	for _, body := range []string{
		`{"id":"1200004099","type":"poblacion","poblacion":"A","lat":0,"lng":-8.1}`,
		`{"id":"1200004099","type":"poblacion","poblacion":"A","lat":42.5,"lng":0}`,
		`{"id":"1200004099","type":"poblacion","poblacion":"A","lat":-90,"lng":180}`,
	} {
		reply := serveReply(t, http.StatusOK, body)
		if _, err := newFindTestClient(t, reply.server.URL, nil).Population(context.Background(), selectedPopulationID); err != nil {
			t.Errorf("Population(%s) error = %v; resolution does not judge eligibility", body, err)
		}
	}
}

func TestPopulationRejectsAReplyWithoutAMatchingUsablePopulation(t *testing.T) {
	for name, body := range map[string]string{
		"null document":          `null`,
		"empty object":           `{}`,
		"different id":           `{"id":"1200004098","type":"poblacion","poblacion":"A","lat":42.5,"lng":-8.1}`,
		"padded id":              `{"id":" 1200004099","type":"poblacion","poblacion":"A","lat":42.5,"lng":-8.1}`,
		"municipality type":      `{"id":"1200004099","type":"Municipio","poblacion":"A","lat":42.5,"lng":-8.1}`,
		"type differing in case": `{"id":"1200004099","type":"Poblacion","poblacion":"A","lat":42.5,"lng":-8.1}`,
		"missing type":           `{"id":"1200004099","poblacion":"A","lat":42.5,"lng":-8.1}`,
		"missing name":           `{"id":"1200004099","type":"poblacion","address":"A","lat":42.5,"lng":-8.1}`,
		"blank name":             `{"id":"1200004099","type":"poblacion","poblacion":"  ","lat":42.5,"lng":-8.1}`,
		"placeholder point":      `{"id":"1200004099","type":"poblacion","poblacion":"A","lat":0.0,"lng":0}`,
		"missing latitude":       `{"id":"1200004099","type":"poblacion","poblacion":"A","lng":-8.1}`,
		"null longitude":         `{"id":"1200004099","type":"poblacion","poblacion":"A","lat":42.5,"lng":null}`,
		"latitude over range":    `{"id":"1200004099","type":"poblacion","poblacion":"A","lat":90.5,"lng":-8.1}`,
		"longitude over range":   `{"id":"1200004099","type":"poblacion","poblacion":"A","lat":42.5,"lng":-180.5}`,
		"geometry only": `{"id":"1200004099","type":"poblacion","poblacion":"A",
			"geom":"POINT(-8.1 42.5)"}`,
	} {
		t.Run(name, func(t *testing.T) {
			reply := serveReply(t, http.StatusOK, body)

			population, err := newFindTestClient(t, reply.server.URL, nil).Population(context.Background(), selectedPopulationID)
			if !errors.Is(err, locationexperience.ErrInvalidSourceItem) || errors.Is(err, ErrFindUnavailable) {
				t.Fatalf("error = %v, want only ErrInvalidSourceItem", err)
			}
			if population != (locationexperience.Population{}) {
				t.Fatalf("population = %+v accompanies an error", population)
			}
		})
	}
}

func TestPopulationComparesTheIdentifierExactly(t *testing.T) {
	reply := serveReply(t, http.StatusOK, `{"id":"ab1","type":"poblacion","poblacion":"A","lat":42.5,"lng":-8.1}`)

	if _, err := newFindTestClient(t, reply.server.URL, nil).Population(context.Background(), "AB1"); !errors.Is(err, locationexperience.ErrInvalidSourceItem) {
		t.Fatalf("error = %v, want an identifier differing in case to be another population", err)
	}
}

func TestPopulationReportsAnAbsentPopulation(t *testing.T) {
	for _, status := range []int{http.StatusNoContent, http.StatusNotFound} {
		reply := serveReply(t, status, "")

		_, err := newFindTestClient(t, reply.server.URL, nil).Population(context.Background(), selectedPopulationID)
		if !errors.Is(err, locationexperience.ErrSourceItemNotFound) || errors.Is(err, ErrFindUnavailable) {
			t.Errorf("status %d error = %v, want only ErrSourceItemNotFound", status, err)
		}
	}
}

func TestPopulationFailsOperationallyOnAnUnreadableReply(t *testing.T) {
	exactlyMaximum := exactlyMaximumFindReply()
	tests := []struct {
		name   string
		status int
		body   string
		want   error
	}{
		{name: "server error", status: http.StatusInternalServerError, body: selectedPopulationID, want: ErrFindUnavailable},
		{name: "unavailable", status: http.StatusServiceUnavailable, want: ErrFindUnavailable},
		{name: "bad request", status: http.StatusBadRequest, want: ErrFindUnavailable},
		{name: "redirect", status: http.StatusFound, want: ErrFindUnavailable},
		{name: "empty body", status: http.StatusOK, want: ErrFindUnavailable},
		{name: "malformed json", status: http.StatusOK, body: `{"id":"1200004099"`, want: ErrFindUnavailable},
		{name: "trailing json", status: http.StatusOK, body: findReply("") + ` {}`, want: ErrFindUnavailable},
		{name: "list instead of object", status: http.StatusOK, body: "[" + findReply("") + "]", want: ErrFindUnavailable},
		{name: "textual latitude", status: http.StatusOK,
			body: `{"id":"1200004099","type":"poblacion","poblacion":"A","lat":"42.5","lng":-8.1}`, want: ErrFindUnavailable},
		{name: "one byte over the maximum", status: http.StatusOK, body: exactlyMaximum + " ", want: ErrFindUnavailable},
		{name: "exactly the maximum", status: http.StatusOK, body: exactlyMaximum},
		{name: "exactly the maximum without a match", status: http.StatusOK,
			body: strings.Replace(exactlyMaximum, `"poblacion","address"`, `"Municipio","address"`, 1),
			want: locationexperience.ErrInvalidSourceItem},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			reply := serveReply(t, test.status, test.body)

			_, err := newFindTestClient(t, reply.server.URL, nil).Population(context.Background(), selectedPopulationID)
			if !errors.Is(err, test.want) || (test.want == nil && err != nil) {
				t.Fatalf("error = %v, want %v", err, test.want)
			}
			if test.want == ErrFindUnavailable && (errors.Is(err, locationexperience.ErrSourceItemNotFound) ||
				errors.Is(err, locationexperience.ErrInvalidSourceItem)) {
				t.Fatalf("error = %v reports absence for an operational failure", err)
			}
			if got := reply.requests.Load(); got != 1 {
				t.Fatalf("requests = %d, want exactly one and no redirect follow-up", got)
			}
		})
	}
}

func TestPopulationSendsOnlyTheFixedIdentifierQuery(t *testing.T) {
	const id = "a.B:c-d_9"
	reply := serveReply(t, http.StatusNoContent, "")

	_, _ = newFindTestClient(t, reply.server.URL, nil).Population(context.Background(), id)
	request := reply.last.Load()
	if request.Method != http.MethodGet || request.URL.Path != findPath {
		t.Fatalf("request = %s %s", request.Method, request.URL.Path)
	}
	if request.URL.RawQuery != "id=a.B%3Ac-d_9&type=poblacion" {
		t.Fatalf("query = %q", request.URL.RawQuery)
	}
	if query := request.URL.Query(); len(query) != 2 || query.Get("id") != id || query.Get("type") != "poblacion" {
		t.Fatalf("query = %v, want the exact identifier and type only", query)
	}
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

func TestNewFindClientAcceptsOnlyBareFindEndpoints(t *testing.T) {
	if _, err := NewFindClient(OfficialFindEndpoint, nil); err != nil {
		t.Fatalf("official endpoint: %v", err)
	}
	for _, endpoint := range []string{
		"", findPath, OfficialCandidatesEndpoint, "http://www.cartociudad.es" + findPath,
		"https://example.test" + findPath + "?type=Municipio", "https://user@example.test" + findPath,
		"https://example.test" + findPath + "#f", "https://example.test" + findPath + "/",
	} {
		if _, err := NewFindClient(endpoint, nil); !errors.Is(err, ErrInvalidFindEndpoint) {
			t.Errorf("NewFindClient(%q) error = %v", endpoint, err)
		}
	}
}
