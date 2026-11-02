package search_test

import (
	"bytes"
	"fmt"
	"log"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/DeJordev/saefora/internal/locationexperience/searchlimit"
)

// Sentinels that must never leave a search except as an admitted result.
const (
	sentinelText       = "Sentinela Privada/../x?y=1#z"
	sentinelID         = "987654321"
	sentinelLatitude   = "42.7654321"
	sentinelHostileURL = "https://hostile.test/leak"
)

// sentinelEntry is a well-formed NGBE candidate whose identifier and point
// are sentinels.
const sentinelEntry = `{"id":"ngbe_` + sentinelID + `","type":"ngbe","address":"` + sentinelHostileURL + `",
	"poblacion":null,"muni":"Carnota","province":"A Coruña","lat":` + sentinelLatitude + `,"lng":-9.1,"tip_via":null}`

// hostileBody echoes every sentinel, as a misbehaving provider might.
const hostileBody = `{"error":"` + sentinelText + ` ` + sentinelID + ` ` + sentinelLatitude + ` ` + sentinelHostileURL + `"}`

// captureLogs redirects the standard and structured default loggers for the
// test. Both are process-global, so callers must not run in parallel.
func captureLogs(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buffer bytes.Buffer
	previousSlog, previousOutput, previousFlags := slog.Default(), log.Writer(), log.Flags()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buffer, &slog.HandlerOptions{Level: slog.LevelDebug})))
	log.SetOutput(&buffer)
	t.Cleanup(func() {
		slog.SetDefault(previousSlog)
		log.SetOutput(previousOutput)
		log.SetFlags(previousFlags)
	})
	return &buffer
}

func TestComposedSearchKeepsPrivateValuesOutOfFailures(t *testing.T) {
	elsewhere := serveElsewhere(t)
	tests := []struct {
		name       string
		candidates map[string]reply
		items      map[string]reply
	}{
		{
			name: "hostile failures on every request",
			candidates: map[string]reply{
				"A Coruña":   list(sentinelEntry),
				"Lugo":       {http.StatusFound, elsewhere.server.URL + candidatesPath + "?q=" + sentinelID},
				"Ourense":    {http.StatusOK, `[` + hostileBody},
				"Pontevedra": {http.StatusInternalServerError, hostileBody},
			},
			items: map[string]reply{sentinelID: {http.StatusBadGateway, hostileBody}},
		},
		{
			name:       "a malformed item echoing sentinels",
			candidates: map[string]reply{"A Coruña": list(sentinelEntry)},
			items:      map[string]reply{sentinelID: {http.StatusOK, `[` + hostileBody}},
		},
		{
			name:       "a redirected item",
			candidates: map[string]reply{"A Coruña": list(sentinelEntry)},
			items:      map[string]reply{sentinelID: {http.StatusMovedPermanently, elsewhere.server.URL + itemsPath + "/" + sentinelID}},
		},
		{
			name:       "an item answering with sentinel values",
			candidates: map[string]reply{"A Coruña": list(sentinelEntry)},
			items: map[string]reply{sentinelID: item(`{"type":"Feature","id":"` + sentinelID + `",
				"properties":{"codigo_ngbe":"` + sentinelHostileURL + `","etiqueta":"` + sentinelText + `"},
				"geometry":{"type":"Point","coordinates":[-9.1,` + sentinelLatitude + `]},
				"links":[{"rel":"self","href":"` + elsewhere.server.URL + `"}]}`)},
		},
		{
			name:       "a distant item point",
			candidates: map[string]reply{"A Coruña": list(sentinelEntry)},
			items: map[string]reply{sentinelID: item(`{"type":"Feature","id":"` + sentinelID + `",
				"properties":{"codigo_ngbe":"4.1.1","etiqueta":"` + sentinelText + `"},
				"geometry":{"type":"Point","coordinates":[-9.2,` + sentinelLatitude + `]}}`)},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			logs := captureLogs(t)
			p := serveProviders(t, tt.candidates, tt.items)

			result, err := runSearch(t, p, searchlimit.New(), sentinelText)

			if len(result.Candidates) != 0 {
				t.Fatalf("Candidates = %+v, want none", result.Candidates)
			}
			exposed := fmt.Sprintf("%v %+v %#v %s", err, err, result, logs)
			assertNoSentinel(t, exposed, elsewhere.server.URL)
			if got := elsewhere.requests.Load(); got != 0 {
				t.Fatalf("requests elsewhere = %d, want 0", got)
			}
		})
	}
}

func assertNoSentinel(t *testing.T, exposed, elsewhereURL string) {
	t.Helper()
	sentinels := []string{"Sentinela", sentinelID, sentinelLatitude, "hostile.test", elsewhereURL, "/geocoder", "/collections"}
	for _, sentinel := range sentinels {
		if strings.Contains(exposed, sentinel) {
			t.Errorf("exposed output contains %q: %s", sentinel, exposed)
		}
	}
}

// elsewhereServer stands for any destination other than the fixed provider
// operations; it must never be reached.
type elsewhereServer struct {
	server   *httptest.Server
	requests atomic.Int32
}

func serveElsewhere(t *testing.T) *elsewhereServer {
	t.Helper()
	elsewhere := &elsewhereServer{}
	elsewhere.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		elsewhere.requests.Add(1)
		_, _ = w.Write([]byte(`[]`))
	}))
	t.Cleanup(elsewhere.server.Close)
	return elsewhere
}

func TestComposedSearchSendsOnlyTheTextAndFixedIdentity(t *testing.T) {
	p := serveProviders(t, map[string]reply{"A Coruña": list(pindoEntry)}, map[string]reply{"55117": item(pindoItem)})

	if _, err := runSearch(t, p, searchlimit.New(), "  "+sentinelText+" "); err != nil {
		t.Fatalf("Search() error = %v", err)
	}

	requests := p.requestsReceived()
	if len(requests) != 5 {
		t.Fatalf("requests = %d, want 4 provinces and 1 item", len(requests))
	}
	for _, request := range requests {
		assertFixedIdentity(t, request)
		if request.URL.Path == candidatesPath && request.URL.Query().Get("q") != sentinelText {
			t.Errorf("q = %q, want the trimmed text as data", request.URL.Query().Get("q"))
		}
		if request.URL.Path != candidatesPath && request.URL.Path != itemsPath+"/55117" {
			t.Errorf("path = %q, want only the fixed operations", request.URL.Path)
		}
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
