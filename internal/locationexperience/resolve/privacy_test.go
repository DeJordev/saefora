package resolve_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log"
	"log/slog"
	"net/http"
	"strings"
	"testing"

	"github.com/DeJordev/saefora/internal/locationexperience"
	"github.com/DeJordev/saefora/internal/locationexperience/searchlimit"
)

// Sentinels that must never leave a failed resolution.
const (
	sentinelPopulationID = "Sentinela.987654321"
	sentinelItemID       = "987654321"
	sentinelName         = "Sentinela Privada"
	sentinelLatitude     = "42.7654321"
	sentinelHostileURL   = "https://hostile.test/leak"
)

// hostileBody echoes every sentinel, as a misbehaving provider might.
const hostileBody = `{"error":"` + sentinelName + ` ` + sentinelPopulationID + ` ` + sentinelLatitude + ` ` + sentinelHostileURL + `"}`

var (
	sentinelPopulation = locationexperience.GeographicNameSelection{Source: locationexperience.SourceCartoCiudadPopulation, ID: sentinelPopulationID}
	sentinelItem       = locationexperience.GeographicNameSelection{Source: locationexperience.SourceNGBE, ID: sentinelItemID}
)

// captureLogs redirects the standard and structured default loggers for the
// test. Both are process-global, so callers must not run in parallel.
func captureLogs(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buffer bytes.Buffer
	previousSlog, previousOutput := slog.Default(), log.Writer()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buffer, &slog.HandlerOptions{Level: slog.LevelDebug})))
	log.SetOutput(&buffer)
	t.Cleanup(func() {
		slog.SetDefault(previousSlog)
		log.SetOutput(previousOutput)
	})
	return &buffer
}

func TestComposedResolutionKeepsPrivateValuesOutOfFailures(t *testing.T) {
	// elsewhere stands for any destination other than the fixed provider
	// operations; it must never be reached.
	elsewhere := serveProviders(t, nil, nil)
	tests := []struct {
		name        string
		populations map[string]reply
		items       map[string]reply
		selection   locationexperience.GeographicNameSelection
	}{
		{
			name:        "a population source error echoing sentinels",
			populations: map[string]reply{sentinelPopulationID: {http.StatusBadGateway, hostileBody}},
			selection:   sentinelPopulation,
		},
		{
			name:        "a malformed population echoing sentinels",
			populations: map[string]reply{sentinelPopulationID: found(`[` + hostileBody)},
			selection:   sentinelPopulation,
		},
		{
			name:        "a redirected population",
			populations: map[string]reply{sentinelPopulationID: {http.StatusFound, elsewhere.server.URL + findPath + "?id=" + sentinelPopulationID}},
			selection:   sentinelPopulation,
		},
		{
			name: "another population answering with sentinel values",
			populations: map[string]reply{sentinelPopulationID: found(`{"id":"` + sentinelItemID + `","type":"poblacion",
				"poblacion":"` + sentinelName + `","muni":"` + sentinelHostileURL + `","lat":` + sentinelLatitude + `,"lng":-8.1}`)},
			selection: sentinelPopulation,
		},
		{
			name:      "an item source error echoing sentinels",
			items:     map[string]reply{sentinelItemID: {http.StatusInternalServerError, hostileBody}},
			selection: sentinelItem,
		},
		{
			name:      "a redirected item",
			items:     map[string]reply{sentinelItemID: {http.StatusMovedPermanently, elsewhere.server.URL + itemsPath + "/" + sentinelItemID}},
			selection: sentinelItem,
		},
		{
			name: "an excluded item answering with sentinel values",
			items: map[string]reply{sentinelItemID: found(`{"type":"Feature","id":"` + sentinelItemID + `",
				"properties":{"codigo_ngbe":"3.1.1","etiqueta":"` + sentinelName + `"},
				"geometry":{"type":"Point","coordinates":[-8.1,` + sentinelLatitude + `]},
				"links":[{"rel":"self","href":"` + sentinelHostileURL + `"}]}`)},
			selection: sentinelItem,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			logs := captureLogs(t)
			p := serveProviders(t, tt.populations, tt.items)

			resolution, err := runResolve(context.Background(), newResolver(t, p, nil), searchlimit.New(), tt.selection)

			if err == nil || resolution != (locationexperience.GeographicNameResolution{}) {
				t.Fatalf("Resolve() = %+v, %v, want only an error", resolution, err)
			}
			exposed := fmt.Sprintf("%v %+v %#v %s", err, err, tt.selection, logs)
			assertNoSentinel(t, exposed, elsewhere.server.URL)
			if got := len(elsewhere.requestsReceived()); got != 0 {
				t.Fatalf("requests elsewhere = %d, want 0", got)
			}
		})
	}
}

func assertNoSentinel(t *testing.T, exposed, elsewhereURL string) {
	t.Helper()
	sentinels := []string{"Sentinela", sentinelItemID, sentinelLatitude, "hostile.test", elsewhereURL, "/geocoder", "/collections"}
	for _, sentinel := range sentinels {
		if strings.Contains(exposed, sentinel) {
			t.Errorf("exposed output contains %q: %s", sentinel, exposed)
		}
	}
}

func TestComposedResolutionSendsOnlyTheIdentifierAndFixedIdentity(t *testing.T) {
	p := serveProviders(t,
		map[string]reply{"1200004099": found(sanMartinoPopulation)},
		map[string]reply{"55117": found(pindoItem)})
	resolver := newResolver(t, p, nil)

	for _, selection := range []locationexperience.GeographicNameSelection{sanMartino, monteDoPindo} {
		if _, err := runResolve(context.Background(), resolver, searchlimit.New(), selection); err != nil {
			t.Fatalf("Resolve() error = %v", err)
		}
	}

	requests := p.requestsReceived()
	if len(requests) != 2 {
		t.Fatalf("requests = %d, want one find and one item", len(requests))
	}
	for _, request := range requests {
		assertFixedIdentity(t, request)
	}
}

// assertFixedIdentity checks that request carries only the fixed headers the
// adapters and the HTTP client set, so no visitor header, cookie, credential
// or Referer is forwarded.
func assertFixedIdentity(t *testing.T, request *http.Request) {
	t.Helper()
	if got := request.Header.Get("User-Agent"); got != "saefora" {
		t.Errorf("User-Agent = %q, want saefora", got)
	}
	for name := range request.Header {
		switch name {
		case "User-Agent", "Accept", "Accept-Encoding":
		default:
			t.Errorf("unexpected header %q = %q", name, request.Header.Values(name))
		}
	}
}

// A population without its own name stays unavailable even though its reply
// carries an address and municipality: resolution never derives a name from
// other source text, and a selection carries no name or point to fall back on.
func TestComposedResolutionNeverRescuesMissingOfficialData(t *testing.T) {
	p := serveProviders(t, map[string]reply{"1200004099": found(`{"id":"1200004099","type":"poblacion",
		"address":"San Martiño","poblacion":null,"muni":"Baños de Molgas","province":"Ourense",
		"lat":42.24463995634654,"lng":-7.714752575501429}`)}, nil)

	_, err := runResolve(context.Background(), newResolver(t, p, nil), searchlimit.New(), sanMartino)

	if !errors.Is(err, locationexperience.ErrResultUnavailable) {
		t.Fatalf("Resolve() error = %v, want ErrResultUnavailable", err)
	}
}
